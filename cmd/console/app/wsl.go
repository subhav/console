package app

import (
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"slices"
)

// onWindows is whether this machine is Windows, or said to be, by a test.
func (c Config) onWindows() bool { return c.WSL || c.Windows || runtime.GOOS == "windows" }

// inWSL is whether sessions on this machine run in WSL.
func (c Config) inWSL() bool { return c.onWindows() && !c.Windows }

// wslCommand runs sessions in WSL, from Windows: the Linux build beside
// this one (console-linux-amd64 beside console.exe), so the two are the same
// version, from a copy in WSL (see runInWSL); or else the console on the PATH of a login shell,
// for which it returns what to do if that's too old. Run with -e, its
// arguments reach Linux as they are, with no shell between to read them
// again. They start in the home folder; by cd, as an older wsl.exe has no
// --cd.
func wslCommand(distro, exe string) (run Runner, advice string) {
	wsl := []string{"-e", "sh"}
	if distro != "" {
		wsl = append([]string{"-d", distro}, wsl...)
	}
	if bin, ok := binaryFor(exe, "linux", runtime.GOARCH, fileExists); ok {
		wsl = append(wsl, "-c", runInWSL, "sh", bin)
	} else {
		log.Printf("no console-linux-%s beside this console: running the console installed in WSL", runtime.GOARCH)
		advice = fmt.Sprintf("Update the console in WSL, or build one (CGO_ENABLED=0 GOOS=linux GOARCH=%s go build -o console-linux-%[1]s ./cmd/console) and put it beside this console.", runtime.GOARCH)
		wsl = append(wsl, "-lc", `cd; exec console "$@"`, "sh")
	}
	return func(args ...string) *exec.Cmd {
		return exec.Command("wsl.exe", append(slices.Clip(wsl), args...)...)
	}, advice
}

// runInWSL is sh's command to run a program of Windows', its first argument,
// with the rest. It runs a copy in the user's cache folder, or if it can't be
// copied, the program itself: Windows' disk is slow to read from WSL, and a
// session has a link to the console in a folder of its own, or on another disk,
// a copy (linkOrCopy, in internal/shell/start.go). There's one copy, with the time
// of what it's of, and made again when that has another.
const runInWSL = `cd; bin=$(wslpath -u "$1") && shift || exit; ` +
	`dir=${XDG_CACHE_HOME:-$HOME/.cache}/raggedy-console; copy=$dir/console-wsl; ` +
	`if ! test -x "$copy" || test "$bin" -nt "$copy" || test "$bin" -ot "$copy"; then ` +
	`mkdir -p "$dir" && cp -p "$bin" "$copy.$$" && chmod 755 "$copy.$$" && mv -f "$copy.$$" "$copy" || { rm -f "$copy.$$"; copy=$bin; }; fi 2>/dev/null; ` +
	`exec "$copy" "$@"`
