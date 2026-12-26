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
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// Private keys: sequences no terminal sends.
const (
	keyComplete = "\x1b[57400~"
	keyKillLine = "\x1b[57401~"
	pasteStart  = "\x1b[200~"
	pasteEnd    = "\x1b[201~"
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

// InUse reports whether process pid reads lines with GNU readline.
// Combined with the terminal in raw mode, it means the program is waiting
// in readline(). It needs /proc (Linux), and misses programs that link
// readline statically: bash does, but draws on stderr, so what it answers
// couldn't be told from errors anyway.
//
// Python 3.13's REPL loads readline but edits lines itself (pyrepl), with
// the help of its curses module: a program with that loaded isn't taken
// for one that reads lines with readline.
func InUse(pid int) bool {
	maps, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/maps")
	return err == nil && bytes.Contains(maps, []byte("/libreadline.so")) && !bytes.Contains(maps, []byte("/_curses."))
}

// Modes reports whether a terminal's modes are those readline sets while it
// reads a line: no line editing or echo, signals on (^C is still SIGINT),
// output processed, and carriage returns not turned into newlines (it binds
// both to accept-line). Programs that read keys themselves turn off signals
// or output processing (raw mode, pyrepl, Node), or leave carriage returns
// to the terminal (cbreak mode, bash's read -n).
func Modes(tio *unix.Termios) bool {
	return tio.Lflag&(unix.ICANON|unix.ECHO) == 0 && tio.Lflag&unix.ISIG != 0 &&
		tio.Oflag&unix.OPOST != 0 && tio.Iflag&unix.ICRNL == 0
}

// Line is what to type into the terminal to give readline a line, as typed
// text, whatever keys are bound to its characters: it empties readline's
// line, pastes the line in, and accepts it.
func Line(line string) string {
	return keyKillLine + paste(line) + "\n"
}

func paste(s string) string {
	// The paste can't contain its own end; nor can a line, really.
	return pasteStart + strings.ReplaceAll(s, pasteEnd, "") + pasteEnd
}
