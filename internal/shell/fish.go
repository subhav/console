package shell

import (
	"context"
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

// Fish reads keys from the terminal in its own line editor. A request goes
// on fd 4, and requestKey, typed after it, has fish read and run it: see
// server.fish.

// Fish 4 serves requests in a loop, in place of its line editor: see
// server4.fish. Fish 3 hasn't what that needs, so its line editor reads a
// request, after requestKey is typed: see server.fish.

//go:embed server.fish
var fishScript string

//go:embed server4.fish
var fishLoopScript string

// fishMajor is the major version of fish at path, or 0 if it can't say.
func fishMajor(path string) int {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return 0
	}
	m := fishVersion.FindSubmatch(out)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(string(m[1]))
	return n
}

var fishVersion = regexp.MustCompile(`version (\d+)\.`)

// A config that runs fish again, as one that has bash load ~/.profile and
// then execs fish does, leaves server.fish behind: the new fish has none of
// the first one's arguments. It keeps the environment, though, and so the
// hook below, a vendor_conf.d file found through XDG_DATA_DIRS: at the
// first prompt, if server.fish hasn't loaded, it loads it.

// fishHook is the hook's file; %s is server.fish's path, quoted.
const fishHook = `# Raggedy Console: loads its command server in a fish started again without
# it, as by a config that has bash load ~/.profile and execs fish.
if set -q RAGGEDY_NONCE; and status is-interactive
    function __rc_late -S --on-event fish_prompt
        functions -e __rc_late
        functions -q __rc_send; and return
        set -g __rc_late
        source %s
    end
end
`

// fishFiles writes script, the server, and the hook for it into dir, for
// fishEnv.
func fishFiles(dir, script string) error {
	confd := filepath.Join(dir, "fish", "vendor_conf.d")
	if err := os.MkdirAll(confd, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, "server.fish")
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		return err
	}
	hook := strings.Replace(fishHook, "%s", fishQuote(path), 1)
	return os.WriteFile(filepath.Join(confd, "raggedy-console.fish"), []byte(hook), 0o600)
}

// fishEnv has fish find the hook in dir: dir comes first in XDG_DATA_DIRS,
// which server.fish puts back as it was, in RAGGEDY_XDG_DATA_DIRS if it
// was set.
func fishEnv(env []string, dir string) []string {
	dirs, set := "", false
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "XDG_DATA_DIRS="); ok {
			dirs, set = v, true
		}
	}
	env = withoutVars(env, "XDG_DATA_DIRS", "RAGGEDY_XDG_DATA_DIRS")
	if set {
		env = append(env, "RAGGEDY_XDG_DATA_DIRS="+dirs)
	}
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share" // the XDG default
	}
	return append(env, "XDG_DATA_DIRS="+dir+":"+dirs)
}

// fishQuote quotes s for fish.
func fishQuote(s string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, "'", `\'`).Replace(s) + "'"
}

// externalModes undoes what fish 4's line editor does to the terminal's
// modes, as fish does for the commands it runs (term_fix_shell_modes and
// term_fix_external_modes): for those commands start with when server4.fish
// loads late, with the line editor's modes in place.
func externalModes(tio *unix.Termios) *unix.Termios {
	if tio == nil {
		return nil
	}
	t := *tio
	t.Lflag = (t.Lflag | unix.ECHO | unix.ICANON | unix.IEXTEN) &^ unix.FLUSHO
	t.Iflag = (t.Iflag | unix.ICRNL) &^ unix.INLCR
	t.Cc[unix.VSUSP] = 'Z' & 0x1f
	t.Cc[unix.VQUIT] = '\\' & 0x1f
	return &t
}

// requestKey is bound to the function that reads requests. It's one of
// Unicode's private use characters, which fish reads as a key, as typed,
// without any escape sequence of a terminal.
const requestKey = "\U000F6973"

// fishRequest sends fish a request. s.mu is held.
func (s *Session) fishRequest(fields ...string) error {
	var b strings.Builder
	for _, f := range fields {
		b.WriteString(f)
		b.WriteByte(0)
	}
	if _, err := s.req.WriteString(b.String()); err != nil {
		return err
	}
	if s.fishLoop {
		return nil
	}
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	_, err := s.ptmx.WriteString(requestKey)
	return err
}

// fishCompletions makes Completions of fish's candidates: the candidates,
// then each quoted to insert, then their descriptions.
func fishCompletions(fields []string) []Completion {
	n := len(fields) / 3
	items := make([]Completion, 0, n)
	for i := range n {
		label := fields[i]
		items = append(items, Completion{
			Label:  label,
			Insert: fields[n+i],
			Detail: fields[2*n+i],
			// Fish doesn't say, but these are words with more to come: a
			// directory, an option's "=", a "user@".
			NoSpace: strings.HasSuffix(label, "/") || strings.HasSuffix(label, "=") ||
				strings.HasSuffix(label, "@") || strings.HasSuffix(label, ":"),
		})
	}
	return items
}
