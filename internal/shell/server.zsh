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
# Zsh neither prompts nor runs the user's prompt hooks for lines it sources,
# so those (precmd, preexec and their _functions) are run here, around
# commands only, as is what else it does at a prompt: history. (For a script's
# lines, given as an argument in place of -c, it does run preexec.)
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
#   __rc_history
#   __rc_dir prev|next|/<folder>
#   __rc_variables
#   __rc_complete <request id> <command line up to the cursor>
#
# Responses:
#   ready, done, dir, vars, variables   as for bash
#   history NUL <count> NUL <entry> NUL ... (newest first)
#   completions NUL <request id> NUL <count of fields> NUL
#       <candidate> NUL <description> NUL <flags> NUL ...
#       candidate is a whole word, unquoted; flags has f for a file's name,
#       and s if no space follows it
#
# Each command's output is bracketed by markers written to the pty and to the
# stderr pipe, as for bash. What's written between those of command -1 isn't
# shown.

# zsh 5.0 has no sysopen, for one.
if [[ $ZSH_VERSION == ([0-4]|5.0).* ]]; then
	print -r -- "The console needs zsh 5.1 or later, and this is $ZSH_VERSION: install a newer one, or use bash or fish (-shell)."
	exit 1
fi

# The user's aliases aren't for this file, nor are their options for its
# functions, which set zsh's own, but for those that run the user's hooks.
[[ -o aliases ]] && __rc_aliases=1
builtin unsetopt aliases

typeset -ga __rc_vars=(${=RAGGEDY_VARS})
unset RAGGEDY_VARS

[[ -t 0 ]] || exec <&1 # Go gives a new user's no terminal: see newToZsh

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

__rc_send_vars() {
	emulate -L zsh
	local __rc_name; local -a __rc_values
	for __rc_name in $__rc_vars; do __rc_values+=("${(P)__rc_name}"); done
	__rc_send vars "${__rc_dirprev[-1]}" "${__rc_dirnext[-1]}" "${__rc_values[@]}"
}

__rc_mark() {
	printf '\e]6973;%s;%s;%s\a' $1 $__rc_nonce $2 >/dev/tty
	printf '\e]6973;%s;%s;%s\a' $1 $__rc_nonce $2 >&$__rc_err
}

typeset -g __rc_status=0 __rc_last= __rc_id= __rc_cmd= __rc_again= __rc_xtrace= __rc_pwd=$PWD
typeset -ga __rc_dirprev __rc_dirnext

# __rc_hooks <name> <arg>...: the user's hooks of a name, each with $? as
# the last command left it, as zsh runs them.
__rc_hooks() {
	local __rc_f
	local -a __rc_fs=($1)
	(( $+parameters[$1_functions] )) && __rc_fs+=(${(P)${:-$1_functions}})
	shift
	for __rc_f in $__rc_fs; do
		(( $+functions[$__rc_f] )) || continue
		__rc_return $__rc_status
		$__rc_f "$@" 2>&$__rc_err
	done
}

__rc_return() { return $1 }

# __rc_start <id> <command>: before the command, which finds $? as it was
# after the last.
__rc_start() {
	__rc_id=$1 __rc_cmd=$2
	__rc_mark start "$1"
	if [[ $2 == *[^[:space:]]* ]]; then
		__rc_remember "$2"
		__rc_hooks preexec "$2" "$2" "$2"
	fi
	return $__rc_status
}

# __rc_remember <command>: adds it to history, as the user's options and
# hooks have it.
__rc_remember() {
	[[ -o histignorespace && $1 == ' '* ]] && return
	local f
	for f in zshaddhistory ${zshaddhistory_functions-}; do
		(( $+functions[$f] )) || continue
		$f "$1"$'\n' || return 0
	done
	print -rs -- "$1"
	[[ -n ${HISTFILE-} ]] && fc -AI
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
	__rc_hooks precmd
	__rc_moved_by "$__rc_pwd"
	__rc_mark done "$__rc_id"
	__rc_send done "$__rc_id" "$__rc_status" "$PWD"
	__rc_send_vars
	return $__rc_status
}

# __rc_moved_by <dir>: as for bash.
__rc_moved_by() {
	emulate -L zsh
	[[ $PWD == $1 ]] && return
	__rc_dirprev+=($1)
	(( $#__rc_dirprev > 25 )) && shift __rc_dirprev
	__rc_dirnext=()
	__rc_pwd=$PWD
}

# __rc_dir prev|next|/<folder>: as for bash, with the user's chpwd hooks too.
__rc_dir() {
	if __rc_go $1; then
		__rc_hooks chpwd
		__rc_hooks precmd
	fi
	__rc_pwd=$PWD
	__rc_send dir "$PWD"
	__rc_send_vars
	return $__rc_status
}

__rc_go() {
	emulate -L zsh
	if [[ $1 == /* ]]; then
		local from=$PWD
		builtin cd -q -- $1 2>/dev/null || return
		__rc_moved_by $from
		return 0
	fi
	local d stack=__rc_dir$1 other=__rc_dirnext
	[[ $1 == next ]] && other=__rc_dirprev
	while d=${${(P)stack}[-1]}; [[ -n $d ]]; do
		shift -p $stack
		if builtin cd -q -- $d 2>/dev/null; then
			set -A $other "${(@P)other}" $OLDPWD
			return 0
		fi
	done
	return 1
}

# __rc_variables: sends the variables exported, and those set since the
# startup files ran (not in __rc_known).
__rc_variables() {
	emulate -L zsh
	local __rc_name __rc_kind __rc_x; local -a __rc_list __rc_pairs
	for __rc_name in ${(ok)parameters}; do
		__rc_kind=$parameters[$__rc_name]
		__rc_x=
		[[ $__rc_kind == *export* ]] && __rc_x=x
		if [[ -z $__rc_x ]]; then
			[[ $__rc_name == (__rc_*|_) || $__rc_kind == *(local|special|hide)* ]] && continue
			(( $+__rc_known[$__rc_name] )) && continue
		fi
		__rc_list+=($__rc_name)
		# An array's as it would be written.
		case $__rc_kind in
		array*) [[ -n $__rc_x ]] && __rc_list+=("${(j.:.)${(@P)__rc_name}}") || __rc_list+=("(${(j. .)${(@q-)${(@P)__rc_name}}})") ;;
		association*)
			__rc_pairs=("${(@kvP)__rc_name}")
			__rc_list+=("(${(j. .)${(@q-)__rc_pairs}})")
			;;
		*) __rc_list+=("${(P)__rc_name}") ;;
		esac
		__rc_list+=("$__rc_x")
	done
	__rc_send variables $#__rc_list "${__rc_list[@]}"
	return $__rc_status
}

__rc_history() {
	emulate -L zsh
	# Zsh leaves the last one out, as if it were the command running.
	local -a entries=(${history[$HISTCMD]} "${(@)history}")
	entries=("${(@)entries[1,1000]}")
	__rc_send history $#entries "${entries[@]}"
	return $__rc_status
}

# Completion runs in zsh's line editor, which only vared starts here: on a
# variable no one sees, with the line put in it, and completed, before it
# reads any key. Its drawing isn't shown. compadd, which completions add
# matches with, is ours meanwhile, to see them.

# __rc_complete <request id> <line>
__rc_complete() {
	emulate -L zsh
	local __rc_line=$2 __rc_v
	local -a __rc_found
	{
		__rc_mark start -1
		(( $+functions[_main_complete] )) || __rc_compinit
		if (( ! $+widgets[__rc_completed] )); then
			zle -C __rc_completed complete-word __rc_completing
			zle -N __rc_edit
		fi
		vared -i __rc_edit __rc_v
	} always {
		TRY_BLOCK_ERROR=0 TRY_BLOCK_INTERRUPT=0
		__rc_mark done -1
		__rc_send completions $1 $#__rc_found "${__rc_found[@]}"
	}
	return $__rc_status
}

# Zsh's completions, for a user whose startup files don't load them.
__rc_compinit() {
	autoload -Uz compinit
	compinit -D -u
}

__rc_edit() {
	BUFFER=$__rc_line CURSOR=$#__rc_line
	zle __rc_completed
	BUFFER=
	zle .accept-line
}

__rc_completing() {
	# As for a command line, not a variable's value.
	unset 'compstate[vared]'
	functions[compadd]=$functions[__rc_compadd]
	{ _main_complete } always { unfunction compadd }
	compstate[insert]= compstate[list]=
}

# __rc_compadd: compadd, noting the matches it adds.
__rc_compadd() {
	emulate -L zsh
	local -A __rc_o
	local -a __rc_hits __rc_shown __rc_args=("$@") __rc_e
	local __rc_i __rc_word __rc_text __rc_flags
	zparseopts -E -A __rc_o a k q Q f e n U l 1 2 C P: S: p: s: i: I: W: d: J: V: X: x: r: R: F: M+: o:: A: O: D: E:
	# Those with -O, -A or -D only ask.
	if (( $+__rc_o[-O] + $+__rc_o[-A] + $+__rc_o[-D] )); then
		builtin compadd "$@"
		return
	fi
	(( $+__rc_o[-d] )) && [[ ${(Pt)${__rc_o[-d]}} == array* ]] && __rc_shown=("${(@P)__rc_o[-d]}")
	builtin compadd -A __rc_hits -D __rc_shown "$@"
	for (( __rc_i = 1; __rc_i <= $#__rc_hits; __rc_i++ )); do
		__rc_word=${__rc_hits[__rc_i]}
		(( $+__rc_o[-Q] )) && __rc_word=${(Q)__rc_word}
		__rc_word=${(Q)IPREFIX}${(Q)__rc_o[-P]}${(Q)__rc_o[-p]}$__rc_word${__rc_o[-s]}
		__rc_flags=
		if (( $+__rc_o[-f] )); then
			__rc_flags=f
			__rc_text=${${__rc_o[-W]:+${__rc_o[-W]%/}/}:-${__rc_o[-p]}}${__rc_hits[__rc_i]}
			[[ -d ${(Q)~__rc_text} ]] && __rc_word=${__rc_word%/}/
		fi
		(( $+__rc_o[-S] )) && [[ ${__rc_o[-S]} != ' ' ]] && __rc_flags+=s __rc_word+=${__rc_o[-S]}
		# Shown as "name  -- what it is".
		__rc_text=${__rc_shown[__rc_i]}
		[[ $__rc_text == *' -- '* ]] && __rc_text=${__rc_text#* -- } || __rc_text=
		__rc_found+=("$__rc_word" "$__rc_text" "$__rc_flags")
	done
	builtin compadd "$@"
}

# Zsh reads the history file only to prompt.
[[ -n ${HISTFILE-} ]] && fc -R 2>/dev/null
# As before a first prompt: an environment's hook (direnv's, say) loads it.
__rc_hooks precmd
typeset -gA __rc_known
for __rc_name in ${(k)parameters}; do __rc_known[$__rc_name]=1; done
unset __rc_name
__rc_send ready "$PWD"
__rc_send_vars
[[ -n $__rc_aliases ]] && builtin setopt aliases
unset __rc_aliases

# A command that returns, as in a sourced file, ends the source it's in.
__rc_again=1
while [[ -n $__rc_again ]]; do
	__rc_again=
	source /dev/fd/$__rc_req
done
__rc_return $__rc_status
