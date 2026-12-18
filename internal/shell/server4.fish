# Raggedy Console command server for fish 4.
#
# Go starts `fish --login --init-command <this script>` as the leader of a
# new session whose controlling terminal is a pty, so this script runs after
# the user's config files. It doesn't return: it serves requests from Go in
# a loop (__rc_serve), so fish never starts its line editor, and runs each
# command with eval, as bash's server does. Fish's own interactive semantics
# that come with its line editor are done here: fish_preexec and
# fish_postexec, history, $CMD_DURATION, $status and $pipestatus carried
# from one command to the next. Abbreviations aren't expanded: that's for
# the editor the user types in.
#
# fish 3 lacks what this needs (history append, commandline --input), and
# has server.fish, which drives fish's line editor instead.
#
# Ctrl-C while fish itself runs something (a loop, a function) cancels all
# that fish is running, this loop too, back to its line editor, which can't
# be prevented. The line editor then fires fish_prompt, which serves again
# (__rc_reenter), first finishing the command that was cancelled; and a
# queued execute brings the line editor round to the next fish_prompt, should
# that be cancelled too.
#
# Variables a command sets must outlive it, as at a prompt, so the functions
# a command runs in don't shadow the top level's scope (-S), and use only
# globals, named __rc_*. A command's `set -l` is still lost.
#
# File descriptors on entry:
#   0, 1  the pty
#   2     stderr of commands (a pipe, so it stays separate from stdout)
#   3     responses to Go: NUL-terminated fields
#   4     requests from Go: NUL-terminated fields
#
# Requests:
#   run NUL <id> NUL <command> NUL
#   history NUL
#   complete NUL <request id> NUL <command line up to the cursor> NUL
#   suggest NUL <request id> NUL <command line> NUL
#
# Responses:
#   ready NUL <pwd> NUL
#   modes NUL      Go saves the terminal's modes, then answers NUL on fd 4
#   elapsed NUL    Go answers the milliseconds since the run request, NUL
#   done NUL <id> NUL <status> NUL <pwd> NUL
#   fishhistory NUL <count> NUL <entry> NUL ... (newest first)
#   candidates NUL <request id> NUL <word> NUL <count of fields> NUL
#       <candidate> NUL ... <insert> NUL ... <description> NUL ...
#   suggestion NUL <request id> NUL <command line, longer, or empty> NUL
#
# Each command's output is bracketed by markers written to the pty and to the
# stderr pipe, as for bash:
#   ESC ] 6973 ; start ; <nonce> ; <id> BEL
#   ESC ] 6973 ; done ; <nonce> ; <id> BEL

set -g __rc_nonce $RAGGEDY_NONCE
set -e RAGGEDY_NONCE
# Go put its hook first in XDG_DATA_DIRS (see fish.go): commands get it as
# it was.
if set -q RAGGEDY_XDG_DATA_DIRS
    set -gx XDG_DATA_DIRS $RAGGEDY_XDG_DATA_DIRS
    set -e RAGGEDY_XDG_DATA_DIRS
else
    set -e XDG_DATA_DIRS
end
# Each command in its own process group, with the terminal, as at a prompt:
# fish does that only for its line editor's commands otherwise.
status job-control full
set -g __rc_status 0
set -g __rc_pipestatus 0

function __rc_send
    printf '%s\0' $argv >&3
end

function __rc_mark
    printf '\e]6973;%s;%s;%s\a' $argv[1] $__rc_nonce $argv[2] >/dev/tty
    printf '\e]6973;%s;%s;%s\a' $argv[1] $__rc_nonce $argv[2] >&2
end

# __rc_answer: Go's answer to the last response that asks for one.
function __rc_answer
    # read on a block reads a byte at a time; read redirected itself would
    # read ahead, into what follows.
    begin
        read -z -l answer
        printf '%s' $answer
    end </dev/fd/4
end

function __rc_serve -S
    # Cancelled while it ran (see above).
    if set -q __rc_id
        set -g __rc_status 130
        set -g __rc_pipestatus 130
        __rc_finish
    end
    while true
        set -g __rc_kind
        set -g __rc_id_arg
        set -g __rc_text
        begin
            read -z -g __rc_kind
            switch $__rc_kind
                case run complete suggest
                    read -z -g __rc_id_arg
                    read -z -g __rc_text
            end
        end </dev/fd/4
        switch $__rc_kind
            case run
                __rc_run
            case history
                set -g __rc_entries (history search --null | string split0)
                __rc_send fishhistory (count $__rc_entries) $__rc_entries
                set -e __rc_entries
            case complete
                __rc_complete $__rc_id_arg $__rc_text
            case suggest
                # Quoted: one field, if empty.
                __rc_send suggestion $__rc_id_arg "$(__rc_suggestion $__rc_text | string collect)"
            case ''
                # Go has gone.
                exit
        end
    end
end

# __rc_run: runs request __rc_text as command __rc_id_arg, as fish's line
# editor runs a command line.
function __rc_run -S
    set -g __rc_id $__rc_id_arg
    set -g __rc_cmd $__rc_text
    __rc_mark start $__rc_id
    # A blank line does nothing at all, as at a prompt.
    if test -z (string trim -- $__rc_cmd | string collect)
        __rc_finish
        return
    end
    # An invalid one is only reported (by eval, below), not run, or kept.
    commandline --input $__rc_cmd --is-valid
    set -g __rc_valid $status
    if test $__rc_valid -eq 0
        emit fish_preexec $__rc_cmd
        if functions -q fish_should_add_to_history
            fish_should_add_to_history $__rc_cmd; and history append -- $__rc_cmd
        else if not string match -q -- ' *' $__rc_cmd
            history append -- $__rc_cmd
        end
    end
    # Run without Go's pipes, which are no business of the command's. The
    # last command's statuses come first, as a pipeline of their own on a
    # line of its own, which leaves fish's error messages as they'd be.
    # After eval, $pipestatus is eval's own: the command's is kept after it.
    # Cut short (Ctrl-C), it leaves eval's status alone.
    if test $__rc_valid -eq 0
        set -g __rc_last $__rc_pipestatus
        set -e __rc_pipestatus
        eval (string join ' | ' "__rc_return "$__rc_last)\n$__rc_cmd\n'set -g __rc_pipestatus $pipestatus' 3>&- 4>&-
        set -q __rc_pipestatus; or set -g __rc_pipestatus $status
    else
        __rc_return $__rc_status
        eval $__rc_cmd 3>&- 4>&-
        set -g __rc_pipestatus $status
    end
    set -g __rc_status $__rc_pipestatus[-1]
    if test $__rc_valid -eq 0
        __rc_send elapsed
        set -g CMD_DURATION (__rc_answer)
        __rc_return $__rc_status
        emit fish_postexec $__rc_cmd
    end
    __rc_finish
end

function __rc_return
    return $argv[1]
end

function __rc_finish
    __rc_mark done $__rc_id
    __rc_send done $__rc_id $__rc_status $PWD
    set -e __rc_id
end

# __rc_complete <request id> <line>: complete the last word of line, as Tab
# would at the end of it. The candidates are whole words; each is also sent
# quoted for the command line, where word is the word as typed, and with its
# description. A list at a time: a function called for each of thousands of
# commands (Tab on an empty line) takes many times as long as completing.
function __rc_complete
    set -l word (commandline --input $argv[2] -ct)
    set -l found (complete --do-complete=$argv[2])
    set -l candidates (string replace -r '\t.*' '' -- $found)
    set -l details (string replace -r '^[^\t]*\t?' '' -- $found)
    __rc_send candidates $argv[1] "$word" (math 3 \* (count $found)) \
        $candidates (__rc_quote $word $candidates) $details
end

# __rc_suggestion <line>: what fish's autosuggestion would make of line,
# typed with the cursor at the end, or nothing: the newest command in history
# that starts with it and would run here, or else the line with its last word
# completed. Fish also leaves out commands with paths that are gone, and
# falls back to history matched without case.
function __rc_suggestion
    set -l line $argv[1]
    string length -q -- $line; or return
    for item in (history search --prefix --case-sensitive --max 100 --null -- $line | string split0)
        if test "$item" != "$line"; and __rc_runs_here $item
            printf '%s' $item
            return
        end
    end
    # Not after an open quote, as fish doesn't.
    string match -q -r -- '[\'"]$' $line; and return
    set -l word (commandline --input $line -ct)
    for c in (complete --do-complete=$line)
        set -l insert (__rc_quote "$word" (string split -m 1 -f 1 \t -- $c))
        set -l n (string length -- "$word")
        # Only one that goes on from the word as typed.
        if test $n -eq 0; or test (string sub -l $n -- $insert) = "$word"
            printf '%s%s' $line (string sub -s (math $n + 1) -- $insert)
        end
        return
    end
end

# __rc_runs_here <command>: whether a command from history would run here, as
# fish checks: cd's directory exists and isn't this one, or the command does.
function __rc_runs_here
    set -l words (commandline --input $argv[1] -o)
    if test "$words[1]" = cd; and set -q words[2]; and not string match -q -- '-*' $words[2]
        set -l dir (string replace -r -- '^~' $HOME $words[2])
        test -d $dir; and test (path resolve -- $dir) != (path resolve -- $PWD)
        return
    end
    type -q -- $words[1]
end

# __rc_quote <word> <candidate>...: each candidate quoted as it would be put
# in place of word, a line each: in the word's open quote, if it has one;
# unquoted for a variable; and otherwise escaped, but for a leading ~.
function __rc_quote
    set -l word $argv[1]
    set -l c $argv[2..-1]
    set -q c[1]; or return
    switch $word
        case '$*'
            printf '%s\n' $c
        case "'*"
            string replace -a -- "'" "\\'" $c | string replace -r '^' "'"
        case '"*'
            string replace -a -r -- '(["$\\\\])' '\\\\$1' $c | string replace -r '^' '"'
        case '*'
            string escape --no-quoted -- $c | string replace -r '^\\\\~' '~'
    end
end

# The line editor runs only after a cancel, or before this loads late (see
# fish.go); what it draws then should be as little as can be.
function fish_prompt
end
function fish_title
end
function fish_right_prompt
end
function fish_mode_prompt
end
set -g fish_greeting
set -g fish_autosuggestion_enabled 0

# Back to serving after a cancel. The queued execute runs only if this
# returns, which it doesn't, unless cancelled: then it ends the line editor's
# empty command line, so the next prompt serves again.
function __rc_reenter -S --on-event fish_prompt
    commandline -f execute
    __rc_serve
end

# The terminal's modes as config.fish left them, for each command to start
# with: Go puts them back after each. The line editor hasn't changed them
# yet, unless this was loaded late, at the first prompt, by Go's hook (see
# fish.go): then Go undoes what it changes.
if set -q __rc_late
    __rc_send latemodes
else
    __rc_send modes
end
__rc_answer >/dev/null
__rc_send ready $PWD
if set -q __rc_late
    commandline -f execute
end
__rc_serve
