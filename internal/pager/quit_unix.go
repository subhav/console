//go:build unix

package pager

import (
	"os"
	"os/signal"
	"syscall"

	"github.com/raggedy/console/internal/termios"
)

// Quit asks the pager that's process pid to quit.
func Quit(pid int) { syscall.Kill(pid, syscall.SIGTERM) }

// asked is sent to when this one is.
func asked() <-chan os.Signal {
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGTERM)
	return quit
}

func terminal(f *os.File) bool {
	_, err := termios.Get(int(f.Fd()))
	return err == nil
}
