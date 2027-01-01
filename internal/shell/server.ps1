# Raggedy Console command server for PowerShell: 7, and the 5.1 that comes with
# Windows, so nothing here is newer than that, or other than ASCII (which 5.1
# would read by the system's code page).
#
# PowerShell is made to have its line editor replaced: its console calls a
# function, PSConsoleHostReadLine, for each command line, which is usually
# PSReadLine's. Here it's ours, and answers with what Go asks to run. So
# PowerShell's own loop runs commands, as at a prompt: $?, errors, ^C, exit and
# Get-History are all its own.
#
# Go starts `pwsh -NoExit -Command <load this script>` as the leader of a new
# session whose controlling terminal is a pty. That runs after the user's
# profiles, and then the loop starts.
#
# The loop calls:
#   prompt                  once a command has ended, however it did
#   PSConsoleHostReadLine   for the next
#   Out-Default             with what a command gives, to show
#
# What PSReadLine does, other than edit, is done here: it keeps the history.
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
#   dir NUL prev|next|/<folder> NUL
#   variables NUL
#
# Responses:
#   ready, done, dir, vars, variables   as for bash
#   pshistory NUL <count> NUL <entry> NUL ... (oldest first)
#   candidates NUL <request id> NUL <word> NUL <count of fields> NUL
#       <text> NUL <name> NUL <kind> NUL <description> NUL ...
#   suggestion NUL <request id> NUL <command line, longer, or empty> NUL
#
# Each command's output is bracketed by markers written to the pty and to the
# stderr pipe, as for bash.

# All that's ours, but for functions, which are named __rc_*.
$global:__rc = @{
    Requests  = $null
    Responses = $null
    Reading   = $null # the read that's waiting for more requests
    Buffer    = New-Object byte[] 65536
    Input     = New-Object System.IO.MemoryStream # bytes of requests read, not yet taken
    Nonce     = $null
    Windows   = [IO.Path]::DirectorySeparatorChar -eq '\'
    Vars      = @($env:RAGGEDY_VARS -split ' ' | Where-Object { $_ })
    Running   = $null # the running command's id
    Code      = 0     # the last command's status
    Ok        = $true # $? after it
    LastError = $null # $Error[0] as last seen
    LastExit  = $null # $LASTEXITCODE as last seen
    LastId    = 0     # the last command's in Get-History
    Dir       = $null
    Prev      = New-Object System.Collections.Generic.List[string]
    Next      = New-Object System.Collections.Generic.List[string]
    History   = New-Object System.Collections.Generic.List[string]
    Known     = $null # variables there were at first
    Utf8      = New-Object System.Text.UTF8Encoding $false
}
# __rc_open <path> In|Out: a pipe of Go's: on Windows, a named one.
function global:__rc_open($path, $direction) {
    if ($path -like '\\.\pipe\*') {
        $pipe = New-Object System.IO.Pipes.NamedPipeClientStream '.', $path.Substring(9), $direction, Asynchronous
        $pipe.Connect(5000)
        return $pipe
    }
    $access = if ($direction -eq 'In') { 'Read' } else { 'Write' }
    New-Object System.IO.FileStream $path, Open, $access, ReadWrite
}
$__rc.Requests = __rc_open $env:RAGGEDY_REQUESTS In
$__rc.Responses = __rc_open $env:RAGGEDY_RESPONSES Out
# On Windows, one that's empty is none.
Remove-Item env:RAGGEDY_REQUESTS, env:RAGGEDY_RESPONSES, env:RAGGEDY_VARS -ErrorAction Ignore

# __rc_send <field>...: sends a response. A list is a field for each.
function global:__rc_send {
    $fields = foreach ($arg in $args) { $arg }
    $bytes = $__rc.Utf8.GetBytes(($fields -join "`0") + "`0")
    $__rc.Responses.Write($bytes, 0, $bytes.Length)
    $__rc.Responses.Flush()
}

# __rc_take <count>: the next fields of requests, once there are that many, or
# nothing at their end.
#
# ^C can come at any time, and stops what runs here; but not while it waits for
# a read, which then returns as if nothing was. So what's read is kept in $__rc
# until it's all there: what was stopped goes on where it was.
function global:__rc_take($count) {
    while ($true) {
        $bytes = $__rc.Input.ToArray()
        $end = -1
        for ($found = 0; $found -lt $count; $found++) {
            $end = [Array]::IndexOf($bytes, [byte]0, $end + 1)
            if ($end -lt 0) { break }
        }
        if ($end -ge 0) {
            $rest = New-Object System.IO.MemoryStream
            $rest.Write($bytes, $end + 1, $bytes.Length - $end - 1)
            $__rc.Input = $rest
            return $__rc.Utf8.GetString($bytes, 0, $end).Split([char]0)
        }
        if (-not $__rc.Reading) {
            $__rc.Reading = $__rc.Requests.ReadAsync($__rc.Buffer, 0, $__rc.Buffer.Length)
        }
        $n = $__rc.Reading.GetAwaiter().GetResult()
        if ($n -eq 0) { return }
        $__rc.Input.Write($__rc.Buffer, 0, $n); $__rc.Reading = $null
    }
}

# __rc_mark start|done: marks where the command's output starts, or ends.
function global:__rc_mark($what) {
    $mark = "$([char]27)]6973;$what;$($__rc.Nonce);$($__rc.Running)$([char]7)"
    # Windows' console has a screen of its own, which each command gets empty: what
    # the last one left there would come again when some of it is drawn again.
    if ($__rc.Windows -and $what -eq 'start') { [Console]::Out.Write("$([char]27)[H$([char]27)[2J$([char]27)[3J") }
    [Console]::Out.Write($mark)
    [Console]::Error.Write($mark)
}

# The folder it's in, or was before it went to what isn't one (the registry).
function global:__rc_dir { $ExecutionContext.SessionState.Path.CurrentFileSystemLocation.ProviderPath }

# __rc_moved: notes the folder it's in, if that's another.
function global:__rc_moved {
    $dir = __rc_dir
    if ($dir -eq $__rc.Dir) { return }
    $__rc.Prev.Add($__rc.Dir)
    $__rc.Next.Clear()
    $__rc.Dir = $dir
}

function global:__rc_send_vars {
    $values = foreach ($name in $__rc.Vars) { [string][Environment]::GetEnvironmentVariable($name) }
    $back = if ($__rc.Prev.Count) { $__rc.Prev[$__rc.Prev.Count - 1] }
    $forward = if ($__rc.Next.Count) { $__rc.Next[$__rc.Next.Count - 1] }
    __rc_send vars $back $forward $values
}

# __rc_fail: fails, without a word, for $? to be false.
function global:__rc_fail {
    [CmdletBinding()] param()
    $PSCmdlet.WriteError([System.Management.Automation.ErrorRecord]::new([Exception]::new(), '', 'NotSpecified', $null))
}

# __rc_ended <ok>: notes the status of the running command, which has ended with
# $? ok.
function global:__rc_ended($ok) {
    $last = Get-History -Count 1
    # A blank line, or a comment, runs nothing, and leaves the status.
    if ($last -and $last.Id -ne $__rc.LastId) {
        $__rc.LastId = $last.Id
        # A program's status is a new object each time, if the same number.
        $exit = $global:LASTEXITCODE
        $ran = -not [object]::ReferenceEquals($exit, $__rc.LastExit)
        $__rc.Code = if ($ok) { 0 }
        elseif ("$($last.ExecutionStatus)" -eq 'Stopped') { 130 }
        elseif ($ran -and $exit) { $exit }
        # Some commands leave $? be, as one that only defines a function: it's
        # the last one's then, if that failed and there's no new error.
        elseif (-not $__rc.Ok -and [object]::ReferenceEquals($global:Error[0], $__rc.LastError)) { 0 }
        else { 1 }
        $__rc.Ok = $ok
        $__rc.LastExit = $exit
        $__rc.LastError = $global:Error[0]
    }
}

# __rc_finish: says that the running command has ended.
function global:__rc_finish {
    __rc_moved
    __rc_mark done
    __rc_send done $__rc.Running $__rc.Code $__rc.Dir
    $__rc.Running = $null
    __rc_send_vars
}

# __rc_serve: answers requests until there's a command to run, which it returns.
function global:__rc_serve {
    while ($true) {
        $kind = __rc_take 1
        if (-not $kind) { return "exit $($__rc.Code)" }
        switch ($kind) {
            run {
                $id, $command = __rc_take 2
                $__rc.Running = $id
                __rc_remember $command
                __rc_mark start
                if (-not (__rc_incomplete $command)) { return $command }
                $__rc.Code = 1
                __rc_finish
            }
            complete { $id, $line = __rc_take 2; __rc_complete $id $line }
            suggest { $id, $line = __rc_take 2; __rc_send suggestion $id (__rc_suggestion $line) }
            dir { __rc_go (__rc_take 1) }
            history { __rc_load_history; __rc_send pshistory $__rc.History.Count $__rc.History }
            variables { __rc_variables }
        }
    }
}

# __rc_incomplete <command>: whether there's more of it to come, as after an open
# brace, which is said. PowerShell's loop would ask for the rest, endlessly.
function global:__rc_incomplete($command) {
    $errors = $null
    [void][System.Management.Automation.Language.Parser]::ParseInput($command, [ref]$null, [ref]$errors)
    foreach ($e in $errors) {
        if ($e.IncompleteInput) {
            [Console]::Error.Write("ParserError: $($e.Message)" + [Environment]::NewLine)
            return $true
        }
    }
    $false
}

# __rc_go prev|next|/<folder>: back or forward through the folders it has been
# in, or to one, if it can.
function global:__rc_go($to) {
    if ($to -eq 'prev' -or $to -eq 'next') {
        if ($to -eq 'prev') { $from = $__rc.Prev; $onto = $__rc.Next }
        else { $from = $__rc.Next; $onto = $__rc.Prev }
        if ($from.Count) {
            Set-Location -LiteralPath $from[$from.Count - 1] -ErrorAction Ignore
            $from.RemoveAt($from.Count - 1)
            $onto.Add($__rc.Dir)
            $__rc.Dir = __rc_dir
        }
    } else {
        Set-Location -LiteralPath $to -ErrorAction Ignore
        __rc_moved
    }
    __rc_send dir $__rc.Dir
    __rc_send_vars
}

# __rc_variables: sends the environment's, and those set since the profiles ran.
function global:__rc_variables {
    $list = New-Object System.Collections.Generic.List[string]
    foreach ($v in Get-ChildItem env:) { $list.AddRange([string[]]($v.Name, $v.Value, 'x')) }
    foreach ($v in Get-Variable -Scope Global) {
        if (-not $__rc.Known.Contains($v.Name)) { $list.AddRange([string[]]($v.Name, "$($v.Value)", '')) }
    }
    __rc_send variables $list.Count $list
}

# The history is PSReadLine's file: an entry a line, with a backtick before each
# newline in it.

function global:__rc_history_option {
    if (Get-Command Get-PSReadLineOption -ErrorAction Ignore) { Get-PSReadLineOption }
}

function global:__rc_load_history {
    $options = __rc_history_option
    if (-not $options -or -not [IO.File]::Exists($options.HistorySavePath)) { return }
    $text = [IO.File]::ReadAllText($options.HistorySavePath).Replace("`r`n", "`n").Replace("```n", "`0")
    $entries = $text.Split([char[]]"`n", [StringSplitOptions]::RemoveEmptyEntries)
    $__rc.History.Clear()
    for ($i = [Math]::Max(0, $entries.Length - 1000); $i -lt $entries.Length; $i++) {
        $__rc.History.Add($entries[$i].Replace("`0", "`n"))
    }
}

# __rc_remember <command>: adds it to the history, if PSReadLine would: its
# handler, which is the user's or its own, keeps secrets out of the file.
function global:__rc_remember($command) {
    $entries = $__rc.History
    if ([string]::IsNullOrWhiteSpace($command) -or ($entries.Count -and $entries[$entries.Count - 1] -ceq $command)) { return }
    $options = __rc_history_option
    $keep = 'MemoryAndFile'
    if ($options.AddToHistoryHandler) { $keep = "$($options.AddToHistoryHandler.Invoke($command))" }
    if ($keep -in 'False', 'SkipAdding') { return }
    $entries.Add($command)
    if ($keep -eq 'MemoryOnly' -or -not $options -or "$($options.HistorySaveStyle)" -eq 'SaveNothing') { return }
    [void][IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($options.HistorySavePath))
    [IO.File]::AppendAllText($options.HistorySavePath, $command.Replace("`r", '').Replace("`n", "```n") + "`n", $__rc.Utf8)
}

# __rc_suggestion <line>: the newest command in the history that starts with
# line, which is what PSReadLine suggests.
function global:__rc_suggestion($line) {
    if (-not $line) { return }
    for ($i = $__rc.History.Count - 1; $i -ge 0; $i--) {
        $entry = $__rc.History[$i]
        if ($entry.Length -gt $line.Length -and $entry.StartsWith($line, [StringComparison]::Ordinal)) { return $entry }
    }
}

# __rc_complete <request id> <line>: what Tab at the end of line would offer.
function global:__rc_complete($id, $line) {
    $found = TabExpansion2 -inputScript $line -cursorColumn $line.Length
    $fields = New-Object System.Collections.Generic.List[string]
    foreach ($m in $found.CompletionMatches) {
        if ($fields.Count -ge 4000) { break }
        $fields.AddRange([string[]]($m.CompletionText, $m.ListItemText, "$($m.ResultType)", $m.ToolTip))
    }
    $word = if ($fields.Count) { $line.Substring($found.ReplacementIndex) }
    __rc_send candidates $id $word $fields.Count $fields
}

# Both of these set aside what a user may set that would break them: strict mode,
# and stopping at errors. And each puts back what a command may have replaced, by
# loading a profile again, say: so a prompt of the user's is shown once, at the
# end of that.

function global:prompt {
    $ok = $?
    Set-StrictMode -Off
    $ErrorActionPreference = 'SilentlyContinue'
    if ($__rc.Running) { __rc_ended $ok; __rc_finish }
    __rc_ours
    ' '
}

function global:PSConsoleHostReadLine {
    $ok = $?
    Set-StrictMode -Off
    $ErrorActionPreference = 'SilentlyContinue'
    if (-not $__rc.Known) {
        $__rc.Known = [System.Collections.Generic.HashSet[string]]::new([string[]]@(Get-Variable -Scope Global | ForEach-Object Name))
        $__rc.Dir = __rc_dir
        $__rc.LastExit = $global:LASTEXITCODE
        $__rc.Nonce = (__rc_take 1)
        __rc_load_history
        __rc_send ready $__rc.Dir
        __rc_send_vars
    }
    if ($__rc.Running) { __rc_ended $ok; __rc_finish } # without our prompt
    __rc_ours
    __rc_serve
}

# Out-Default, which PowerShell ends each command with, writes errors to the
# terminal when it has one: they go to stderr here, where they're told apart.
# Programs still get the terminal itself, which this must be named so for.
function global:Out-Default {
    [CmdletBinding()]
    param([switch]$Transcript, [Parameter(ValueFromPipeline)][psobject]$InputObject)
    begin {
        $ok = $? # the last command's, which this one may ask for
        $show = { Microsoft.PowerShell.Core\Out-Default -Transcript:$Transcript }.GetSteppablePipeline()
        $show.Begin($true)
        if (-not $ok) { __rc_fail -ErrorAction Ignore }
    }
    process {
        if ($InputObject -is [System.Management.Automation.ErrorRecord]) {
            [Console]::Error.Write((Microsoft.PowerShell.Utility\Out-String -InputObject $InputObject).Trim() + [Environment]::NewLine)
        } else { $show.Process($InputObject) }
    }
    end {
        $ok = $? # this command's
        $show.End()
        if (-not $ok) { __rc_fail -ErrorAction Ignore }
    }
}

# __rc_ours: has these functions be ours, as above.
$__rc.Ours = @{}
foreach ($name in 'prompt', 'PSConsoleHostReadLine', 'Out-Default') {
    $__rc.Ours[$name] = (Get-Item "function:$name").ScriptBlock
}
function global:__rc_ours {
    foreach ($name in $__rc.Ours.Keys) {
        if ((Get-Item "function:$name" -ErrorAction Ignore).ScriptBlock -ne $__rc.Ours[$name]) {
            Set-Item "function:global:$name" $__rc.Ours[$name]
        }
    }
}
