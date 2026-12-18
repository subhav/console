package launch

import (
	"fmt"
	"log"
	"os/exec"
	"runtime"
)

// wslCommand runs sessions in WSL, from Windows: the Linux build beside
// this one (console-linux-amd64 beside console.exe), where it is, so the two
// are the same version; or else the console on the PATH of a login shell,
// for which it returns what to do if that's too old. Run with -e, its
// arguments reach Linux as they are, with no shell between to read them
// again.
func wslCommand(distro, exe string, args []string) (command func() *exec.Cmd, advice string) {
	wsl := []string{"--cd", "~", "-e", "sh"}
	if distro != "" {
		wsl = append([]string{"-d", distro}, wsl...)
	}
	if bin, ok := binaryFor(exe, "linux", runtime.GOARCH, fileExists); ok {
		wsl = append(wsl, "-c", `c=$(wslpath -u "$1") && shift && exec "$c" "$@"`, "sh", bin)
	} else {
		log.Printf("no console-linux-%s beside this launcher: running the console installed in WSL", runtime.GOARCH)
		advice = fmt.Sprintf("Update the console in WSL, or build one (GOOS=linux GOARCH=%s go build -o console-linux-%[1]s ./cmd/console) and put it beside this launcher.", runtime.GOARCH)
		wsl = append(wsl, "-lc", `exec console "$@"`, "sh")
	}
	wsl = append(wsl, args...)
	return func() *exec.Cmd { return exec.Command("wsl.exe", wsl...) }, advice
}
