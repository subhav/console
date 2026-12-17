package main

import (
	"log"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"
)

// How long app mode waits for its window to connect; after the last window
// closes, for another (a reload) before the server exits; and after it loses
// the last without a goodbye, as the computer sleeps, for it to reconnect.
const (
	appFirstWindow = time.Minute
	appLastWindow  = 3 * time.Second
	appLostWindow  = 12 * time.Hour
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
func appCommand(url string, wsl bool, exists func(string) bool, lookPath func(string) (string, error)) *exec.Cmd {
	var found string
	switch {
	case wsl:
		found = first(windowsBrowsers, exists)
	case runtime.GOOS == "darwin":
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
	case runtime.GOOS == "darwin":
		return exec.Command("open", url)
	}
	return exec.Command("xdg-open", url)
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

// launchApp opens url as an app, and makes the server's life the window's:
// see sessions.whenIdle.
func launchApp(url string) {
	cmd := appCommand(url, isWSL(), fileExists, exec.LookPath)
	// Its own session, so ^C to the server doesn't reach the browser.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		log.Printf("couldn't open a window (%v); open %s yourself", err, url)
		return
	}
	go cmd.Wait() // the browser may hand off and exit at once, or not
	sessions.whenIdle(appFirstWindow, appLastWindow, appLostWindow, func() {
		log.Print("no window open: exiting")
		os.Exit(0)
	})
}
