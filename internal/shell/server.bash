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
# Other requests aren't commands: they leave $? alone, and the user's own
# PROMPT_COMMAND hooks don't run after them, but for __rc_dir.
#
# As it's the rcfile, none of this enters history, no prompt is printed until
# it's done, and bash loads history afterwards with whatever HISTFILE and
# HISTSIZE the startup files set.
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
#   { __rc_start <id> <command>; ... source <(__rc_text) ...; } 2>/dev/null
#       (without the source if it's only comments, which leave $? be)
#   { <one of these>; } </dev/null >/dev/null 2>&1
#       __rc_history
#       __rc_dir prev|next|/<folder>
#       __rc_variables
#       __rc_complete <request id> <cword> <line> <name> <cur> <arg> <words...>
#
# Responses:
#   ready NUL <pwd> NUL
#   done NUL <id> NUL <status> NUL <pwd> NUL
#   history NUL <output of `history`> NUL
#   dir NUL <pwd> NUL
#   vars NUL <back> NUL <forward> NUL <value> NUL ...   after ready, done and
#       dir: whether __rc_dir has where to go (or ""), then the variables
#       RAGGEDY_VARS names, in its order, "" if unset
#   variables NUL <count of fields> NUL <name> NUL <value> NUL x|"" NUL ...
#       x: exported
#   completions NUL <request id> NUL <options> NUL <count> NUL <candidate> NUL ...
#
# What we run at the top level has its stderr in /dev/null, where `set -x`
# writes it; commands and hooks get theirs back.
#
# Each command's output is bracketed by markers written to the pty and to the
# stderr pipe, so Go can attribute output exactly even though the streams are
# shared across commands:
#   ESC ] 6973 ; start ; <nonce> ; <id> BEL
#   ESC ] 6973 ; done ; <nonce> ; <id> BEL

# Bash before 4.2 has no [[ -v name ]], for one. macOS's own is 3.2.
if ((BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1] < 402)); then
	echo "The console needs bash 4.2 or later, and this is $BASH_VERSION: install a newer one, or use zsh or fish (-shell)."
	exit 1
fi

read -r __rc_nonce
read -ra __rc_vars <<<"$RAGGEDY_VARS"
unset RAGGEDY_VARS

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

# __rc_where sets __rc_folder to the folder the shell is in, by the system's name for it:
# on Windows, Git's bash has /c for C:.
__rc_where() {
	if [[ $OSTYPE != @(msys|cygwin) ]]; then
		__rc_folder=$PWD
	elif [[ $PWD != "${__rc_seen-}" ]]; then
		__rc_folder=$(builtin pwd -W) __rc_seen=$PWD
	fi
}

__rc_send_vars() {
	local __rc_name __rc_values=()
	for __rc_name in "${__rc_vars[@]}"; do __rc_values+=("${!__rc_name-}"); done
	__rc_send vars "${__rc_dirprev-}" "${__rc_dirnext-}" "${__rc_values[@]}"
}

__rc_mark() {
	printf '\e]6973;%s;%s;%s\a' "$1" "$__rc_nonce" "$2" >&"$__rc_tty"
	printf '\e]6973;%s;%s;%s\a' "$1" "$__rc_nonce" "$2" >&"$__rc_err"
}

# What the last command left for the next: $?, $_ and PIPESTATUS.
__rc_status=0 __rc_last= __rc_pipe=(0)

# __rc_start <id> <command>: before the command: its history expansion
# (sudo !!), shown as bash does, and its entry in history.
__rc_start() {
	__rc_id=$1 __rc_cmd=$2 __rc_state=
	__rc_mark start "$1"
	if [[ -o histexpand && $2 == *!* ]]; then
		if ! __rc_cmd=$(history -p -- "$2" 2>&"$__rc_err"); then
			__rc_status=1 __rc_cmd=
			return 1
		fi
		[[ $__rc_cmd == "$2" ]] || printf '%s\n' "$__rc_cmd" >&"$__rc_err"
	fi
	history -s -- "$__rc_cmd"
	return "$__rc_status"
}

# __rc_text: the text to source for the command. It's one brace group, so bash
# parses all of it before running any: a syntax error on line 3 doesn't run
# lines 1-2. The "{" shares the first line so error messages give the right
# line number.
__rc_text() {
	local s pipe=
	if ((${#__rc_pipe[@]} > 1)); then
		for s in "${__rc_pipe[@]}"; do pipe+="| __rc_return $s "; done
		pipe="{ ${pipe:1}; } 2>/dev/null; "
	fi
	printf '{ exec 2>&"$__rc_err"; { __rc_begin "$__rc_last"; } 2>/dev/null; %s%s\n}; { __rc_end $? "$_" "${PIPESTATUS[@]}"; } 2>/dev/null' "$pipe" "$__rc_cmd"
}

__rc_return() { return "$1"; }

# __rc_begin <$_>: first in a command's text, which has now been parsed: the
# command's stderr is for it only from here (see __rc_syntax_error). It finds
# $?, and $_, our argument, as the last left them.
__rc_begin() {
	__rc_state=begun
	return "$__rc_status"
}

# __rc_end <$?> <$_> <PIPESTATUS...>: last in a command's text, but for one
# that's interrupted, or returns. Its status is the shell's, should it exit.
__rc_end() {
	__rc_status=$1 __rc_last=$2 __rc_pipe=("${@:3}") __rc_state=ended
	return "$1"
}

# __rc_save <$?>: first in PROMPT_COMMAND: the command's status, unless
# __rc_end has said.
__rc_save() {
	case ${__rc_state-none} in
	sourced)
		# Its status is 1 before bash 5.
		if (($1 == 1 || $1 == 2)); then __rc_syntax_error 2>&"$__rc_err"; fi
		__rc_status=$1 ;;
	begun) __rc_status=$1 __rc_pipe=("$1") ;;
	esac
	unset __rc_state
}

# __rc_syntax_error: says what's wrong with a command bash couldn't parse. It
# said so already, but of our text: of the "}" after an unfinished "if". What
# parses by itself, but not there, ends too soon: in a "\", or a here-document.
__rc_syntax_error() {
	local opts=()
	shopt -q extglob && opts=(-O extglob)
	(exec -a bash "$BASH" "${opts[@]}" -n <<<"$__rc_cmd") && echo "bash: syntax error: unexpected end of file" >&2
}

# The user's PROMPT_COMMAND hooks run between __rc_save and __rc_finish, at the
# top level (so their declarations are global), after commands only. One may run
# the PROMPT_COMMAND it found, ours, as starship's does: ours does nothing then.
# (The [@]- is for set -u, before bash 4.4.)
__rc_hooks=()
__rc_run_hooks='{ if [[ ! -v __rc_hook && ( -v __rc_id || -v __rc_moved ) ]]; then for __rc_h in "${__rc_hooks[@]-}"; do __rc_return "$__rc_status"; __rc_hook=1 eval "$__rc_h" <&"$__rc_tty" 2>&"$__rc_tty" {__rc_resp}>&-; done; unset __rc_h; fi; } 2>/dev/null'

# Last in PROMPT_COMMAND. Runs after every top-level line, so it does nothing
# unless a command was started.
__rc_finish() {
	PS1= PS2= PS0=
	unset __rc_moved
	[[ -v __rc_id && ! -v __rc_hook ]] || return 0
	__rc_moved_by "$__rc_pwd"
	__rc_mark done "$__rc_id"
	[[ -n $HISTFILE ]] && history -a
	__rc_where
	__rc_send done "$__rc_id" "$__rc_status" "$__rc_folder"
	__rc_send_vars
	unset __rc_id __rc_cmd
	return 0
}

# Moves hooks a command added to PROMPT_COMMAND (as `eval "$(direnv hook
# bash)"` does) into __rc_hooks, leaving ours. Bash before 5.1 has one
# PROMPT_COMMAND, not a list, which a command can replace: so this is right
# after it, before the prompt. Leaves $? alone.
__rc_adopt_hooks() {
	local s=$? h ours=('{ __rc_save $?; } 2>/dev/null' "$__rc_run_hooks" '{ __rc_finish; } 2>/dev/null')
	((BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1] < 501)) && ours=("${ours[0]}; ${ours[1]}; ${ours[2]}")
	for h in "${PROMPT_COMMAND[@]-}"; do
		h=${h/"${ours[0]}"/:} # it's often put before or after what was there
		case $h in "" | : | "${ours[1]-}" | "${ours[2]-}") ;; *) __rc_hooks+=("$h") ;; esac
	done
	PROMPT_COMMAND=("${ours[@]}")
	return "$s"
}

# The directories commands left, for __rc_dir, as fish keeps them in dirprev
# and dirnext: a command that changes directory clears the ones ahead.
__rc_dirprev=() __rc_dirnext=() __rc_pwd=$PWD

# __rc_moved_by <dir>: notes that a command left dir, if it did.
__rc_moved_by() {
	[[ $PWD == "$1" ]] && return
	__rc_dirprev+=("$1")
	((${#__rc_dirprev[@]} > 25)) && __rc_dirprev=("${__rc_dirprev[@]: -25}")
	__rc_dirnext=()
	__rc_pwd=$PWD
}

# __rc_dir prev|next|/<folder>: back to the directory the last left, or
# forward again, as fish's prevd and nextd do; gone ones are passed over. Or to
# a folder, as cd goes, if it can. The user's prompt hooks run after it as after
# a command (direnv's, say): the directory is one a command will run in.
__rc_dir() {
	local from=$PWD d n
	case $1 in
	prev)
		while ((n = ${#__rc_dirprev[@]})); do
			d=${__rc_dirprev[n - 1]} __rc_dirprev=("${__rc_dirprev[@]:0:n - 1}")
			if builtin cd -- "$d" 2>/dev/null; then __rc_dirnext+=("$from") __rc_moved=1; break; fi
		done ;;
	next)
		while ((n = ${#__rc_dirnext[@]})); do
			d=${__rc_dirnext[n - 1]} __rc_dirnext=("${__rc_dirnext[@]:0:n - 1}")
			if builtin cd -- "$d" 2>/dev/null; then __rc_dirprev+=("$from") __rc_moved=1; break; fi
		done ;;
	*) if builtin cd -- "$1" 2>/dev/null; then __rc_moved_by "$from"; __rc_moved=1; fi ;;
	esac
	__rc_pwd=$PWD
	__rc_where
	__rc_send dir "$__rc_folder"
	__rc_send_vars
	return "$__rc_status"
}

# __rc_variables: sends the variables exported, and those set since the
# startup files ran (not in __rc_known).
__rc_variables() {
	local __rc_name __rc_text __rc_names __rc_list=()
	mapfile -t __rc_names < <(builtin compgen -e)
	for __rc_name in "${__rc_names[@]}"; do __rc_list+=("$__rc_name" "${!__rc_name-}" x); done
	mapfile -t __rc_names < <(builtin compgen -v)
	for __rc_name in "${__rc_names[@]}"; do
		case $__rc_name in __rc_* | BASH* | COLUMNS | COMP* | HIST* | LINES | FUNCNAME | MAPFILE | PIPESTATUS | REPLY | _) continue ;; esac
		[[ $'\n'$__rc_known$'\n' == *$'\n'"$__rc_name"$'\n'* ]] && continue
		__rc_text=$(declare -p -- "$__rc_name" 2>/dev/null) # declare -ax name=value
		[[ $__rc_text == *=* ]] || continue # it has none
		__rc_text=${__rc_text#declare }
		case ${__rc_text%% "$__rc_name="*} in
		*x*) continue ;;
		*[aA]*) __rc_text=${__rc_text#*=} ;; # an array, as it would be written
		*) __rc_text=${!__rc_name-} ;;
		esac
		__rc_list+=("$__rc_name" "$__rc_text" "")
	done
	__rc_send variables "${#__rc_list[@]}" "${__rc_list[@]}"
	return "$__rc_status"
}

# __rc_history: send the last 1000 history entries. The marker in place of a
# timestamp ("??" for entries without one) tells Go where each entry starts,
# since entries can span lines.
__rc_history() {
	__rc_send history "$(HISTTIMEFORMAT=$'\x1f' history 1000)"
	return "$__rc_status"
}

# __rc_complete <request id> <cword> <line> <name> <cur> <arg> <words...>:
# complete words[cword] as programmable completion would at a prompt: with
# the command's compspec (`complete -p`), the default one (`complete -D`,
# which lets bash-completion load compspecs lazily), or file names. As
# readline gives them, <line> (COMP_LINE) and <words> (COMP_WORDS) are as
# typed, up to the cursor, and <arg> is the word as typed but for an open
# quote, for a function's $2. <name>, the command, and <cur>, the word,
# are unquoted, for finding the compspec and for compgen.
__rc_complete() {
	local __rc_req=$1 __rc_cword=$2 __rc_line=$3 __rc_name=$4 __rc_cur=$5 __rc_arg=$6
	shift 6
	local -a __rc_words=("$@") __rc_reply=() __rc_spec __rc_args=()
	local __rc_func= __rc_opts= __rc_i __rc_try
	local __rc_completing=1 # for compopt
	if ((__rc_cword == 0)) && [[ $__rc_cur != */* ]]; then
		mapfile -t __rc_reply < <(builtin compgen -c -- "$__rc_cur")
	elif [[ $__rc_cur == '$'* && $__rc_cur != *[/\ ]* ]]; then
		mapfile -t __rc_reply < <(builtin compgen -v -P '$' -- "${__rc_cur:1}")
	elif ((__rc_cword > 0)); then
		for __rc_try in 1 2; do # twice: the default compspec may load the real one
			eval "__rc_spec=($(complete -p -- "$__rc_name" 2>/dev/null || complete -p -D 2>/dev/null))"
			((${#__rc_spec[@]} > 1)) || break
			__rc_func= __rc_opts= __rc_args=()
			for ((__rc_i = 1; __rc_i < ${#__rc_spec[@]} - 1; __rc_i++)); do
				case ${__rc_spec[__rc_i]} in
				-F) __rc_func=${__rc_spec[++__rc_i]} ;;
				-o) __rc_opts+=" ${__rc_spec[++__rc_i]}" ;;
				-D | -E | -I) ;;
				-[ACGPSWX]) __rc_args+=("${__rc_spec[__rc_i]}" "${__rc_spec[++__rc_i]}") ;;
				*) __rc_args+=("${__rc_spec[__rc_i]}") ;;
				esac
			done
			if ((${#__rc_args[@]})); then
				mapfile -t __rc_reply < <(builtin compgen "${__rc_args[@]}" -- "$__rc_cur" 2>/dev/null {__rc_resp}>&-)
			fi
			[[ -n $__rc_func ]] || break
			local COMP_WORDS=("${__rc_words[@]}") COMP_CWORD=$__rc_cword COMP_LINE=$__rc_line
			local COMP_POINT=${#__rc_line} COMP_TYPE=9 COMP_KEY=9 COMPREPLY=()
			"$__rc_func" "$__rc_name" "$__rc_arg" "${__rc_words[__rc_cword - 1]}" {__rc_resp}>&-
			(($? == 124)) && continue
			__rc_reply+=("${COMPREPLY[@]}")
			break
		done
	fi
	if [[ $__rc_opts == *' dirnames'* && ${#__rc_reply[@]} == 0 || $__rc_opts == *' plusdirs'* ]]; then
		mapfile -t -O "${#__rc_reply[@]}" __rc_reply < <(builtin compgen -d -- "$__rc_cur")
		__rc_opts+=' filenames'
	fi
	# Like bash: file names if there's no compspec, or it asks for them.
	if ((${#__rc_reply[@]} == 0)) && [[ ${#__rc_spec[@]} == 0 || $__rc_opts == *default* || $__rc_cword == 0 ]]; then
		mapfile -t __rc_reply < <(builtin compgen -f -- "$__rc_cur")
		__rc_opts+=' filenames'
	fi
	if [[ $__rc_opts == *' filenames'* ]]; then
		for __rc_i in "${!__rc_reply[@]}"; do
			__rc_try=${__rc_reply[__rc_i]/#\~/$HOME}
			if [[ $__rc_try == '$'[A-Za-z_]*/* ]]; then # as bash 5.3's compgen gives for one
				__rc_arg=${__rc_try%%/*} __rc_arg=${__rc_arg:1}
				[[ $__rc_arg == *[!A-Za-z0-9_]* ]] || __rc_try=${!__rc_arg-}/${__rc_try#*/}
			fi
			[[ -d $__rc_try ]] && __rc_reply[__rc_i]+=/
		done
	fi
	__rc_send completions "$__rc_req" "$__rc_opts" "${#__rc_reply[@]}" "${__rc_reply[@]}"
	return "$__rc_status"
}

# compopt with no command name changes the options of the completion under
# way, from inside a completion function: bash-completion's turn on
# filenames (quoting, and "/" after directories) and nospace that way. Bash
# allows it only in its own completion, so in ours it changes __rc_opts.
compopt() {
	[[ -v __rc_completing ]] || { builtin compopt "$@"; return; }
	local __rc_args=("$@")
	while (($#)); do
		case $1 in
		-o) __rc_opts+=" $2"; shift 2 ;;
		+o) __rc_opts=${__rc_opts// "$2"/}; shift 2 ;;
		-D | -E | -I) shift ;;
		*) builtin compopt "${__rc_args[@]}"; return ;; # a command's compspec
		esac
	done
}

# During readline's completion, compgen's file and directory actions remove
# the word's quoting twice: compgen does once, and readline's file name
# completion again. bash-completion counts on it: it passes the word as typed
# (my\ fi), quoted again (my\\\ fi). Bash does that only in readline's
# completion, so in ours, compgen does it here.
compgen() {
	[[ -v __rc_completing ]] || { builtin compgen "$@"; return; }
	local -a __rc_a=("$@")
	local __rc_n=$# __rc_file= REPLY
	local __rc_x __rc_prev=
	for __rc_x; do
		case $__rc_prev$__rc_x in -f | -d | -Afile | -Adirectory) __rc_file=1 ;; esac
		[[ $__rc_x == -A ]] && __rc_prev=-A || __rc_prev=
	done
	local __rc_w=${__rc_a[__rc_n - 1]}
	if [[ -n $__rc_file && $__rc_n -gt 1 && ${__rc_a[__rc_n - 2]} == -- && $__rc_w == *[\\\'\"]* ]]; then
		__rc_dequote "$__rc_w"
		__rc_dequote "$REPLY"
		__rc_a[__rc_n - 1]=$REPLY
	fi
	builtin compgen "${__rc_a[@]}"
}

# __rc_dequote <word>: the word with its quotes and backslashes removed, in
# REPLY, as the shell would read it (no expansions).
__rc_dequote() {
	local __rc_s=$1 __rc_q= __rc_c __rc_i
	REPLY=
	for ((__rc_i = 0; __rc_i < ${#__rc_s}; __rc_i++)); do
		__rc_c=${__rc_s:__rc_i:1}
		if [[ $__rc_q == "'" ]]; then
			[[ $__rc_c == "'" ]] && __rc_q= || REPLY+=$__rc_c
		elif [[ $__rc_c == \\ ]]; then
			((__rc_i++))
			REPLY+=${__rc_s:__rc_i:1}
		elif [[ $__rc_q == '"' ]]; then
			[[ $__rc_c == '"' ]] && __rc_q= || REPLY+=$__rc_c
		elif [[ $__rc_c == [\'\"] ]]; then
			__rc_q=$__rc_c
		else
			REPLY+=$__rc_c
		fi
	done
}

# Startup files, as for a login shell. They run at the top level so their
# declarations are global, with stdin on the terminal so nothing they run can
# read our requests.
if [[ -r /etc/profile ]]; then . /etc/profile; fi <&"$__rc_tty" {__rc_resp}>&-
for __rc_f in ~/.bash_profile ~/.bash_login ~/.profile; do
	if [[ -r $__rc_f ]]; then . "$__rc_f"; break; fi
done <&"$__rc_tty" {__rc_resp}>&-
unset __rc_f

# Request lines aren't history; __rc_start adds the commands with `history -s`.
set +o history
PS1= PS2= PS0=
__rc_adopt_hooks # the startup files' PROMPT_COMMAND becomes __rc_hooks
__rc_known=$(builtin compgen -v)

__rc_where
__rc_send ready "$__rc_folder"
__rc_send_vars
