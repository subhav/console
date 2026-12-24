# Raggedy Console command server for a plain sh: BusyBox's ash, or dash. It's
# for systems that have nothing else, so it does without what they don't have:
# there are no arrays here, nor $'...'.
#
# Go starts `ENV=<this file> sh -i` as the leader of a new session whose
# controlling terminal is a pty. After this, sh itself is the loop, as bash is:
# it reads requests from stdin, each a line of sh, as if typed at its prompt.
#
# It has no hook to run after each, as bash has, so a command is two requests:
# one that runs it, and one that reports "done". That's sent only once the
# command has started, as with an error sh drops what it has read. However the
# command ends (an error or ^C abandons the line it's in), it's what sh reads
# next.
#
# File descriptors on entry:
#   0     requests from Go, a line each
#   1     /dev/null: BusyBox introduces itself there
#   2, 3  the pty
#   4     responses to Go: NUL-terminated fields
#   5     stderr of commands (a pipe, so it stays separate from stdout)
#
# Requests (Go quotes arguments with '...'):
#   __rc_nonce=<nonce>     of our markers, as for bash
#   if [ -r <startup file> ]; then command . <startup file> ...; fi; __rc_prompt
#   __rc_ready
#   { __rc_start <id> <command> <sh> && { __rc_return; eval "$__rc_cmd"; } ...; __rc_prompt $?; } 2>/dev/null
#   { __rc_finish $?; } 2>/dev/null
#   { <one of these>; } </dev/null >/dev/null 2>&1
#       __rc_history
#       __rc_dir prev|next|/<folder>
#       __rc_variables
#       __rc_complete <request id> <kind>
#           Go completes: this only sends what it needs for that. kind is
#           Go's, "command" or "file", which it has back.
#
# Responses:
#   ready, done, dir, vars   as for bash
#   history NUL <the last of $HISTFILE> NUL
#   set NUL <output of `export -p`> NUL <of `set`> NUL <of `set` at first> NUL
#   completions NUL <request id> NUL <kind> NUL <pwd> NUL <$PATH> NUL <$HOME> NUL
#
# Each command's output is bracketed by markers written to the pty and to the
# stderr pipe, as for bash.

if [ -n "${BASH_VERSION-}" ]; then
	echo "The sh here is bash $BASH_VERSION: run it as that (-shell bash)."
	exit 1
fi

# Ours, which commands don't get: 7 for responses, 8 for their stderr, and 9,
# the terminal.
exec 7>&4 8>&5 9>&3 1>&3 3>&- 4>&- 5>&-

PS4='+ '
# Without a history of its own, it has one while the session lasts. BusyBox's
# sets this.
: "${HISTFILE=${ENV%/*}/history}"
__rc_vars=$RAGGEDY_VARS
unset ENV RAGGEDY_VARS

__rc_status=0 __rc_id= __rc_cmd= __rc_pwd=$PWD __rc_known=
# The directories commands left, for __rc_dir, a line each, the last first.
__rc_prev= __rc_next=
__rc_nl='
'

# __rc_prompt [$?]: has no prompt written, whatever was set. (One is, after an
# error, or ^C, in what set it.)
__rc_prompt() {
	PS1= PS2=
	return "${1-0}"
}
__rc_prompt

__rc_send() { printf '%s\0' "$@" >&7; }

__rc_send_vars() {
	local IFS=' ' name value
	set -- $__rc_vars
	for name; do
		shift
		eval "value=\${$name-}"
		set -- "$@" "$value"
	done
	__rc_send vars "${__rc_prev%%"$__rc_nl"*}" "${__rc_next%%"$__rc_nl"*}" "$@"
}

__rc_mark() {
	printf '\033]6973;%s;%s;%s\007' "$1" "$__rc_nonce" "$2" >&9
	printf '\033]6973;%s;%s;%s\007' "$1" "$__rc_nonce" "$2" >&8
}

__rc_ready() {
	__rc_pwd=$PWD __rc_known=$(set)
	__rc_send ready "$PWD"
	__rc_send_vars
}

# __rc_start <id> <command> <sh>: before the command. All of it must parse
# before any is run: eval runs each line as it's parsed, so <sh>, another one,
# is asked first.
__rc_start() {
	__rc_id=$1 __rc_cmd=$2
	__rc_mark start "$1"
	if [ -n "$2" ]; then
		printf '%s\n' "$2" >>"$HISTFILE"
		"$3" -n -c "$2" sh </dev/null >/dev/null 2>&8 7>&- 8>&- 9>&- || return 2
	fi
	return 0
}

__rc_return() { return "$__rc_status"; }

# __rc_finish <$?>: after the command, however it ended.
__rc_finish() {
	__rc_prompt
	__rc_status=$1
	__rc_moved_by "$__rc_pwd"
	__rc_mark done "$__rc_id"
	__rc_send done "$__rc_id" "$1" "$PWD"
	__rc_send_vars
	return "$1"
}

# __rc_moved_by <dir>: notes that a command left dir, if it did, which clears
# the ones ahead.
__rc_moved_by() {
	[ "$PWD" != "$1" ] || return 0
	__rc_prev=$1$__rc_nl$__rc_prev __rc_next= __rc_pwd=$PWD
}

# __rc_dir prev|next|/<folder>: back to the directory the last left, or forward
# again; gone ones are passed over. Or to a folder, as cd goes, if it can.
__rc_dir() {
	local from="$PWD" to
	case $1 in
	prev)
		while [ -n "$__rc_prev" ]; do
			to=${__rc_prev%%"$__rc_nl"*} __rc_prev=${__rc_prev#*"$__rc_nl"}
			if command cd "$to"; then __rc_next=$from$__rc_nl$__rc_next; break; fi
		done ;;
	next)
		while [ -n "$__rc_next" ]; do
			to=${__rc_next%%"$__rc_nl"*} __rc_next=${__rc_next#*"$__rc_nl"}
			if command cd "$to"; then __rc_prev=$from$__rc_nl$__rc_prev; break; fi
		done ;;
	*) if command cd "$1"; then __rc_moved_by "$from"; fi ;;
	esac
	__rc_pwd=$PWD
	__rc_send dir "$PWD"
	__rc_send_vars
	return "$__rc_status"
}

__rc_history() {
	__rc_send history "$(tail -n 1000 "$HISTFILE")"
	return "$__rc_status"
}

__rc_variables() {
	__rc_send set "$(export -p)" "$(set)" "$__rc_known"
	return "$__rc_status"
}

__rc_complete() {
	__rc_send completions "$1" "$2" "$PWD" "$PATH" "$HOME"
	return "$__rc_status"
}
