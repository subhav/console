# Raggedy Console command server.
#
# Go starts `bash --noediting --rcfile <this file> -i` as the leader of a new
# session whose controlling terminal is a pty.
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
#
# Because the pty is our controlling terminal, bash does ordinary job control
# on it: Go interrupts a command by writing ^C to the pty, programs can open
# /dev/tty, and resizing the pty sends SIGWINCH. No LD_PRELOAD hooks needed.
#
# Requests (Go quotes arguments with $'...'):
#   __rc_start <id> <command>; source <(...) <redirections>
#   __rc_history <redirections>
#   __rc_dir prev|next <redirections>
#   __rc_complete <request id> <cword> <line> <name> <cur> <arg> <words...> <redirections>
#
# Responses:
#   ready NUL <pwd> NUL
#   done NUL <id> NUL <status> NUL <pwd> NUL
#   history NUL <output of `history`> NUL
#   dir NUL <pwd> NUL
#   vars NUL <value> NUL ...   after ready, done and dir: the variables
#       RAGGEDY_VARS names, in its order, "" if unset
#   completions NUL <request id> NUL <options> NUL <count> NUL <candidate> NUL ...
#
# Bash runs PROMPT_COMMAND every time it returns to the top level, whether the
# command finished or ^C abandoned it, so that's where "done" is reported.
# History and completion requests aren't commands: they leave $? alone, and
# the user's own PROMPT_COMMAND hooks only run after commands.
#
# Each command's output is bracketed by markers written to the pty and to the
# stderr pipe, so Go can attribute output exactly even though the streams are
# shared across commands:
#   ESC ] 6973 ; start ; <nonce> ; <id> BEL
#   ESC ] 6973 ; done ; <nonce> ; <id> BEL

# Bash before 5.1 has no list of PROMPT_COMMANDs, for one. macOS's own is 3.2.
if ((BASH_VERSINFO[0] * 100 + BASH_VERSINFO[1] < 501)); then
	echo "The console needs bash 5.1 or later, and this is $BASH_VERSION: install a newer one, or use zsh or fish (-shell)."
	exit 1
fi

__rc_nonce=$RAGGEDY_NONCE
read -ra __rc_vars <<<"$RAGGEDY_VARS"
unset RAGGEDY_NONCE RAGGEDY_VARS

# Move our descriptors out of the way of user commands, and open the terminal
# that commands use for stdin and stdout.
exec {__rc_resp}>&3 {__rc_err}>&4 3>&- 4>&- {__rc_tty}<>/dev/tty

__rc_send() {
	printf '%s\0' "$@" >&"$__rc_resp"
}

__rc_send_vars() {
	local __rc_name __rc_values=()
	for __rc_name in "${__rc_vars[@]}"; do __rc_values+=("${!__rc_name-}"); done
	__rc_send vars "${__rc_values[@]}"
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

# The user's PROMPT_COMMAND hooks run between __rc_save and __rc_finish, at the
# top level (so their declarations are global), after commands only.
__rc_hooks=()
__rc_run_hooks='if [[ -v __rc_id || -v __rc_moved ]]; then for __rc_h in "${__rc_hooks[@]}"; do __rc_save "$__rc_status"; eval "$__rc_h"; done; unset __rc_h; fi'

# Last in PROMPT_COMMAND. Runs after every top-level line, so it does nothing
# unless a command was started.
__rc_finish() {
	PS1= PS2= PS0=
	unset __rc_moved
	[[ -v __rc_id ]] || return 0
	__rc_adopt_hooks
	__rc_moved_by "$__rc_pwd"
	__rc_mark done "$__rc_id"
	__rc_send done "$__rc_id" "$__rc_status" "$PWD"
	__rc_send_vars
	unset __rc_id __rc_cmd
	[[ -n $HISTFILE ]] && history -a
	return 0
}

# Moves hooks a command added to PROMPT_COMMAND (as `eval "$(direnv hook
# bash)"` does) into __rc_hooks, keeping ours at the ends.
__rc_adopt_hooks() {
	local h ours=('__rc_save $?' "$__rc_run_hooks" __rc_finish)
	for h in "${PROMPT_COMMAND[@]}"; do
		[[ $h == "${ours[0]}" || $h == "${ours[1]}" || $h == "${ours[2]}" ]] || __rc_hooks+=("$h")
	done
	PROMPT_COMMAND=("${ours[@]}")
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

# __rc_dir prev|next: back to the directory the last left, or forward again,
# as fish's prevd and nextd do; gone ones are passed over. The user's prompt
# hooks run after it as after a command (direnv's, say): the directory is
# one a command will run in.
__rc_dir() {
	local from=$PWD d to=next
	[[ $1 == next ]] && to=prev
	local -n stack=__rc_dir$1 other=__rc_dir$to
	while ((${#stack[@]})); do
		d=${stack[-1]}
		unset 'stack[-1]'
		if builtin cd -- "$d" 2>/dev/null; then
			other+=("$from")
			__rc_moved=1
			break
		fi
	done
	__rc_pwd=$PWD
	__rc_send dir "$PWD"
	__rc_send_vars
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
				mapfile -t __rc_reply < <(builtin compgen "${__rc_args[@]}" -- "$__rc_cur" 2>/dev/null)
			fi
			[[ -n $__rc_func ]] || break
			local COMP_WORDS=("${__rc_words[@]}") COMP_CWORD=$__rc_cword COMP_LINE=$__rc_line
			local COMP_POINT=${#__rc_line} COMP_TYPE=9 COMP_KEY=9 COMPREPLY=()
			"$__rc_func" "$__rc_name" "$__rc_arg" "${__rc_words[__rc_cword - 1]}"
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
			[[ -d ${__rc_reply[__rc_i]/#\~/$HOME} ]] && __rc_reply[__rc_i]+=/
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
if [[ -r /etc/profile ]]; then . /etc/profile; fi <&"$__rc_tty"
for __rc_f in ~/.bash_profile ~/.bash_login ~/.profile; do
	if [[ -r $__rc_f ]]; then . "$__rc_f"; break; fi
done <&"$__rc_tty"
unset __rc_f

# Request lines aren't history; __rc_start adds the commands with `history -s`.
set +o history
PS1= PS2= PS0=
__rc_adopt_hooks # the startup files' PROMPT_COMMAND becomes __rc_hooks

__rc_send ready "$PWD"
__rc_send_vars
