package app

import (
	"fmt"
	"log"
	"os/exec"
	"runtime"
	"slices"
)

// inWSL is whether sessions on this machine run in WSL: Windows has no terminals
// for them.
func (c Config) inWSL() bool { return c.WSL || runtime.GOOS == "windows" }

// wslCommand runs sessions in WSL, from Windows: the Linux build beside
// this one (console-linux-amd64 beside console.exe), where it is, so the two
// are the same version; or else the console on the PATH of a login shell,
// for which it returns what to do if that's too old. Run with -e, its
// arguments reach Linux as they are, with no shell between to read them
// again. They start in the home folder; by cd, as an older wsl.exe has no
// --cd.
func wslCommand(distro, exe string) (command Command, advice string) {
	wsl := []string{"-e", "sh"}
	if distro != "" {
		wsl = append([]string{"-d", distro}, wsl...)
	}
	if bin, ok := binaryFor(exe, "linux", runtime.GOARCH, fileExists); ok {
		wsl = append(wsl, "-c", `cd; c=$(wslpath -u "$1") && shift && exec "$c" "$@"`, "sh", bin)
	} else {
		log.Printf("no console-linux-%s beside this console: running the console installed in WSL", runtime.GOARCH)
		advice = fmt.Sprintf("Update the console in WSL, or build one (CGO_ENABLED=0 GOOS=linux GOARCH=%s go build -o console-linux-%[1]s ./cmd/console) and put it beside this console.", runtime.GOARCH)
		wsl = append(wsl, "-lc", `cd; exec console "$@"`, "sh")
	}
	return func(args ...string) *exec.Cmd {
		return exec.Command("wsl.exe", append(slices.Clip(wsl), args...)...)
	}, advice
}
