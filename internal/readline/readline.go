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
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/raggedy/console/internal/vt"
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
	candidates := []string{vars["INPUTRC"], "/etc/inputrc"}
	if home := vars["HOME"]; home != "" {
		candidates = []string{vars["INPUTRC"], filepath.Join(home, ".inputrc"), "/etc/inputrc"}
	}
	for _, f := range candidates {
		if f == "" {
			continue
		}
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

// Completion is one exchange with readline. Write the terminal output to it
// from when Request was sent; Done is closed once the response is complete.
type Completion struct {
	marker string

	mu     sync.Mutex
	out    []byte
	end    int // where the listing ends (the marker), once seen
	closed bool
	done   chan struct{}
}

// NewCompletion starts an exchange. The marker must not appear in output
// otherwise; a random string is best.
func NewCompletion(marker string) *Completion {
	return &Completion{marker: marker, end: -1, done: make(chan struct{})}
}

// Request is what to type into the terminal to complete the end of line.
func (c *Completion) Request(line string) string {
	return keyKillLine + paste(line) + keyComplete + strings.Repeat(" ", 50) + keyKillLine + paste(c.marker) + keyKillLine
}

func paste(s string) string {
	// The paste can't contain its own end; nor can a line, really.
	return pasteStart + strings.ReplaceAll(s, pasteEnd, "") + pasteEnd
}

// Write takes the program's output. It's done after the marker's echo and
// the final kill-whole-line, which ends by clearing to the end of the line;
// or, if that's drawn some other way, shortly after the marker.
func (c *Completion) Write(p []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.out = append(c.out, p...)
	if c.end < 0 {
		c.end = bytes.Index(c.out, []byte(c.marker))
		if c.end < 0 {
			return
		}
		time.AfterFunc(150*time.Millisecond, c.finish)
	}
	if bytes.Contains(c.out[bytes.LastIndex(c.out, []byte(c.marker)):], []byte("\x1b[K")) {
		c.finishLocked()
	}
}

func (c *Completion) Done() <-chan struct{} { return c.done }

func (c *Completion) finish() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.finishLocked()
}

func (c *Completion) finishLocked() {
	if !c.closed {
		c.closed = true
		close(c.done)
	}
}

// Matches returns the listing, or nil if it never completed.
func (c *Completion) Matches() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.end < 0 {
		return nil
	}
	return parseListing(c.out[:c.end])
}

var columns = regexp.MustCompile(`\s{2,}`)

// parseListing reads possible-completions' output: the echo of the pasted
// line, then (if there's more than one match... or one) the matches on lines
// of their own, then the prompt and line redrawn. Programs that draw the
// listing themselves (gdb) may use columns instead.
func parseListing(out []byte) []string {
	lines := strings.Split(strings.ReplaceAll(plain(out), "--More--\r", ""), "\r\n")
	if len(lines) < 3 {
		return nil // no listing: no matches
	}
	var matches []string
	for _, line := range lines[1 : len(lines)-1] {
		for _, m := range columns.Split(strings.TrimSpace(line), -1) {
			if m != "" {
				matches = append(matches, m)
			}
		}
	}
	return matches
}

// plain drops escape sequences and control characters other than \r and \n.
func plain(b []byte) string {
	var sc vt.Scanner
	var out strings.Builder
	for _, c := range b {
		if sc.Step(c) {
			continue
		}
		if _, pending := sc.Pending(); pending || (c < 0x20 && c != '\r' && c != '\n') || c == 0x7f {
			continue
		}
		out.WriteByte(c)
	}
	return out.String()
}

// Word guesses which end of before the matches replace: the longest that
// begins one of them. Readline doesn't say where its word starts, and file
// name matches are listed without their directory. Matches may differ from it
// in case: sqlite3 has SELECT for sel.
func Word(before string, matches []string) string {
	for i := range len(before) + 1 {
		for _, m := range matches {
			if rest := before[i:]; len(rest) <= len(m) && strings.EqualFold(m[:len(rest)], rest) {
				return before[i:]
			}
		}
	}
	return ""
}
