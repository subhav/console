package shell

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// What each shell does alike. Its own tests have it do these.

// testInterrupt interrupts commands, each of which would say "after" at its
// end, and wants the shell to go on.
func testInterrupt(t *testing.T, h *harness, commands ...string) {
	t.Helper()
	for i, cmd := range commands {
		id := 10 * (i + 1)
		h.begin(id, cmd)
		time.Sleep(200 * time.Millisecond)
		h.s.Interrupt(id)
		e := h.exit(id)
		if e.Code != 130 || strings.Contains(h.text(id), "after") {
			t.Errorf("%q: %+v %q", cmd, e, h.out[id])
		}
		if h.run(id+1, "echo $?"); h.text(id+1) != "130\r\n" {
			t.Errorf("after %q: %q", cmd, h.out[id+1])
		}
	}
}

// testExit has the shell exit.
func testExit(t *testing.T, h *harness) {
	t.Helper()
	h.begin(1, "exit 3")
	if e := until(h, func(Closed) bool { return true }); e.Code != 3 {
		t.Errorf("code %d", e.Code)
	}
}

// testEOF ends the shell's input, which ends it, with the last command's status,
// as Ctrl-D does at a prompt.
func testEOF(t *testing.T, h *harness) {
	t.Helper()
	h.run(1, "false")
	if err := h.s.EOF(); err != nil {
		t.Fatal(err)
	}
	if e := until(h, func(Closed) bool { return true }); e.Code != 1 {
		t.Errorf("code %d", e.Code)
	}
}

// repeater says each line it reads, as cat does; but a Mac's cat fails to
// read once it has been suspended, in any terminal.
const repeater = `bash -c 'while read -r x; do echo "$x"; done'`

// testSuspend suspends a command, which leaves the shell a job, and goes on with
// that.
func testSuspend(t *testing.T, h *harness) {
	t.Helper()
	h.begin(1, repeater)
	until(h, func(e Job) bool { return e.Name == "bash" })
	if err := h.s.Suspend(1); err != nil {
		t.Fatal(err)
	}
	e := h.exit(1)
	if e.Code != 128+int(syscall.SIGTSTP) {
		t.Errorf("suspended: code %d", e.Code)
	}
	h.begin(2, "fg")
	until(h, func(e Job) bool { return e.ID == 2 && e.Name == "bash" })
	if err := h.s.Input(2, "hello\n"); err != nil {
		t.Fatal(err)
	}
	until(h, func(e Output) bool { // in one, or in pieces
		return strings.HasSuffix(h.out[2]["stdout"], "hello\r\n")
	})
	if err := h.s.Input(2, "\x04"); err != nil {
		t.Fatal(err)
	}
	e = h.exit(2)
	if out := h.out[2]["stdout"]; e.Code != 0 || !strings.HasSuffix(out, "hello\r\n") {
		t.Errorf("resumed: code %d, stdout %q", e.Code, out)
	}
}

// testUnread types lines to a command that ends without reading them. They come
// back with its Exit, and the next doesn't get them.
func testUnread(t *testing.T, h *harness) {
	t.Helper()
	h.begin(1, "echo up; sleep 0.5")
	until(h, func(e Output) bool { return e.ID == 1 })
	if err := h.s.Input(1, "ls\npwd\n"); err != nil {
		t.Fatal(err)
	}
	e := h.exit(1)
	if e.Unread != "ls\npwd\n" {
		t.Errorf("unread %q", e.Unread)
	}
	h.run(2, "read -t 0.2 x; echo \"[$x]\"")
	if got := h.out[2]["stdout"]; got != "[]\r\n" {
		t.Errorf("the next command read %q", got)
	}
}

// modeFlags lists some of the terminal's modes, as stty names them.
const modeFlags = `stty -a | tr ' ' '\n' | grep -x -E -- '-?(echo|echoctl|icanon|isig|opost|icrnl)' | sort | tr '\n' ' '`

// testModesReset checks that each command starts with the terminal's modes
// as the startup files left them (-echoctl), whatever the last one changed.
func testModesReset(t *testing.T, h *harness) {
	t.Helper()
	const want = "-echoctl echo icanon icrnl isig opost "
	h.run(1, modeFlags)
	if got := h.text(1); got != want {
		t.Fatalf("at first: %q, want %q", got, want)
	}
	for i, cmd := range []string{
		"stty raw -echo -isig echoctl",        // succeeds
		"stty raw -echo -isig echoctl; false", // fails
	} {
		id := 10 * (i + 1)
		h.run(id, cmd)
		h.run(id+1, modeFlags)
		if got := h.text(id + 1); got != want {
			t.Errorf("after %q: %q, want %q", cmd, got, want)
		}
	}
	// ^C works: isig is back on. (By its path, as BusyBox's sh has its own.)
	h.begin(30, "/bin/sleep 5")
	until(h, func(e Job) bool { return e.ID == 30 && e.Name == "sleep" })
	h.s.Interrupt(30)
	if e := h.exit(30); e.Code == 0 {
		t.Errorf("sleep wasn't interrupted: %+v", e)
	}
}

// testMove goes back and forth through the directories commands left.
func testMove(t *testing.T, h *harness, home string) {
	t.Helper()
	os.MkdirAll(home+"/a/b", 0o755)
	h.run(1, "cd a")
	h.run(2, "cd b")
	move := func(back bool, want string) {
		t.Helper()
		if err := h.s.Move(back); err != nil {
			t.Fatal(err)
		}
		if e := until(h, func(Dir) bool { return true }); e.Dir != want {
			t.Errorf("back %v: %q, want %q", back, e.Dir, want)
		}
	}
	move(true, home+"/a")
	move(true, home)
	move(true, home) // no further back
	move(false, home+"/a")
	if e := h.run(3, "pwd"); h.text(3) != home+"/a\r\n" || e.Dir != home+"/a" {
		t.Errorf("ran in %q, %+v", h.text(3), e)
	}
	move(false, home+"/a/b")
	move(false, home+"/a/b")
	// A command that moves clears the way forward.
	move(true, home+"/a")
	h.run(4, "cd /")
	move(false, "/")
	move(true, home+"/a")
}

// testGoTo goes to folders as no command, and back.
func testGoTo(t *testing.T, h *harness, home string) {
	t.Helper()
	os.MkdirAll(home+"/a b/$c", 0o755)
	back, forward := false, false
	go_ := func(ask func() error, want string, wantBack, wantForward bool) {
		t.Helper()
		if err := ask(); err != nil {
			t.Fatal(err)
		}
		if e := until(h, func(Dir) bool { return true }); e.Dir != want {
			t.Errorf("in %q, want %q", e.Dir, want)
		}
		if back != wantBack || forward != wantForward {
			e := until(h, func(Vars) bool { return true })
			back, forward = e.Back, e.Forward
		}
		if back != wantBack || forward != wantForward {
			t.Errorf("%s: back %v, forward %v", want, back, forward)
		}
	}
	to := func(dir string) func() error { return func() error { return h.s.GoTo(dir) } }
	move := func(back bool) func() error { return func() error { return h.s.Move(back) } }
	go_(to(home+"/a b/$c"), home+"/a b/$c", true, false)
	go_(to(home+"/none"), home+"/a b/$c", true, false)
	go_(move(true), home, false, true)
	go_(move(false), home+"/a b/$c", true, false)
	if e := h.run(3, "pwd"); h.text(3) != home+"/a b/$c\r\n" || e.Code != 0 {
		t.Errorf("ran in %q, %+v", h.text(3), e)
	}
	if err := h.s.GoTo("a"); err == nil {
		t.Error("went to a relative path")
	}
}

// testVariables runs commands that set variables, and wants what they list
// as: a value, with an x first if it's exported; "" if not listed.
func testVariables(t *testing.T, h *harness, commands []string, want map[string]string) {
	t.Helper()
	for i, c := range commands {
		h.run(i+1, c)
	}
	if err := h.s.Variables(); err != nil {
		t.Fatal(err)
	}
	e := until(h, func(Variables) bool { return true })
	got := map[string]string{}
	for _, v := range e.Variables {
		x := ""
		if v.Exported {
			x = "x "
		}
		if _, twice := got[v.Name]; twice {
			t.Errorf("%s is listed twice", v.Name)
		}
		got[v.Name] = x + v.Value
		if strings.HasPrefix(v.Name, "__rc") {
			t.Errorf("lists the server's own: %s", v.Name)
		}
		if _, ok := want[v.Name]; !ok && !v.Exported {
			t.Errorf("lists %s=%q", v.Name, v.Value)
		}
	}
	for name, value := range want {
		if got[name] != value {
			t.Errorf("%s: %q, want %q", name, got[name], value)
		}
	}
	// It leaves $? alone.
	h.run(90, "false")
	h.s.Variables()
	until(h, func(Variables) bool { return true })
}
