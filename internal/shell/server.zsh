# Raggedy Console command server for zsh.
#
# Go starts `zsh --login --interactive -c 'builtin source <this file>'` as the
# leader of a new session whose controlling terminal is a pty. Zsh runs the
# user's startup files, as for any interactive shell, then this, which ends by
# sourcing the pipe of requests: zsh runs each, a line of zsh, as it reads it.
# A command in one has the semantics it would at a prompt: its declarations are
# global, and so on.
#
# ^C, or an error, unwinds the command as far as the always block its request
# puts around it, which reports "done", and the next line is read.
#
# File descriptors on entry:
#   0, 1  the pty
#   2     stderr of commands (a pipe, so it stays separate from stdout)
# and, by the paths in RAGGEDY_REQUESTS and RAGGEDY_RESPONSES (see givePipes
# in driver.go), pipes for requests from Go, a line each, and responses to it,
# of NUL-terminated fields.
#
# Requests (Go quotes arguments with $'...'):
#   <nonce>     the first line, of our markers, as for bash
#   __rc_start <id> <command>; { eval ... } always { { __rc_finish } ... }
#       (without the eval if it's only comments, which leave $? be)
#       A trace (set -x) is on only in what's evaluated.
#
# Responses:
#   ready, done   as for bash
#
# Each command's output is bracketed by markers written to the pty and to the
# stderr pipe, as for bash.

# zsh 5.0 has no sysopen, for one.
if [[ $ZSH_VERSION == ([0-4]|5.0).* ]]; then
	print -r -- "The console needs zsh 5.1 or later, and this is $ZSH_VERSION: install a newer one, or use bash or fish (-shell)."
	exit 1
fi

# The user's aliases aren't for this file, nor are their options for its
# functions, which set zsh's own.
[[ -o aliases ]] && __rc_aliases=1
builtin unsetopt aliases

unset RAGGEDY_VARS

zmodload zsh/system zsh/parameter
# Go's pipes are no business of the commands'.
sysopen -w -o cloexec -u __rc_resp $RAGGEDY_RESPONSES
sysopen -r -o cloexec -u __rc_req $RAGGEDY_REQUESTS
sysopen -w -o cloexec -u __rc_err /dev/fd/2
exec 3>&- 4<&-
unset RAGGEDY_REQUESTS RAGGEDY_RESPONSES

# The first request is the nonce. It's not in the environment, which other
# programs can read in /proc.
IFS= read -r -u $__rc_req __rc_nonce
typeset +x __rc_nonce # which allexport exported

__rc_send() { printf '%s\0' "$@" >&$__rc_resp }

__rc_mark() {
	printf '\e]6973;%s;%s;%s\a' $1 $__rc_nonce $2 >/dev/tty
	printf '\e]6973;%s;%s;%s\a' $1 $__rc_nonce $2 >&$__rc_err
}

typeset -g __rc_status=0 __rc_last= __rc_id= __rc_cmd= __rc_again= __rc_xtrace=

__rc_return() { return $1 }

# __rc_start <id> <command>: before the command, which finds $? as it was
# after the last.
__rc_start() {
	__rc_id=$1 __rc_cmd=$2
	__rc_mark start "$1"
	return $__rc_status
}

# __rc_begin <$_>: first in what's evaluated for the command, which finds $?,
# and $_, our argument, as the last left them.
__rc_begin() { return $__rc_status }

# __rc_end <$?> <$_>: after the command, but for one that's interrupted, or
# returns.
__rc_end() {
	__rc_last=$2
	return $1
}

# __rc_finish: after the command, however it ended, in an always block:
# interrupted, or returned from, it goes no further.
__rc_finish() {
	__rc_status=$?
	(( TRY_BLOCK_INTERRUPT > 0 )) && __rc_status=130
	TRY_BLOCK_ERROR=0 TRY_BLOCK_INTERRUPT=0
	__rc_again=1
	__rc_mark done "$__rc_id"
	__rc_send done "$__rc_id" "$__rc_status" "$PWD"
	return $__rc_status
}

__rc_send ready "$PWD"
[[ -n $__rc_aliases ]] && builtin setopt aliases
unset __rc_aliases

# A command that returns, as in a sourced file, ends the source it's in.
__rc_again=1
while [[ -n $__rc_again ]]; do
	__rc_again=
	source /dev/fd/$__rc_req
done
__rc_return $__rc_status
