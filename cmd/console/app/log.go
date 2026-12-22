package app

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
)

// logTo sets where the app's log, and its sessions', go: stderr, or
// for console.exe with no terminal, which has no stderr, a file in its cache
// directory, app.log, with the time of each line. Begun anew once big.
func logTo() {
	if runtime.GOOS != "windows" || terminal(os.Stderr) {
		return
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		log.SetOutput(io.Discard)
		return
	}
	path := filepath.Join(dir, "raggedy-console", "app.log")
	os.MkdirAll(filepath.Dir(path), 0o755)
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if info, err := os.Stat(path); err == nil && info.Size() > 1<<20 {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(path, flags, 0o644)
	if err != nil {
		log.SetOutput(io.Discard)
		return
	}
	log.SetOutput(f)
	log.SetFlags(log.Ltime | log.Lmicroseconds)
}

func terminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
