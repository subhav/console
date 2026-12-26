package shell

import (
	"strings"
	"testing"
	"time"
)

func eachOils(t *testing.T, test func(t *testing.T, shell string)) { each(t, test, "osh", "ysh") }

func TestOilsRun(t *testing.T) {
	eachOils(t, func(t *testing.T, shell string) {
		h := startIn(t, shell, newHome(t, files{rcfile[shell]: "echo starting\n"}))
		if e := h.run("sh -c 'exit 3'"); e.Code != 3 {
			t.Errorf("%+v", e)
		}
		h.check(step{cmd: "echo $?", stdout: "3\r\n"})
		// Headless, a syntax error leaves $? as it was.
		if e := h.run("echo $(nope"); e.stderr == "" {
			t.Errorf("malformed: %+v", e)
		}
		h.check(step{cmd: "test -t 0 && test -t 1 && echo tty >/dev/tty", stdout: "tty\r\n"})
		if got := h.stdout(0); got != "starting\r\n" {
			t.Errorf("startup files said %q", got)
		}
	})
}

func TestOilsCarriesOver(t *testing.T) {
	start(t, "osh").check(
		step{"(exit 3)", "", "", 3},
		step{"# nothing to run", "", "", 3},
		step{"echo $?", "3\r\n", "", 0},
		step{"declare foo=1; bar=2; hi() { echo hi; }; cd /", "", "", 0},
		step{"echo $foo $bar $(hi) $PWD", "1 2 hi /\r\n", "", 0},
		step{"echo one\necho two", "one\r\ntwo\r\n", "", 0},
		step{"return 4", "", "", 4},
		step{"echo $?", "4\r\n", "", 0},
		step{"echo " + strings.Repeat("x", 300_000) + " | wc -c", "300001\r\n", "", 0},
	)
}

// ^C as commands end, and many of them, leaves the shell running: osh exits
// if it gets one while it waits for what's next.
func TestOilsInterruptAnytime(t *testing.T) {
	h := start(t, "osh")
	for range 300 {
		id := h.begin("true")
		done := make(chan struct{})
		go func() {
			defer close(done)
			for range 5 {
				h.s.Interrupt(id)
				time.Sleep(time.Duration(id%10) * 20 * time.Microsecond)
			}
		}()
		h.exit(id)
		<-done
	}
	h.alive()
}

// What ignores ^C is killed, as for shells with jobs.
func TestOilsStop(t *testing.T) {
	h := start(t, "osh")
	id := h.begin("(while true; do true; done)")
	time.Sleep(100 * time.Millisecond)
	h.s.Stop(id)
	h.exit(id)
	h.alive()
}

func TestOilsHistory(t *testing.T) {
	eachOils(t, func(t *testing.T, shell string) {
		file := ".local/share/oils/" + shell + "_history"
		h := startIn(t, shell, newHome(t, files{file: "before\n"}))
		h.run("echo one")
		h.run("echo two\necho three")
		h.run(" echo secret")
		h.history("before", "echo one", "echo two\necho three")
		if got := h.read(file); got != "before\necho one\necho two\necho three\n" {
			t.Errorf("saved %q", got)
		}
	})
}

func TestOilsComplete(t *testing.T) {
	eachOils(t, func(t *testing.T, shell string) {
		h := startIn(t, shell, newHome(t, files{"my dir/sub/": "", "my file": ""}))
		h.completes("ls my", "my", Completion{Label: "my dir/", Insert: `my\ dir/`, NoSpace: true})
		h.completes("ls my", "my", Completion{Label: "my file", Insert: `my\ file`})
		h.completes("ls ~/my", "~/my", Completion{Label: "my file", Insert: h.home + `/my\ file`})
		h.completes("echo x; ls my", "my", Completion{Label: "my file", Insert: `my\ file`})
		h.completes("compexpo", "compexpo", Completion{Label: "compexport", Insert: "compexport"})
		if e := h.complete("ls it's"); e.Word != "it's" {
			t.Errorf("after an open quote: %q", e.Word)
		}
		h.alive()
		if got := h.stdout(0); got != "" {
			t.Errorf("completing wrote %q", got)
		}
	})
}
