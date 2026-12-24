# Raggedy Console command server for fish.
#
# Go starts `fish --login --init-command <this script>` as the leader of a
# new session whose controlling terminal is a pty, so this script runs after
# the user's config files. It reads requests in a loop (__rc_serve), which
# doesn't return, and runs each command with eval. (Fish can't read them as
# lines of fish, as bash does: it reads all of a pipe before it runs any.)
#
# What fish does for a command only in its line editor is done here:
# fish_preexec and fish_postexec, history, $CMD_DURATION, $status and
# $pipestatus carried from one command to the next. Abbreviations aren't
# expanded: that's for the editor the user types in.
#
# Fish 4 serves from here, so it never starts its line editor, unless
# canceled. Fish 3 serves from a key binding, which Go types at the line
# editor's prompt: only there has fish 3 the commandline builtin, which
# tokenizes, and only there (not in an event handler) does fish give
# commands the terminal. The line editor doesn't read while it serves.
#
# What else fish 3 lacks, it makes do without (see __rc_input,
# __rc_history_append and exit).
#
# Ctrl-C while fish itself runs something (a loop, a function) cancels all
# that fish is running, this loop too, back to its line editor, which can't
# be prevented. The line editor then draws its prompt, which has Go type the
# key that serves again (__rc_prompt), first finishing the command that was
# canceled; and a queued execute brings the line editor round to the next
# prompt, should that be canceled too.
#
# Variables a command sets must outlive it, as at a prompt, so the functions
# a command runs in don't shadow the top level's scope (-S), and use only
# globals, named __rc_*. A command's `set -l` is still lost.
#
# File descriptors on entry:
#   0, 1  the pty
#   2     stderr of commands (a pipe, so it stays separate from stdout)
# and, by the paths in RAGGEDY_REQUESTS and RAGGEDY_RESPONSES (see givePipes
# in driver.go), pipes for requests from Go and responses to it, both of
# NUL-terminated fields.
#
# Requests:
#   <nonce> NUL    the first, of our markers, as for bash
#   run NUL <id> NUL <command> NUL
#   history NUL
#   complete NUL <request id> NUL <command line up to the cursor> NUL
#   suggest NUL <request id> NUL <command line> NUL
#   resume NUL     the answer to interrupted (see __rc_serve)
#   wake NUL       after SIGINT: nothing (see interruptAsked in fish.go)
#   dir NUL prev|next|/<folder> NUL
#   variables NUL
#
# Responses:
#   ready NUL <pwd> NUL
#   modes NUL      Go saves the terminal's modes, then answers: NUL
#   latemodes NUL  the same, from the line editor's modes (see the end)
#   key NUL <key> NUL  Go types the key, which serves (see __rc_prompt)
#   interrupted NUL  serving again, after SIGINT: Go answers resume
#   exit NUL <status> NUL  fish 3 exits with this status (see exit)
#   elapsed NUL    Go answers the milliseconds since the run request: <ms> NUL
#   done NUL <id> NUL <status> NUL <pwd> NUL
#   fishhistory NUL <count> NUL <entry> NUL ... (newest first)
#   candidates NUL <request id> NUL <word> NUL <count of fields> NUL
#       <candidate> NUL ... <insert> NUL ... <description> NUL ...
#   suggestion NUL <request id> NUL <command line, longer, or empty> NUL
#   dir NUL <pwd> NUL
#   vars NUL <back> NUL <forward> NUL <value> NUL ...   after ready, done and
#       dir: whether prevd and nextd have where to go (or ""), then the
#       variables RAGGEDY_VARS names, in its order, "" if unset
#   variables NUL <count of fields> NUL <name> NUL <value> NUL x|"" NUL ...
#       x: exported
#
# Each command's output is bracketed by markers written to the pty and to the
# stderr pipe, as for bash:
#   ESC ] 6973 ; start ; <nonce> ; <id> BEL
#   ESC ] 6973 ; done ; <nonce> ; <id> BEL

if string match -q -r -- '^([0-2]|3\.0)\.' $version
    echo "The console needs fish 3.1 or later, and this is $version: install a newer one, or use bash or zsh (-shell)."
    exec false # they don't exit here
end

# Where Go's pipes are, opened each time they're used: fish's own descriptors
# go to all it runs.
set -g __rc_requests $RAGGEDY_REQUESTS
set -g __rc_responses $RAGGEDY_RESPONSES
set -e RAGGEDY_REQUESTS
set -e RAGGEDY_RESPONSES
# The first request is the nonce. It's not in the environment, which other
# programs can read in /proc. (For the block, see __rc_answer.)
begin
    read -z -g __rc_nonce
end <$__rc_requests
set -g __rc_vars (string split -n ' ' -- $RAGGEDY_VARS)
set -e RAGGEDY_VARS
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

if string match -q -r -- '^[0-3]\.' $version
    set -g __rc_fish3
    # The key that serves (see __rc_prompt): fish 3.1 reads only ASCII where
    # the locale isn't UTF-8.
    set -g __rc_key \e'[6973~'
    # __rc_input <line> <option>...: commandline's answer, with options, for
    # line, as commandline --input <line> gives in fish 4. Fish 3 has it only
    # for its line editor's command line, which is left empty, as a cancel
    # (see below) runs it.
    function __rc_input
        commandline -r -- $argv[1]
        commandline $argv[2..-1]
        set -l s $status
        commandline -r ''
        return $s
    end
    set -g __rc_fish (status fish-path)
    # __rc_is_valid <command>: whether it parses. (commandline can say, but
    # not before fish 3.4.)
    function __rc_is_valid
        printf '%s\n' $argv[1] | $__rc_fish --no-execute 2>/dev/null
    end
    # __rc_history_append <command>: as history append does in fish 4: onto
    # the history file, as fish writes it (escaping \ and newline), then
    # merged in.
    function __rc_history_append
        set -q fish_private_mode; and return
        set -l name fish
        set -q fish_history; and set name $fish_history
        test -n "$name"; or return
        set -l dir ~/.local/share/fish
        set -q XDG_DATA_HOME; and set dir $XDG_DATA_HOME/fish
        set -l cmd (string replace -a '\\' '\\\\' -- $argv[1] | string join '\n')
        mkdir -p $dir
        and printf '%s cmd: %s\n  when: %s\n' - "$cmd" (date +%s) >>$dir/$name'_history'
        and history merge
    end
    # A binding's status is put back as it was before its key, and fish 3
    # exits with that: Go learns the status exit was given instead.
    function exit
        set -g __rc_exit $status
        set -q argv[1]; and set -g __rc_exit $argv[1]
        builtin exit $argv
    end
    function __rc_exit --on-event fish_exit
        set -q __rc_exit; and __rc_send exit $__rc_exit
    end
else
    # A character of private use.
    set -g __rc_key \U000F6973
    function __rc_input
        commandline --input $argv[1] $argv[2..-1]
    end
    function __rc_is_valid
        __rc_input $argv[1] --is-valid
    end
    function __rc_history_append
        history append -- $argv[1]
    end
end

function __rc_send
    printf '%s\0' $argv >$__rc_responses
end

function __rc_send_vars
    set -l __rc_values
    for __rc_name in $__rc_vars
        set -a __rc_values "$$__rc_name"
    end
    __rc_send vars "$dirprev" "$dirnext" $__rc_values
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
    end <$__rc_requests
end

function __rc_serve -S
    # Go interrupts what fish works out for it (a completion, say) as a
    # command is run: it sends the command once it knows. Completions and
    # suggestions asked for until then Go has answered.
    if set -q __rc_ready
        __rc_send interrupted
        set -g __rc_skipping
    end
    # Canceled while it ran (see above).
    if set -q __rc_id
        set -g __rc_status 130
        set -g __rc_pipestatus 130
        __rc_finish
    end
    # Go puts the terminal's modes back as they were before the line editor's
    # (see below).
    if not set -q __rc_ready
        set -g __rc_ready
        set -g __rc_known (set --names)
        __rc_send ready $PWD
        __rc_send_vars
    end
    while true
        set -g __rc_kind
        set -g __rc_id_arg
        set -g __rc_text
        begin
            # The end of requests (Ctrl-D, as at a prompt), or Go has gone:
            # with the last command's status, as at a prompt.
            read -z -g __rc_kind; or exit $__rc_status
            switch $__rc_kind
                case run complete suggest
                    read -z -g __rc_id_arg
                    read -z -g __rc_text
                case dir
                    read -z -g __rc_text
            end
        end <$__rc_requests
        if set -q __rc_skipping
            switch $__rc_kind
                case complete suggest
                    continue
                case resume run
                    set -e __rc_skipping
            end
        end
        switch $__rc_kind
            case run
                __rc_run
            case dir
                __rc_dir $__rc_text
            case variables
                __rc_variables
            case history
                set -g __rc_entries (history search --null | string split0)
                __rc_send fishhistory (count $__rc_entries) $__rc_entries
                set -e __rc_entries
            case complete
                __rc_complete $__rc_id_arg $__rc_text 2>/dev/null
            case suggest
                # Quoted: one field, if empty.
                set -g __rc_line (__rc_suggestion $__rc_text 2>/dev/null | string collect)
                __rc_send suggestion $__rc_id_arg "$__rc_line"
                set -e __rc_line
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
    __rc_is_valid $__rc_cmd
    set -g __rc_valid $status
    if test $__rc_valid -eq 0
        emit fish_preexec $__rc_cmd
        if functions -q fish_should_add_to_history
            fish_should_add_to_history $__rc_cmd; and __rc_history_append $__rc_cmd
        else if not string match -q -- ' *' $__rc_cmd
            __rc_history_append $__rc_cmd
        end
    end
    # Run without Go's pipes, where they're inherited (macOS). The last
    # command's statuses come first, as a pipeline of their own on a
    # line of its own, which leaves fish's error messages as they'd be.
    # After eval, $pipestatus is eval's own: the command's is kept after it.
    # Cut short (Ctrl-C), it leaves eval's status alone.
    if test $__rc_valid -eq 0
        set -g __rc_last $__rc_pipestatus
        set -e __rc_pipestatus
        set -g __rc_stopped (__rc_stopped_jobs)
        eval (string join ' | ' "__rc_return "$__rc_last)\n$__rc_cmd\n'set -g __rc_pipestatus $pipestatus' 3>&- 4>&-
        set -q __rc_pipestatus; or set -g __rc_pipestatus $status
        __rc_say_stopped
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

# __rc_stopped_jobs: the jobs that are stopped (^Z), the last used first, as
# their number, a tab, and their command.
function __rc_stopped_jobs
    jobs 2>/dev/null | string replace -f -r '^(\d+)\t.*\bstopped\t' '$1\t'
end

# __rc_say_stopped: says that the command was suspended, as fish does at a
# prompt: it left a stopped job, or stopped again one it went on with.
function __rc_say_stopped
    set -l job (__rc_stopped_jobs)[1]
    test -n "$job"; or return
    if not contains -- $job $__rc_stopped; or string match -q -r '\bfg\b' -- $__rc_cmd
        set -l parts (string split -m 1 \t -- $job)
        echo "fish: Job $parts[1], '$parts[2]' has stopped" >&2
    end
end

# __rc_variables: sends the variables exported, and those set since the
# startup files ran (not in __rc_known).
function __rc_variables
    set -l __rc_exported (set --names --export)
    set -l __rc_list
    for __rc_name in (set --names --global; set --names --universal)
        if contains -- $__rc_name $__rc_exported
            set -a __rc_list $__rc_name "$$__rc_name" x
        else if not string match -q -r -- '^(__rc_.*|CMD_DURATION|dirprev|dirnext|__fish.*)$' $__rc_name
            and not contains -- $__rc_name $__rc_known
            set -a __rc_list $__rc_name "$$__rc_name" ''
        end
    end
    __rc_send variables (count $__rc_list) $__rc_list
end

# __rc_dir prev|next|/<folder>: back or forward through the directories fish
# has been in, as Alt-Left and Alt-Right do in fish's line editor; or to a
# folder, as cd goes, if it can.
function __rc_dir -S
    if string match -q '/*' -- $argv[1]
        cd $argv[1] >/dev/null 2>&1
    else if test $argv[1] = prev
        prevd >/dev/null 2>&1
    else
        nextd >/dev/null 2>&1
    end
    __rc_send dir $PWD
    __rc_send_vars
end

function __rc_return
    return $argv[1]
end

function __rc_finish
    __rc_mark done $__rc_id
    __rc_send done $__rc_id $__rc_status $PWD
    __rc_send_vars
    set -e __rc_id
end

# __rc_complete <request id> <line>: complete the last word of line, as Tab
# would at the end of it. The candidates are whole words; each is also sent
# quoted for the command line, where word is the word as typed, and with its
# description. A list at a time: a function called for each of thousands of
# commands (Tab on an empty line) takes many times as long as completing.
function __rc_complete
    set -l word (__rc_input $argv[2] -ct)
    set -l found (complete --do-complete=$argv[2])
    set -l candidates (string replace -r '\t.*' '' -- $found)
    set -l details (string replace -r '^[^\t]*\t?' '' -- $found)
    __rc_send candidates $argv[1] "$word" (math 3 \* (count $found)) \
        $candidates (__rc_quote $word $candidates) $details
end

# __rc_suggestion <line>: what fish's autosuggestion would make of line,
# typed with the cursor at the end, or nothing: the newest command in history
# that starts with it and would run here, or else the line with its last word
# completed (see __rc_plain_completions). Fish also leaves out commands with
# paths that are gone, and falls back to history matched without case.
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
    set -l word (__rc_input $line -ct)
    for c in (__rc_plain_completions $line "$word")
        set -l insert (__rc_quote "$word" (string split -m 1 \t -- $c)[1])
        set -l n (string length -- "$word")
        # Only one that goes on from the word as typed.
        if test $n -eq 0; or test (string sub -l $n -- $insert) = "$word"
            printf '%s%s' $line (string sub -s (math $n + 1) -- $insert)
        end
        return
    end
end

# __rc_plain_completions <line> <last word>: the commands, files and variables
# the last word could be; for cd, only directories. Not what the command's own
# completions say, which may run anything: git's run git, which in a repo from
# elsewhere runs what its config says to. That's for Tab, not for typing;
# fish's own suggestions run nothing either.
function __rc_plain_completions
    set -l words (__rc_input $argv[1] -opc)
    if not set -q words[1]
        complete --do-complete=$argv[2]
    else if test "$words[1]" = cd
        complete --do-complete="'' $argv[2]" | string match -r '.*/$'
    else
        complete --do-complete="'' $argv[2]"
    end
end

# __rc_runs_here <command>: whether a command from history would run here, as
# fish checks: cd's directory exists and isn't this one, or the command does.
function __rc_runs_here
    set -l words (__rc_input $argv[1] -o)
    if test "$words[1]" = cd; and set -q words[2]; and not string match -q -- '-*' $words[2]
        set -l dir (string replace -r -- '^~' $HOME $words[2])
        test -d $dir; and test (builtin realpath -- $dir) != (builtin realpath -- $PWD)
        return
    end
    type -q -- $words[1]
end

# __rc_quote <word> <candidate>...: each candidate quoted as it would be put
# in place of word, a line each: in the word's open quote, if it has one, or
# else escaped; but for a leading ~, or a leading variable typed as one. The
# rest is a file's name, which may be anything: (rm -r ~), say.
function __rc_quote
    set -l word $argv[1]
    set -l c $argv[2..-1]
    set -q c[1]; or return
    switch $word
        case '$*'
            string escape --no-quoted -- $c | string replace -r '^\\\\(\$\w)' '$1'
        case "'*"
            string replace -a '\\' '\\\\' -- $c | string replace -a "'" "\\'" | string replace -r '^' "'"
        case '"$*'
            __rc_in_double $c | string replace -r '^(\\\\(?=\$\w))?' '"'
        case '"*'
            __rc_in_double $c | string replace -r '^' '"'
        case '*'
            string escape --no-quoted -- $c | string replace -r '^\\\\~' '~'
    end
end

# Not by a regex: what a backslash in its replacement means has changed.
function __rc_in_double
    string replace -a '\\' '\\\\' -- $argv | string replace -a '"' '\\"' | string replace -a '$' '\\$'
end

# The line editor runs only after a cancel, before this loads late (see
# fish.go), or for fish 3; what it draws then should be as little as can be.
function fish_title
end
function fish_right_prompt
end
function fish_mode_prompt
end
set -g fish_greeting
set -g fish_autosuggestion_enabled 0
function fish_prompt
end

# __rc_quiet: fish's own handlers of fish_preexec and fish_postexec, which
# set the terminal up for the line editor (the cursor's shape in vi mode,
# bracketed paste, focus reports), go: they'd write to commands' output.
function __rc_quiet
    functions -e fish_vi_cursor_handle fish_vi_cursor_handle_preexec \
        __fish_enable_bracketed_paste __fish_disable_bracketed_paste \
        __fish_enable_focus __fish_disable_focus
end
__rc_quiet

# Serving, from the line editor: fish 3's start, and back after a cancel.
# The queued execute runs only if serving returns, which it doesn't, unless
# canceled: then it ends the line editor's empty command line, so the next
# prompt serves again.
function __rc_serve_line -S
    set -e __rc_keyed
    commandline -f execute
    __rc_serve
end
# In a binding, whose key Go types, once, as the prompt is drawn: by then
# the user's bindings and fish's handlers are set. Not in fish_prompt's
# event: fish gives the terminal to no command run in an event handler.
function __rc_prompt
    __rc_quiet
    bind $__rc_key __rc_serve_line
    # Vi mode's insert mode, too.
    bind -M insert $__rc_key __rc_serve_line 2>/dev/null
    set -q __rc_keyed; and return
    set -g __rc_keyed
    __rc_send key $__rc_key
end
function fish_prompt
    __rc_prompt
end

# The terminal's modes as config.fish left them, for each command to start
# with: Go puts them back when this is ready and after each command. The line
# editor hasn't changed them yet, unless this was loaded late, at the first
# prompt, by Go's hook (see fish.go): then Go undoes what it changes.
if set -q __rc_late
    __rc_send latemodes
else
    __rc_send modes
end
__rc_answer >/dev/null
# Fish 4 serves from here; fish 3, and either loaded late, from the line
# editor's prompt.
if not set -q __rc_fish3; and not set -q __rc_late
    __rc_serve
end
