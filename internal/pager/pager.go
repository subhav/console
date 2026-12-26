// Package pager stands in for a terminal pager such as less.
//
// Programs like git pipe long output through $PAGER. Here $PAGER runs this
// package's Main, which writes a marker to the terminal saying that paged
// output follows, copies its input to the terminal like cat, and writes
// another marker at the end. The server, reading the terminal, passes what
// comes between the markers to a Stream, which hands it on only as far as the
// client has scrolled. Unread, it fills the Stream's buffer, then the
// terminal's, and the program blocks in its writes until more is wanted, as
// it would with less. Quitting signals Main, which exits, so the program's
// next write fails the way it does when less quits.
package pager

import (
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"

	"github.com/raggedy/console/internal/termios"
)

// Name is the name the pager is run by: that of a link to the program
// that runs Main.
const Name = "console-pager"

// Invoked reports whether this program was run as the pager, by Name.
func Invoked() bool {
	return len(os.Args) > 0 && filepath.Base(os.Args[0]) == Name
}

// Marker is the sequence that starts (kind "page") or ends ("page-end") paged
// output: an OSC, like the markers around commands. Any program can write
// one. pid, if not 0, is the process to send SIGTERM to when the user is done
// reading, as when quitting less; the console only signals it while it's in
// the terminal's foreground process group.
func Marker(kind string, pid int) string {
	return fmt.Sprintf("\x1b]6973;%s;%d\a", kind, pid)
}

// Main is the pager program. Writing to a terminal, it marks its input as
// paged output and copies it until the input ends or SIGTERM asks it to
// quit. (A terminal other than the console ignores the markers.) Into a file,
// it just copies, like cat.
func Main() int {
	if _, err := termios.Get(1); err != nil {
		if _, err := io.Copy(os.Stdout, os.Stdin); err != nil {
			return 1
		}
		return 0
	}
	pid := os.Getpid()
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM)
	os.Stdout.WriteString(Marker("page", pid))

	// Writes are whole: once told to quit, it waits for one under way (the
	// server discards what it no longer wants), and holds back any more.
	var mu sync.Mutex
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		buf := make([]byte, 32<<10)
		for {
			n, err := os.Stdin.Read(buf)
			mu.Lock()
			os.Stdout.Write(buf[:n])
			mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	select {
	case <-ended:
	case <-quit:
		mu.Lock()
	}
	os.Stdout.WriteString(Marker("page-end", pid))
	// Exiting closes the input, so the program's next write fails.
	return 0
}
