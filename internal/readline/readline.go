// Package readline asks programs that read lines with GNU readline (python,
// gdb, sqlite3, bc, ...) for completions, through their terminal.
//
// No code runs in the program. An inputrc that the program loads through
// $INPUTRC (after the user's own) binds private keys to readline's built-in
// commands and makes its completion listing easy to parse. To complete a
// line, the server types those keys into the terminal and reads the listing
// back, without showing either to the user:
//
//	kill-whole-line, paste <line>, possible-completions, spaces,
//	kill-whole-line, paste <marker>, kill-whole-line
//
// The spaces are for gdb, which lists a screen at a time whatever inputrc
// says, and goes on at a space. Those it doesn't take go in the line, which
// is emptied so that the marker isn't wrapped after a long one.
//
// Readline handles keys in order, so the echo of the marker ends the
// listing, and the final kill-whole-line leaves its line empty again.
// Pasting (bracketed paste) inserts text as is, without key bindings.
package readline

import (
	"os"
	"path/filepath"
	"strings"
)

// Private keys: sequences no terminal sends.
const (
	keyComplete = "\x1b[57400~"
	keyKillLine = "\x1b[57401~"
)

// Inputrc returns an inputrc for programs in a session with environment env:
// it includes the one readline would otherwise read, then binds our keys.
func Inputrc(env []string) string {
	var b strings.Builder
	if base := userInputrc(env); base != "" {
		b.WriteString("$include " + base + "\n")
	}
	b.WriteString(`# Added by the console, which completes through these keys.
# One match per line, never paged or asked about, without colors.
set completion-display-width 0
set completion-query-items -1
set page-completions off
set colored-stats off
set colored-completion-prefix off
# Only from 8.2, as others say they don't know it. (8.0 and 8.1 answer a
# version test with its opposite, unless patched, as Ubuntu's 8.1 is: the first
# test is for those that do. Those before have none.)
$if version >= 8.0
$if version >= 8.2
set enable-active-region off
$endif
$endif
# Nor a bell, which is written to stderr.
set bell-style none
`)
	// Bind in every keymap. Readline keeps using the keymap set last
	// (python doesn't reset it from editing-mode), so end with the one the
	// editing mode starts in: vi-insert, or emacs.
	//
	// Before 7.0, a paste's keys aren't bound, and what readline didn't match of
	// them would be typed: sequences like that are skipped. Not in 7.0, which
	// would then skip what comes after a paste.
	skipUnbound := installed("6") && !installed("7")
	for _, keymap := range []string{"vi-command", "emacs", "vi-insert"} {
		b.WriteString("set keymap " + keymap + "\n")
		if skipUnbound {
			b.WriteString(`"\e[": skip-csi-sequence` + "\n")
		}
		b.WriteString(`"` + escape(keyComplete) + `": possible-completions` + "\n")
		b.WriteString(`"` + escape(keyKillLine) + `": kill-whole-line` + "\n")
	}
	b.WriteString("$if mode=emacs\nset keymap emacs\n$endif\n")
	return b.String()
}

// installed reports whether the system has a major version of readline.
func installed(version string) bool {
	for _, dir := range []string{"/lib*", "/lib/*"} { // by architecture, on Debian
		if found, _ := filepath.Glob(dir + "/libreadline.so." + version); len(found) > 0 {
			return true
		}
	}
	return false
}

// userInputrc is the file readline reads without our $INPUTRC.
func userInputrc(env []string) string {
	vars := map[string]string{}
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok {
			vars[k] = v
		}
	}
	candidates := []string{vars["INPUTRC"]}
	if home := vars["HOME"]; home != "" {
		candidates = append(candidates, filepath.Join(home, ".inputrc"))
	}
	for _, f := range append(candidates, "/etc/inputrc") {
		if _, err := os.Stat(f); err == nil {
			return f
		}
	}
	return ""
}

func escape(key string) string { return strings.ReplaceAll(key, "\x1b", `\e`) }
