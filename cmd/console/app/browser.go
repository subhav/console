package app

import (
	"html"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"time"
)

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
func appCommand(url, goos string, exists func(string) bool, lookPath func(string) (string, error)) *exec.Cmd {
	var found string
	switch {
	case goos == "windows":
		found = first(windowsBrowsers(), exists)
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
	if found != "" {
		return exec.Command(found, "--app="+url)
	}
	return browserCommand(url, goos)
}

// browserCommand is the command that opens url in the default browser.
func browserCommand(url, goos string) *exec.Cmd {
	switch goos {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		return exec.Command("open", url)
	}
	return exec.Command("xdg-open", url)
}

// windowsBrowsers are where Edge and Chrome install on Windows. Edge first:
// it's always there, and usually already running.
func windowsBrowsers() []string {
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

// openWindow opens url as an app: see appCommand.
func openWindow(url string) bool {
	if err := start(appCommand(url, runtime.GOOS, fileExists, exec.LookPath)); err != nil {
		log.Printf("couldn't open a window (%v); open %s yourself", err, url)
		return false
	}
	return true
}

// openAddress opens a web page in the default browser, or an email address in
// the default mail app, and only those: not ok if link is anything else.
func openAddress(link string) (ok bool) {
	u, err := url.Parse(link)
	if err != nil || !slices.Contains([]string{"http", "https", "mailto"}, u.Scheme) {
		return false
	}
	if err := start(browserCommand(u.String(), runtime.GOOS)); err != nil {
		log.Printf("couldn't open %s: %v", u, err)
	}
	return true
}

// start starts cmd, away from the app: so ^C to the app doesn't reach it. A
// browser may hand off to one running and exit at once, or not.
func start(cmd *exec.Cmd) error {
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

// showError opens a window that says what went wrong, and waits for it to
// load, for up to a minute.
func showError(msg string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return
	}
	defer ln.Close()
	served := make(chan struct{}, 1)
	page := []byte(`<!DOCTYPE html><meta charset="utf-8"><title>Console</title>` +
		`<style>body{font:14px/1.5 system-ui,sans-serif;margin:2em;color:#ddd;background:#1e1e1e}pre{white-space:pre-wrap}</style>` +
		`<h3>The console couldn't open</h3><pre>` + html.EscapeString(msg) + `</pre>`)
	go http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(page)
		select {
		case served <- struct{}{}:
		default:
		}
	}))
	if !openWindow("http://" + ln.Addr().String() + "/") {
		return
	}
	select {
	case <-served:
		time.Sleep(time.Second) // for the rest of the page
	case <-time.After(time.Minute):
	}
}
