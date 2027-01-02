// Package browse stands in for a web browser, on the host the shell runs on.
//
// Programs that open a web page run $BROWSER with its URL: Python's
// webbrowser (az, Jupyter), gh, and others. Here $BROWSER runs this
// package's Main, which asks the console to open the page in the user's
// browser, on their own machine, wherever the shell runs: by a marker it
// writes to the terminal. The marker carries a key the session gives its
// commands (KeyVar), so output that merely contains one, from a file
// shown with cat, say, opens nothing.
package browse

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Name is the name it's run by: that of a link to the program that runs
// Main.
const Name = "console-browser"

// KeyVar is the environment variable with the session's key for markers.
const KeyVar = "RAGGEDY_OPEN_KEY"

// Invoked reports whether this program was run as the browser, by Name.
func Invoked() bool {
	return len(os.Args) > 0 && strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") == Name
}

// Marker is the sequence that asks the console to open url: an OSC, like
// the markers around commands, with the session's key.
func Marker(key, url string) string {
	return fmt.Sprintf("\x1b]6973;open;%s;%s\a", key, url)
}

// Main is the browser program: console-browser URL. It returns as soon as
// it has asked, as a browser does once it has the page.
func Main(args []string) int {
	if len(args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: console-browser URL")
		return 2
	}
	// Parsing refuses control characters, which would end the marker.
	u, err := url.Parse(args[1])
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		fmt.Fprintf(os.Stderr, "console-browser: only web pages (http and https) open in your browser: %s\n", args[1])
		return 1
	}
	if len(u.String()) > 8000 { // the console reads at most 8 KB of a marker (package vt)
		fmt.Fprintln(os.Stderr, "console-browser: the URL is too long to pass on")
		return 1
	}
	key := os.Getenv(KeyVar)
	// The terminal, not stdout, which the program may be reading.
	tty, err := openTerminal()
	if key == "" || err != nil {
		fmt.Fprintln(os.Stderr, "console-browser: not in the console, so there's no browser to ask")
		return 1
	}
	defer tty.Close()
	if _, err := tty.WriteString(Marker(key, u.String())); err != nil {
		return 1
	}
	return 0
}
