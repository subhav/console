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
# As it's the rcfile, none of this enters history, no prompt is printed until
# it's done.
#
# File descriptors on entry:
#   0     requests from Go, a line each
#   1, 2  the pty; bash's own messages go here
#   3     responses to Go: NUL-terminated fields
#   4     stderr of commands (a pipe, so it stays separate from stdout)
#
# Requests:
#   <nonce>     the first line, for our markers (see below). It's not in the
#       environment, which other programs can read in /proc.
#
# Responses:
#   ready NUL <pwd> NUL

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

__rc_send ready "$PWD"
