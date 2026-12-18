package launch

import (
	"log"
	"os"
	"os/exec"
	"runtime"
)

// windowsBrowsers are where Edge and Chrome install on Windows, as WSL
// sees them. Edge first: it's always there, and usually already running.
var windowsBrowsers = []string{
	"/mnt/c/Program Files (x86)/Microsoft/Edge/Application/msedge.exe",
	"/mnt/c/Program Files/Microsoft/Edge/Application/msedge.exe",
	"/mnt/c/Program Files/Google/Chrome/Application/chrome.exe",
	"/mnt/c/Program Files (x86)/Google/Chrome/Application/chrome.exe",
}

var macBrowsers = []string{
	"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
	"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
	"/Applications/Chromium.app/Contents/MacOS/Chromium",
}

var linuxBrowsers = []string{
	"google-chrome", "google-chrome-stable", "chromium", "chromium-browser",
	"microsoft-edge", "microsoft-edge-stable", "brave-browser",
}

// appCommand is the command that opens url as an app: a window of its own,
// with no tabs or address bar, in a Chromium-family browser (--app). Run
// straight from its binary, the browser hands the window to its running
// instance if there is one, so it opens fast and uses the user's profile.
// With none of those browsers, the default browser opens it in a tab.
func appCommand(url, goos string, wsl bool, exists func(string) bool, lookPath func(string) (string, error)) *exec.Cmd {
	var found string
	switch {
	case wsl:
		found = first(windowsBrowsers, exists)
	case goos == "windows":
		found = first(nativeWindowsBrowsers(), exists)
	case goos == "darwin":
		found = first(macBrowsers, exists)
	default:
		for _, name := range linuxBrowsers {
			if path, err := lookPath(name); err == nil {
				found = path
				break
			}
		}
	}
	switch {
	case found != "":
		return exec.Command(found, "--app="+url)
	case wsl:
		return exec.Command("explorer.exe", url)
	case goos == "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case goos == "darwin":
		return exec.Command("open", url)
	}
	return exec.Command("xdg-open", url)
}

// nativeWindowsBrowsers are windowsBrowsers as Windows itself names them.
func nativeWindowsBrowsers() []string {
	var paths []string
	for _, dir := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
		if dir == "" {
			continue
		}
		paths = append(paths, dir+`\Microsoft\Edge\Application\msedge.exe`, dir+`\Google\Chrome\Application\chrome.exe`)
	}
	return paths
}

func first(paths []string, exists func(string) bool) string {
	for _, p := range paths {
		if exists(p) {
			return p
		}
	}
	return ""
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// IsWSL reports whether this is Linux under Windows (WSL), where the
// desktop, its browsers and its default applications are Windows'.
func IsWSL() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	_, err := os.Stat("/proc/sys/fs/binfmt_misc/WSLInterop")
	return err == nil
}

// openWindow opens url as an app: see appCommand.
func openWindow(url string) bool {
	cmd := appCommand(url, runtime.GOOS, IsWSL(), fileExists, exec.LookPath)
	detach(cmd) // so ^C to the launcher doesn't reach the browser
	if err := cmd.Start(); err != nil {
		log.Printf("couldn't open a window (%v); open %s yourself", err, url)
		return false
	}
	go cmd.Wait() // the browser may hand off and exit at once, or not
	return true
}
