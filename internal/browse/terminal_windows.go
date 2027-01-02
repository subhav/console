package browse

import (
	"os"

	"golang.org/x/sys/windows"
)

// openTerminal is the console, to take escape sequences.
func openTerminal() (*os.File, error) {
	f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	var mode uint32
	h := windows.Handle(f.Fd())
	windows.GetConsoleMode(h, &mode)
	windows.SetConsoleMode(h, mode|windows.ENABLE_PROCESSED_OUTPUT|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING)
	return f, nil
}
