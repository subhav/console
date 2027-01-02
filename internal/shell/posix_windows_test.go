package shell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// posixShells are Git's bash, and those whose paths are in $POSIX_SHELLS, a line each.
func posixShells() []string {
	return append([]string{"bash"}, strings.Fields(os.Getenv("POSIX_SHELLS"))...)
}

// What shells do elsewhere, they do on a posix too.
func TestPosix(t *testing.T) {
	differ := []string{ // see testdata/windows/posix.txt
		"The terminal is a command's stdin and stdout, not its stderr",        // by another name
		"Asking for history or completions neither changes $? nor runs hooks", // echo.exe too
		"Completion",                                    // $HOMEPATH too
		"Back and forward through folders",              // / is C:/Program Files/Git
		"Each command starts with the terminal's modes", // sorted another way
		"Lines typed but not read come back, and the next command doesn't get them", // and are lost
		"A key", // is shown by bash
		"The next command has the terminal as it was",       // and a line typed early, by the terminal
		"Commands get the terminal, after an interrupt too", // its ps has no -o
	}
	others := []string{ // but with Git's: see notes/windows-shells.md
		"A password", // zsh's read -s leaves the terminal echoing there
		"The startup files run, and the user's hooks, as at a prompt", // completion may not come, in zsh
		"With no startup files, it completes all the same",
		"A config that has bash load ~/.profile and exec fish again", // doesn't start
		"The user's prompt hooks run after a move",                   // the home folder goes by two names
		"^C to a program reading keys, with signals off, is the key",
		"^C to a program reading keys that leaves signals on is SIGINT",
	}
	each(t, func(t *testing.T, shell string) {
		kind := strings.TrimSuffix(filepath.Base(shell), ".exe")
		for _, name := range []string{kind, "shells", "input"} {
			for _, c := range readTranscripts(t, filepath.Join("testdata", name+".txt")) {
				if slices.Contains(differ, c.name) || shell != "bash" && slices.Contains(others, c.name) || len(c.shells) > 0 && !slices.Contains(c.shells, kind) {
					continue
				}
				t.Run(name+"/"+c.name, func(t *testing.T) {
					t.Parallel()
					c.play(t, shell)
				})
			}
		}
	}, posixShells()...)
}

func TestPosixInterrupt(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		for _, cmd := range []string{
			"sleep 5; echo after",
			"sleep 5 | cat; echo after",
			"read x; echo after",
			"ping -n 9 127.0.0.1; echo after",
			"powershell -NoProfile -Command '\"up\"; Start-Sleep 9'; echo after",
			map[bool]string{false: "while :; do :; done; echo after", true: "while true; end; echo after"}[strings.Contains(shell, "fish")],
		} {
			if strings.HasPrefix(cmd, "read") && strings.Contains(shell, "fish") {
				continue // which goes on
			}
			if (strings.HasPrefix(cmd, "read") || strings.HasPrefix(cmd, "while")) && strings.Contains(shell, `cygwin64\bin\zsh`) {
				continue // ^C ends this shell, when it has no program running
			}
			id := h.begin(cmd)
			if strings.HasPrefix(cmd, "powershell") { // it loses one that comes as it starts
				until(h, func(Output) bool { return strings.Contains(h.stdout(id), "up") })
			}
			time.Sleep(700 * time.Millisecond)
			began := time.Now()
			h.s.Interrupt(id)
			e := h.exit(id)
			t.Logf("%q: %v, %d %q", cmd, time.Since(began), e.Code, e.stdout)
			if e.Code == 0 || strings.Contains(e.stdout, "after") || time.Since(began) > 2*time.Second {
				t.Errorf("%q: %+v", cmd, e)
			}
		}
		id := h.begin("trap '' INT TERM; sleep 60")
		time.Sleep(700 * time.Millisecond)
		h.s.Stop(id)
		t.Logf("stopped: %+v", h.exit(id))
		h.check(step{cmd: "echo alive", stdout: "alive\r\n"})
		id = h.begin("sleep 60")
		h.job(id, "sleep")
		began := time.Now()
		go func() {
			for range h.s.Events() {
			}
		}()
		h.s.Close()
		if d := time.Since(began); d > 1500*time.Millisecond {
			t.Errorf("closing took %v", d)
		}
	}, posixShells()...)
}

func TestPosixPager(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		h := startWith(t, Options{Shell: shell, Rows: 10, Pager: exe, Browser: exe})
		for _, cmd := range []string{"seq 100000 | $PAGER; echo after", "git -p help -a; echo after"} {
			if strings.HasPrefix(cmd, "git") && shell != "bash" {
				continue // only Git's has it
			}
			id := h.begin(cmd)
			until(h, func(e Pager) bool { return e.ID == id && e.State == "open" })
			h.s.PagerClose(id)
			if e := h.exit(id); !strings.Contains(e.stdout, "after") {
				t.Errorf("%q: %+v", cmd, e.Exit)
			}
		}
		h.run("$BROWSER 'https://example.com/a?b=c'")
		if !seen(h, func(e Browse) bool { return e.ID == h.last && e.URL == "https://example.com/a?b=c" }) {
			t.Errorf("no Browse event: %+v", h.out[h.last])
		}
	}, posixShells()...)
}
