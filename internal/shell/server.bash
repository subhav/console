# Raggedy Console command server for bash.
#
# Go starts `bash --noediting --rcfile <this file> -i` as the leader of a new
# session whose controlling terminal is a pty. This defines the functions below,
# runs the user's startup files, and ends. Then bash itself is the loop: it
# reads requests from stdin, each a line of bash, as if typed at its prompt. So
# commands have the semantics they would there: ^C abandons all of the line,
# `declare` makes globals, and so on. (Why not a loop of our own: see
# notes/headless-shells.md.)
#
# Bash runs PROMPT_COMMAND each time it's back at the top level, whether the
# command finished or ^C abandoned it, so that's where "done" is reported.
#
# As it's the rcfile, none of this enters history, no prompt is printed until
# it's done.
#
# File descriptors on entry:
#   0     requests from Go, a line each
#   1, 2  the pty; bash's own messages go here
#   3     responses to Go: NUL-terminated fields
#   4     stderr of commands (a pipe, so it stays separate from stdout)
#
# Requests (Go quotes arguments with $'...'):
#   <nonce>     the first line, for our markers (see below). It's not in the
#       environment, which other programs can read in /proc.
#   { __rc_start <id> <command>; source <(printf "%s\n" "$__rc_cmd") ...; } 2>/dev/null
#
# Responses:
#   ready NUL <pwd> NUL
#   done NUL <id> NUL <status> NUL <pwd> NUL
#
# What we run at the top level has its stderr in /dev/null, where `set -x`
# writes it; commands get theirs back.
#
# Each command's output is bracketed by markers written to the pty and to the
# stderr pipe, so Go can attribute output exactly even though the streams are
# shared across commands:
#   ESC ] 6973 ; start ; <nonce> ; <id> BEL
#   ESC ] 6973 ; done ; <nonce> ; <id> BEL

# Bash before 4.2 has no [[ -v name ]], for one. macOS's own is 3.2.
if ((BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1] < 402)); then
	echo "The console needs bash 4.2 or later, and this is $BASH_VERSION: install a newer one."
	exit 1
fi

read -r __rc_nonce

# Move our descriptors out of the way of user commands. Theirs for stdin and
# stdout is the terminal by its own name: tmux won't have /dev/tty.
#
# Responses aren't for others to write, such as a program run in a sandbox or
# as another user. Bash can't have what it runs not inherit a descriptor, so
# all code of the user's is run with {__rc_resp}>&-, which closes it meanwhile.
exec {__rc_resp}>&3 {__rc_err}>&4 3>&- 4>&- {__rc_tty}>&1

__rc_send() {
	printf '%s\0' "$@" >&"$__rc_resp"
}

__rc_mark() {
	printf '\e]6973;%s;%s;%s\a' "$1" "$__rc_nonce" "$2" >&"$__rc_tty"
	printf '\e]6973;%s;%s;%s\a' "$1" "$__rc_nonce" "$2" >&"$__rc_err"
}

__rc_status=0

# __rc_start <id> <command>: before the command, which finds $? as the
# last left it.
__rc_start() {
	__rc_id=$1 __rc_cmd=$2
	__rc_mark start "$1"
	return "$__rc_status"
}

# __rc_finish <$?>: PROMPT_COMMAND. Runs after every top-level line, so it does
# nothing unless a command was started.
__rc_finish() {
	PS1= PS2= PS0=
	[[ -v __rc_id ]] || return 0
	__rc_status=$1
	__rc_mark done "$__rc_id"
	__rc_send done "$__rc_id" "$__rc_status" "$PWD"
	unset __rc_id __rc_cmd
	return 0
}

# Startup files, as for a login shell. They run at the top level so their
# declarations are global, with stdin on the terminal so nothing they run can
# read our requests.
if [[ -r /etc/profile ]]; then . /etc/profile; fi <&"$__rc_tty" {__rc_resp}>&-
for __rc_f in ~/.bash_profile ~/.bash_login ~/.profile; do
	if [[ -r $__rc_f ]]; then . "$__rc_f"; break; fi
done <&"$__rc_tty" {__rc_resp}>&-
unset __rc_f

# Request lines aren't history.
set +o history
PS1= PS2= PS0=
PROMPT_COMMAND='{ __rc_finish $?; } 2>/dev/null'

__rc_send ready "$PWD"
