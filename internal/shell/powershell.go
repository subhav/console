package shell

import (
	_ "embed"
	"os/exec"
	"strconv"
	"strings"
)

//go:embed server.ps1
var powershellScript string

// powershellDriver is PowerShell, whose own loop runs commands, asking
// server.ps1 for each.
type powershellDriver struct{ baseDriver }

// launch is PowerShell, to serve, with fds as fish's. server.ps1 is loaded as
// text, after the user's profiles: whether files of scripts may run is a
// setting of Windows', by which at first they may not.
func (p *powershellDriver) launch(l launch) (*exec.Cmd, error) {
	script, err := l.writeFile("server.ps1", powershellScript)
	if err != nil {
		return nil, err
	}
	load := ". ([scriptblock]::Create([IO.File]::ReadAllText(" + powershellQuote(script) + ")))"
	cmd := exec.Command(l.path, "-Login", "-NoLogo", "-NoExit", "-Command", load)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = l.tty, l.tty, l.stderr
	// What changes the prompt would write it to the end of the command that
	// has it do so: a venv's Activate.ps1, which we show by itself.
	cmd.Env = append(l.serverEnv(), "VIRTUAL_ENV_DISABLE_PROMPT=1")
	if err := p.givePipes(cmd, l); err != nil {
		return nil, err
	}
	return cmd, p.send(l.nonce)
}

func powershellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// ready: .NET, which PowerShell runs on, looks after the terminal's modes: it
// has its own while PowerShell runs, and gives each program those there were.
func (*powershellDriver) ready() {}

// quiet: the prompt it writes between commands, and what .NET does to the
// terminal.
func (*powershellDriver) quiet() bool { return true }

// modeOf: .NET keeps the terminal from echoing or editing lines while PowerShell
// runs, though nothing reads it, unless PowerShell asks for something
// (Read-Host).
func (p *powershellDriver) modeOf(m Mode) Mode {
	if !m.Canonical && !p.s.beingRead() && len(sessionPIDs(p.s.process.Pid)) == 1 {
		m.Echo, m.Canonical = true, true
	}
	return m
}

// jobControl: what it runs shares its process group, as Oils' does.
func (*powershellDriver) jobControl() bool { return false }

func (p *powershellDriver) send(fields ...string) error { return writeFields(p.s.requests, fields...) }

func (p *powershellDriver) run(id int, command string) error {
	return p.send("run", strconv.Itoa(id), command)
}

func (p *powershellDriver) complete(req int, before string) error {
	return p.s.request("complete", strconv.Itoa(req), before)
}

func (p *powershellDriver) suggest(req int, line string) error {
	return p.s.request("suggest", strconv.Itoa(req), line)
}

func (p *powershellDriver) control(kind string, in *responses) Event {
	switch kind {
	case "pshistory":
		return History{Entries: in.fields()}
	case "suggestion":
		return Suggestion{Req: in.number(), Line: in.field()}
	case "candidates":
		return Completions{Req: in.number(), Word: in.field(), Items: powershellCompletions(in.fields())}
	}
	return nil
}

// powershellCompletions makes Completions of PowerShell's: for each, the text
// to insert, its name, its kind (a CompletionResultType) and its description.
func powershellCompletions(fields []string) []Completion {
	items := make([]Completion, 0, len(fields)/4)
	for ; len(fields) >= 4; fields = fields[4:] {
		c := Completion{Insert: fields[0], Label: fields[1]}
		kind, about := fields[2], strings.TrimSpace(fields[3])
		about, _, _ = strings.Cut(about, "\n")
		if about != c.Insert && about != c.Label && !strings.HasPrefix(kind, "Provider") { // whose is its full path
			c.Detail = strings.TrimSpace(about)
		}
		switch kind {
		case "ProviderContainer": // a folder
			c.Label += "/"
			if !strings.ContainsAny(c.Insert, `'"`) {
				c.Insert += "/"
			}
			c.NoSpace = true
		case "Property", "Method", "Variable", "Namespace", "Type":
			c.NoSpace = true // with more to come, perhaps
		}
		items = append(items, c)
	}
	return items
}
