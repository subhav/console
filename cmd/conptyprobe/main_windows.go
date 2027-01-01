package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/windows"
)

// Each command is given this long, then ^C, then given up on.
const patience = 8 * time.Second

func main() {
	if len(os.Args) > 1 && os.Args[1] == "inside" {
		inside(os.Args[2:])
		return
	}
	server := flag.String("server", "server.ps1", "internal/shell/server.ps1")
	out := flag.String("o", "conpty.txt", "where to write what came")
	only := flag.String("only", "", "try only shells with this in their name")
	flag.Parse()
	dir, err := os.MkdirTemp("", "conptyprobe-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(dir)
	script, err := filepath.Abs(*server)
	if err != nil {
		log.Fatal(err)
	}
	r := &report{}
	v := windows.RtlGetVersion()
	r.say("Windows %d.%d.%d", v.MajorVersion, v.MinorVersion, v.BuildNumber)
	apis := []api{builtIn}
	if a, err := shipped(dir); err != nil {
		r.say("No newer ConPTY: %v", err)
	} else {
		apis = append(apis, a)
	}
	for _, a := range apis {
		for _, sh := range shells(script) {
			if !strings.Contains(sh.name, *only) {
				continue
			}
			if _, err := exec.LookPath(sh.args[0]); err != nil {
				r.say("No %s here", sh.args[0])
				continue
			}
			log.Printf("%s, in %s", sh.name, a.name)
			r.say("\n======== %s, in %s", sh.name, a.name)
			// One that never ends a command is started again for the next.
			for again := 0; len(sh.cases) > 0 && again < 4; again++ {
				left, err := probe(r, a, sh)
				if err != nil {
					r.say("gave up: %v", err)
				}
				if len(left) == len(sh.cases) {
					break // it never started
				}
				sh.cases = left
			}
		}
	}
	if err := os.WriteFile(*out, r.private(), 0o644); err != nil {
		log.Fatal(err)
	}
	log.Println("wrote", *out)
}

// report is the text of what came.
type report struct{ bytes.Buffer }

func (r *report) say(format string, args ...any) { fmt.Fprintf(r, format+"\n", args...) }

// private is the report, without the names of who ran it, and where.
func (r *report) private() []byte {
	text := r.String()
	for _, name := range []string{"USERPROFILE", "USERNAME", "COMPUTERNAME"} {
		if value := os.Getenv(name); value != "" {
			text = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(strings.ReplaceAll(value, `\`, `\\`))).ReplaceAllLiteralString(text, "<"+name+">")
			text = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(value)).ReplaceAllLiteralString(text, "<"+name+">")
		}
	}
	return []byte(text)
}

// kind is a shell to try, and how it's asked to run a command.
type kind struct {
	name  string
	args  []string
	cmd   bool // it's cmd
	typed bool // it reads commands from the terminal, and not from a pipe
	cases []try
}

// try is a command, and what's done as it runs.
type try struct {
	command string
	typed   string // once it has run a moment
	resize  bool   // then, too
}

// Where both shells run the same.
var programs = []try{
	{command: `cmd /d /c "echo out& echo err>&2& exit 3"`},
	{command: `ping -n 2 127.0.0.1`},
	{command: `curl.exe --version`},
	{command: `git --version`},
	{command: `git -c color.ui=always log --oneline -3`},
	{command: `python -c "import sys,time; [(print('\r%d%%' % i, end='', flush=True), time.sleep(.05)) for i in range(0,101,20)]; print(); print('é 世界 😀', sys.stdout.isatty(), sys.stderr.isatty())"`},
	{command: `cmd /d /c "for /l %i in (1,1,120) do @echo line %i"`},
	{command: `cmd /d /c "echo ` + strings.Repeat("0123456789", 20) + `"`},
	{command: `cmd /d /c "echo before& cls& echo after"`},
	{command: `cmd /d /c "color 1f& echo blue& color"`},
	{command: `cmd /d /c "set /p NAME=Name: & call echo hi %NAME%"`, typed: "Ann\r"},
	{command: `cmd /d /c pause`, typed: "x"},
	{command: `choice /c yn /m Sure`, typed: "y"},
	{command: `cmd /d /c "echo one& ping -n 3 127.0.0.1 >nul& echo two"`, resize: true},
	{command: `ping -n 30 127.0.0.1`, typed: "\x03"},
	{command: `timeout /t 1`},
	{command: `more.com C:\Windows\win.ini`, typed: "q"},
}

func shells(script string) []kind {
	// No profiles, and nothing kept in the history.
	load := "Set-PSReadLineOption -HistorySaveStyle SaveNothing; . ([scriptblock]::Create([IO.File]::ReadAllText('" + strings.ReplaceAll(script, "'", "''") + "')))"
	flags := []string{"-NoLogo", "-NoProfile", "-NoExit", "-Command", load}
	powershell := append([]try{
		{command: `'hi'`},
		{command: `"$? $LASTEXITCODE $([Console]::IsInputRedirected) $([Console]::IsOutputRedirected) $([Console]::IsErrorRedirected)"`},
		{command: `1/0`},
		{command: `Get-Item C:\none`},
		{command: `"$? $($Error.Count)"`},
		{command: `if (1) {`},
		{command: `'é 世界 😀'`},
		{command: `"$([Console]::OutputEncoding.WebName) $([Console]::InputEncoding.WebName) $($OutputEncoding.WebName)"`},
		{command: `Get-ChildItem C:\Windows\System32\drivers\etc | Select-Object Name, Length`},
		{command: `Write-Warning careful; Write-Host -ForegroundColor Red red`},
		{command: `1..3 | ForEach-Object { Write-Progress -Activity Copying -PercentComplete ($_*30); Start-Sleep -Milliseconds 200 }; 'done'`},
		{command: `$n = Read-Host Name; "hi $n"`, typed: "Ann\r"},
		{command: `Clear-Host; 'cleared'`},
		{command: `Start-Sleep 20`, typed: "\x03"},
		{command: `'still here'`},
		{command: `cd C:\Windows`},
	}, programs...)
	cmd := append([]try{
		{command: `echo hi`},
		{command: `nosuch`},
		{command: `cd /d C:\Windows`},
		{command: `set X=a b`},
		{command: `echo %X% %CD%`},
		{command: `for %i in (1 2) do @echo %i`},
		{command: `if exist C:\Windows (echo yes) else (echo no)`},
		{command: `if 1==1 (`},
		{command: `echo a)`},
		{command: `echo "a & b" ^& c | findstr a`},
		{command: `echo é 世界 😀`},
		{command: `dir /b C:\Windows\System32\drivers\etc`},
		{command: `set /p NAME=Name: `, typed: "Ann\r"},
		{command: `echo %NAME%`},
		{command: `exit /b 4`},
		{command: `echo %ERRORLEVEL%`},
	}, programs...)
	return []kind{
		{name: "Windows PowerShell", args: append([]string{"powershell.exe"}, flags...), cases: powershell},
		{name: "PowerShell 7", args: append([]string{"pwsh.exe"}, flags...), cases: powershell},
		{name: "cmd, its commands from a pipe", args: []string{"cmd.exe", "/d", "/q"}, cmd: true, cases: cmd},
		{name: "cmd, its commands typed", args: []string{"cmd.exe", "/d"}, cmd: true, typed: true, cases: cmd},
	}
}

// event is what came, when.
type event struct {
	at     time.Duration
	stream string
	data   string
}

// session is a shell in a terminal.
type session struct {
	kind
	term     *terminal
	requests *os.File
	process  windows.Handle
	begun    time.Time

	mu     sync.Mutex
	events []event
}

const nonce = "n0nce"

// probe runs a shell's cases, and returns those after one that never ended.
func probe(r *report, a api, sh kind) (left []try, err error) {
	s := &session{kind: sh, begun: time.Now()}
	if s.term, err = a.open(100, 30); err != nil {
		return sh.cases, err
	}
	id := fmt.Sprintf("conptyprobe-%d-%d-", os.Getpid(), s.begun.UnixNano())
	var paths [4]string
	var ours [4]*os.File
	for i, name := range []string{"requests", "responses", "stderr", "watch"} {
		if paths[i], ours[i], err = pipe(id+name, i == 0); err != nil {
			return sh.cases, err
		}
	}
	s.requests = ours[0]
	go s.read("terminal", s.term.out)
	for i, name := range []string{"", "response", "stderr", "watch"} {
		go func() {
			windows.ConnectNamedPipe(windows.Handle(ours[i].Fd()), nil)
			if i > 0 {
				s.read(name, ours[i])
			}
		}()
	}
	os.Setenv("RAGGEDY_REQUESTS", paths[0])
	os.Setenv("RAGGEDY_RESPONSES", paths[1])
	os.Setenv("RAGGEDY_VARS", "")
	self, err := os.Executable()
	if err != nil {
		return sh.cases, err
	}
	stdin := "-"
	if sh.cmd && !sh.typed {
		stdin = paths[0]
	}
	s.process, err = s.term.start(append([]string{self, "inside", paths[2], paths[3], stdin}, sh.args...)...)
	if err != nil {
		return sh.cases, err
	}
	defer func() {
		// ClosePseudoConsole may wait for its output to be read, which it is.
		s.term.close.Call(uintptr(s.term.h))
		windows.TerminateProcess(s.process, 1)
		for _, f := range append(ours[1:], s.term.in) {
			go f.Close()
		}
	}()

	ready := false
	if sh.cmd {
		time.Sleep(time.Second)
		if sh.typed {
			s.ask("prompt $E]6973;prompt;" + nonce + ";$P$E\\")
		}
		s.ask(s.mark("ready", 0))
		ready = s.until(func(e event) bool { return e.stream == "stderr" && strings.Contains(e.data, "ready;"+nonce) })
	} else {
		s.ask(nonce)
		ready = s.until(func(e event) bool { return e.stream == "response" && strings.HasPrefix(e.data, "ready") })
	}
	r.say("-- started in %v", time.Since(s.begun).Round(time.Millisecond))
	s.write(r)
	if !ready {
		return sh.cases, errors.New("it never started")
	}
	for i, c := range sh.cases {
		id := i + 1
		from := time.Now()
		if sh.cmd {
			s.ask(s.mark("start", id))
			if sh.typed {
				s.ask(c.command)
			} else {
				s.ask("(" + c.command + ") <CON")
			}
			s.ask(s.mark("done", id))
		} else {
			s.ask("run", fmt.Sprint(id), c.command)
		}
		if c.typed != "" || c.resize {
			time.Sleep(700 * time.Millisecond)
		}
		if c.resize {
			s.note("resized to 60 columns")
			s.term.setSize(60, 30)
		}
		for _, key := range c.typed {
			s.note(fmt.Sprintf("typed %q", key))
			s.term.in.WriteString(string(key))
			time.Sleep(50 * time.Millisecond)
		}
		done := fmt.Sprintf("done;%s;%d", nonce, id)
		finished := s.until(func(e event) bool { return e.stream == "stderr" && strings.Contains(e.data, done) })
		if !finished {
			s.note("gave up: ^C")
			s.term.in.WriteString("\x03")
			finished = s.until(func(e event) bool { return e.stream == "stderr" && strings.Contains(e.data, done) })
		}
		took := time.Since(from)
		time.Sleep(50 * time.Millisecond) // for what's still on its way
		r.say("\n-- %s\n   %v", c.command, took.Round(time.Millisecond))
		s.write(r)
		if !finished {
			return sh.cases[i+1:], fmt.Errorf("it never ended")
		}
		if c.resize {
			s.term.setSize(100, 30)
			time.Sleep(300 * time.Millisecond)
			r.say("   then, resized back to 100 columns, with nothing running:")
			s.write(r)
		}
	}
	return nil, nil
}

// mark has cmd write one of our markers, on the terminal and stderr, which also
// says how the last command ended, and where. (Not by set /p, which needs no
// newline, but changes the status.)
func (s *session) mark(what string, id int) string {
	text := fmt.Sprintf("6973;%s;%s;%d;%%ERRORLEVEL%%;%%CD%%", what, nonce, id)
	if !s.typed { // where an escape would clear the line
		text = "\x1b]" + text + "\a"
	}
	m := "echo " + text
	return m + "& " + m + ">&2"
}

// ask sends a request: for cmd, a line.
func (s *session) ask(fields ...string) {
	switch {
	case s.typed:
		s.term.in.WriteString(strings.Join(fields, "\r") + "\r")
	case s.cmd:
		s.requests.WriteString(strings.Join(fields, "\r\n") + "\r\n")
	default:
		s.requests.WriteString(strings.Join(fields, "\x00") + "\x00")
	}
}

func (s *session) read(stream string, f *os.File) {
	buf := make([]byte, 64*1024)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			s.add(stream, string(buf[:n]))
			if stream == "terminal" {
				s.answer(string(buf[:n]))
			}
		}
		if err != nil {
			return
		}
	}
}

// answer answers what a terminal is asked: the newer ConPTY does as it starts, and
// waits seconds for it.
func (s *session) answer(data string) {
	for ask, answer := range map[string]string{"\x1b[c": "\x1b[?62;22c", "\x1b[6n": "\x1b[1;1R"} {
		if strings.Contains(data, ask) {
			s.note(fmt.Sprintf("answered %q", ask))
			s.term.in.WriteString(answer)
		}
	}
}

func (s *session) note(text string) { s.add("we", text) }

func (s *session) add(stream, data string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n := len(s.events); n > 0 && s.events[n-1].stream == stream && stream != "we" {
		s.events[n-1].data += data
		return
	}
	s.events = append(s.events, event{time.Since(s.begun), stream, data})
}

// until waits for an event, for so long.
func (s *session) until(match func(event) bool) bool {
	for end := time.Now().Add(patience); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		s.mu.Lock()
		for _, e := range s.events {
			if match(e) {
				s.mu.Unlock()
				return true
			}
		}
		s.mu.Unlock()
	}
	return false
}

// write writes what came since the last time.
func (s *session) write(r *report) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.events {
		text := fmt.Sprintf("%q", e.data)
		if e.stream == "watch" {
			text = strings.ReplaceAll(strings.TrimSpace(e.data), "\n", "\n                   ")
		}
		if len(text) > 3000 {
			text = text[:1500] + fmt.Sprintf(" ... %d more ... ", len(text)-3000) + text[len(text)-1500:]
		}
		r.say("   %6d %-8s %s", e.at.Milliseconds(), e.stream, text)
	}
	s.events = nil
}
