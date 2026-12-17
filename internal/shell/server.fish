# Raggedy Console command server for fish.
#
# Go starts `fish --login --init-command <this script>` as the leader of
# a new session whose controlling terminal is a pty, so this script runs after
# the user's config files. Unlike bash, fish keeps its line editor: it reads
# keys from the terminal, as it would from a terminal emulator, and Go types
# a request key, U+F6973, after writing a request to fd 4. The key runs
# __rc_request, which reads the request and puts a command on the command line
# and executes it as if typed, so commands get fish's own semantics: history,
# abbreviations, fish_preexec and fish_postexec, ^C. What the line editor
# draws between commands is for nobody; Go drops it. A config that runs
# fish again (exec) loses the init command; then Go's hook loads this at the
# first prompt instead (see fish.go).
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
#   reset NUL
#
# Responses:
#   ready NUL <pwd> NUL
#   modes NUL      Go saves the terminal's modes, then answers NUL on fd 4
#   reset NUL      Go sends a reset request (see __rc_postexec)
#   restore NUL    Go puts the modes back, then answers NUL on fd 4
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
set -g __rc_status 0

function __rc_send
    printf '%s\0' $argv >&3
end

function __rc_mark
    printf '\e]6973;%s;%s;%s\a' $argv[1] $__rc_nonce $argv[2] >/dev/tty
    printf '\e]6973;%s;%s;%s\a' $argv[1] $__rc_nonce $argv[2] >&2
end

function __rc_request
    set -l kind
    set -l id
    set -l text
    # read on a block reads a byte at a time; read redirected itself would
    # read ahead, into the next request.
    begin
        read -z kind
        switch $kind
            case run complete suggest
                read -z id
                read -z text
        end
    end </dev/fd/4
    switch $kind
        case run
            __rc_run $id $text
        case history
            set -l entries (history search --null | string split0)
            # Without __rc_postexec's hidden command, there until the next.
            set -l hidden (contains -i -- ' __rc_reset' $entries)
            and set -e entries[$hidden]
            __rc_send fishhistory (count $entries) $entries
        case complete
            __rc_complete $id $text
        case suggest
            set -l suggestion (__rc_suggestion $text | string collect)
            commandline -r ''
            __rc_send suggestion $id "$suggestion"
        case reset
            commandline -r ' __rc_reset'
            commandline -f execute
    end
end

# __rc_run <id> <command>: run a command as if typed and executed.
function __rc_run
    set -g __rc_id $argv[1]
    # Executing a blank command line does nothing at all.
    if test -z (string trim -- $argv[2] | string collect)
        __rc_mark start $__rc_id
        __rc_finish
        return
    end
    commandline -r -- $argv[2]
    # Executing a command line with an error in it only reports the error,
    # without the events that bracket a command, and executing an incomplete
    # one starts a new line in it. Fish's parser reports both, as bash
    # reports syntax errors.
    if not commandline --is-valid
        commandline -r ''
        __rc_mark start $__rc_id
        set -l fish (status fish-path)
        $fish --no-execute --command $argv[2]
        set -g __rc_status $status
        # Before 3.7, fish says 0 all the same.
        test $__rc_status -eq 0; and set -g __rc_status 127
        __rc_finish
        return
    end
    commandline -f execute
end

# Last of the handlers (it's defined after the user's), so the start marker
# follows what theirs print.
function __rc_preexec --on-event fish_preexec
    set -q __rc_resetting; and return
    set -q __rc_id; and __rc_mark start $__rc_id
end

# Each command should start with the terminal as config.fish left it. fish
# instead gives the next command the modes the last one left behind (`stty
# raw`, say), copied just before fish_postexec. So after each, Go puts the
# modes back during a hidden command (a leading space keeps it out of
# history), after which fish copies them. Only a key binding can execute a
# command line, so Go sends a request for it.
function __rc_postexec --on-event fish_postexec
    set -l last $status
    if set -q __rc_resetting
        set -e __rc_resetting
        __rc_send done $__rc_id $__rc_status $PWD
        set -e __rc_id
        return
    end
    set -g __rc_status $last
    set -q __rc_id; or return
    # The command's output ends here; what fish draws for the hidden
    # command is for nobody.
    __rc_mark done $__rc_id
    set -g __rc_resetting
    __rc_send reset
end

# The hidden command, which leaves $status as the user's command did.
function __rc_reset
    __rc_send restore
    begin
        read -z -l answer
    end </dev/fd/4
    return $__rc_status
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
# commands (Tab on an empty line) took many times as long as completing.
function __rc_complete
    commandline -r -- $argv[2]
    set -l word (commandline -ct)
    set -l found (complete --do-complete=$argv[2])
    commandline -r ''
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
    commandline -r -- $line
    set -l word (commandline -ct)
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
    commandline -r -- $argv[1]
    set -l words (commandline -o)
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

# Nothing the line editor draws is seen, so it needn't take any time. The
# title would be part of a command's output.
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

bind \U000F6973 __rc_request
# Vi mode's insert mode, too.
bind -M insert \U000F6973 __rc_request 2>/dev/null

# The terminal's modes as config.fish left them, for each command to start
# with (see __rc_postexec). The line editor hasn't changed them yet, unless
# this was loaded late, at the first prompt, by Go's hook (see fish.go):
# then they're the ones fish gives commands, while one runs.
__rc_send modes
if set -q __rc_late
    # Those fish gives a command, while one waits for the answer.
    command head -c 1 </dev/fd/4 >/dev/null
else
    begin
        read -z -l answer
    end </dev/fd/4
end

# Ready once the line editor is reading keys: now, if loaded at the prompt.
if set -q __rc_late
    __rc_send ready $PWD
else
    function __rc_ready --on-event fish_prompt
        functions -e __rc_ready
        __rc_send ready $PWD
    end
end
