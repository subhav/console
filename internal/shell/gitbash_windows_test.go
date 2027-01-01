package shell

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// What bash does elsewhere, Git's does too.
func TestGitBash(t *testing.T) {
	differ := []string{ // see testdata/windows/gitbash.txt
		"The terminal is a command's stdin and stdout, not its stderr",        // by another name
		"Asking for history or completions neither changes $? nor runs hooks", // echo.exe too
		"Completion",                                    // $HOMEPATH too
		"Back and forward through folders",              // / is C:/Program Files/Git
		"Each command starts with the terminal's modes", // sorted another way
		"Lines typed but not read come back, and the next command doesn't get them", // and are lost
		"A key", // is shown by bash
		"The next command has the terminal as it was", // and a line typed early, by the terminal
	}
	each(t, func(t *testing.T, shell string) {
		for _, name := range []string{"bash", "shells", "input"} {
			for _, c := range readTranscripts(t, filepath.Join("testdata", name+".txt")) {
				if slices.Contains(differ, c.name) {
					continue
				}
				t.Run(name+"/"+c.name, func(t *testing.T) {
					t.Parallel()
					c.play(t, shell)
				})
			}
		}
	}, "bash")
}

func TestGitBashInterrupt(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		h := start(t, shell)
		for _, cmd := range []string{
			"while :; do :; done; echo after",
			"sleep 5; echo after",
			"sleep 5 | cat; echo after",
			"read x; echo after",
			"ping -n 9 127.0.0.1; echo after",
			"powershell -NoProfile -Command 'Start-Sleep 9'; echo after",
		} {
			id := h.begin(cmd)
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
	}, "bash")
}

func TestGitBashPager(t *testing.T) {
	each(t, func(t *testing.T, shell string) {
		exe, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		h := startWith(t, Options{Shell: shell, Rows: 10, Pager: exe, Browser: exe})
		for _, cmd := range []string{"seq 100000 | $PAGER; echo after", "git -p help -a; echo after"} {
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
	}, "bash")
}
