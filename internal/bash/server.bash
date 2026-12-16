# Raggedy Console command server.
#
# Go starts `bash --noediting --rcfile /dev/fd/5 -i` as the leader of a new
# session whose controlling terminal is a pty, with this script as the rcfile.
# After it runs, bash reads one line per command from stdin, exactly like
# lines typed at a prompt, which gives commands the same semantics as at a
# prompt: ^C abandons the whole line, `declare` makes globals, and so on.
#
# Running as the rcfile means none of this script's lines enter history, no
# prompt is printed until it's done, and bash loads history afterwards with
# whatever HISTFILE and HISTSIZE the user's startup files set.
#
# File descriptors on entry:
#   0     requests from Go, one line per command
#   1, 2  the pty; bash's own messages go here
#   3     responses to Go: NUL-terminated fields
#   4     stderr of commands (a pipe, so it stays separate from stdout)
#   5     this script
#
# Because the pty is our controlling terminal, bash does ordinary job control
# on it: Go interrupts a command by writing ^C to the pty, programs can open
# /dev/tty, and resizing the pty sends SIGWINCH. No LD_PRELOAD hooks needed.
#
# Requests (Go quotes the command with $'...'):
#   __rc_start <id> <command>; source <(...) <redirections>
#
# Responses:
#   ready NUL <pwd> NUL
#   done NUL <id> NUL <status> NUL <pwd> NUL
#
# Bash runs PROMPT_COMMAND every time it returns to the top level, whether the
# command finished or ^C abandoned it, so that's where "done" is reported.
#
# Each command's output is bracketed by markers written to the pty and to the
# stderr pipe, so Go can attribute output exactly even though the streams are
# shared across commands:
#   ESC ] 6973 ; start ; <nonce> ; <id> BEL
#   ESC ] 6973 ; done ; <nonce> ; <id> BEL

__rc_nonce=$RAGGEDY_NONCE
unset RAGGEDY_NONCE

# Move our descriptors out of the way of user commands, and open the terminal
# that commands use for stdin and stdout.
exec {__rc_resp}>&3 {__rc_err}>&4 3>&- 4>&- 5<&- {__rc_tty}<>/dev/tty

__rc_send() {
	printf '%s\0' "$@" >&"$__rc_resp"
}

__rc_mark() {
	printf '\e]6973;%s;%s;%s\a' "$1" "$__rc_nonce" "$2" >&"$__rc_tty"
	printf '\e]6973;%s;%s;%s\a' "$1" "$__rc_nonce" "$2" >&"$__rc_err"
}

__rc_status=0

# __rc_start <id> <command>: record the command and leave $? as it was after
# the previous command, for the `source` that follows on the same line.
__rc_start() {
	__rc_id=$1
	__rc_cmd=$2
	history -s -- "$2"
	__rc_mark start "$1"
	return "$__rc_status"
}

# First in PROMPT_COMMAND: capture the command's status without changing $?
# for the user's own prompt hooks.
__rc_save() {
	__rc_status=$1
	return "$1"
}

# Last in PROMPT_COMMAND. Runs after every top-level line, so it does nothing
# unless a command was started.
__rc_finish() {
	PS1= PS2= PS0=
	[[ -v __rc_id ]] || return 0
	__rc_mark done "$__rc_id"
	__rc_send done "$__rc_id" "$__rc_status" "$PWD"
	unset __rc_id __rc_cmd
	[[ -n $HISTFILE ]] && history -a
	return 0
}

# Startup files, as for a login shell. They run at the top level so their
# declarations are global, with stdin on the terminal so nothing they run can
# read our requests.
if [[ -r /etc/profile ]]; then . /etc/profile; fi <&"$__rc_tty"
for __rc_f in ~/.bash_profile ~/.bash_login ~/.profile; do
	if [[ -r $__rc_f ]]; then . "$__rc_f"; break; fi
done <&"$__rc_tty"
unset __rc_f

# Request lines aren't history; __rc_start adds the commands with `history -s`.
set +o history
PS1= PS2= PS0=
PROMPT_COMMAND=('__rc_save $?' "${PROMPT_COMMAND[@]}" __rc_finish)

__rc_send ready "$PWD"
