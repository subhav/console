package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"

	"github.com/raggedy/console/internal/conpty"
)

// speed times programs that write a lot, in our console and in ConPTY's.
func speed(dir string) {
	line := strings.Repeat("0123456789", 7) + "\r\n"
	big := filepath.Join(dir, "big.tmp")
	os.WriteFile(big, bytes.Repeat([]byte(line), 200_000), 0o600)
	defer os.Remove(big)
	self, _ := os.Executable()
	for _, t := range []struct {
		name string
		args []string
	}{
		{"cmd type, 14 MB", []string{"cmd", "/c", "type", big}},
		{"200,000 writes of a line", []string{self, "-write", "200000", "1"}},
		{"2,000 writes of 100 lines", []string{self, "-write", "2000", "100"}},
		{"cmd, 5,000 echoes", []string{"cmd", "/c", "for /l %i in (1,1,5000) do @echo a line %i"}},
		{"powershell, 20,000 lines", []string{powershell, "-NoProfile", "-Command", "1..20000 | % { \"a line $_\" }"}},
		{"bash's cat, 14 MB", []string{`C:\Program Files\Git\usr\bin\cat.exe`, big}},
		{"bash's seq, 200,000", []string{`C:\Program Files\Git\usr\bin\seq.exe`, "200000"}},
	} {
		args := append([]string{self, "-in"}, t.args...)
		ours, n1 := timeOurs(args)
		theirs, n2 := timeConPTY(self, args)
		fmt.Printf("speed: %-28s ours %6.2fs, %9d bytes; conpty %6.2fs, %9d bytes\n", t.name, ours.Seconds(), n1, theirs.Seconds(), n2)
	}
}

func timeOurs(args []string) (time.Duration, int) {
	h, err := newHost(nil)
	if err != nil {
		fmt.Println(err)
		return 0, 0
	}
	began := time.Now()
	p, err := h.run(args)
	if err != nil {
		fmt.Println(err)
		return 0, 0
	}
	windows.CloseHandle(h.reference)
	stop := time.AfterFunc(60*time.Second, func() { p.Kill() })
	p.Wait()
	stop.Stop()
	for range h.waiting {
	}
	return time.Since(began), h.wrote
}

func timeConPTY(self string, args []string) (time.Duration, int) {
	c, err := conpty.OpenConsole(cols, rows)
	if err != nil {
		fmt.Println(err)
		return 0, 0
	}
	defer c.Close()
	began := time.Now()
	p, err := c.Start(self, args, os.Environ(), "")
	if err != nil {
		fmt.Println(err)
		return 0, 0
	}
	stop := time.AfterFunc(60*time.Second, func() { p.Kill() })
	go func() { p.Wait(); stop.Stop(); c.End() }()
	n, buf := 0, make([]byte, 32*1024)
	for {
		m, err := c.Read(buf)
		n += m
		if err != nil {
			return time.Since(began), n
		}
	}
}

// inside runs a program with the console it's in, as the keeper does a shell.
func inside(args []string) {
	out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		os.Exit(3)
	}
	in, _ := os.OpenFile("CONIN$", os.O_RDWR, 0)
	windows.SetConsoleOutputCP(65001)
	windows.SetConsoleMode(windows.Handle(out.Fd()), windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, out
	cmd.Run()
}

// write writes lines, some at once.
func write(times, lines int) {
	text := []byte(strings.Repeat(strings.Repeat("0123456789", 7)+"\r\n", lines))
	for range times {
		var n uint32
		windows.WriteFile(windows.Stdout, text, &n, nil)
	}
}
