package shell

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
)

// Fish reads keys from the terminal in its own line editor. A request goes
// on fd 4, and requestKey, typed after it, has fish read and run it: see
// server.fish.

//go:embed server.fish
var fishScript string

// A config that runs fish again, as one that has bash load ~/.profile and
// then execs fish does, leaves server.fish behind: the new fish has none of
// the first one's arguments. It keeps the environment, though, and so the
// hook below, a vendor_conf.d file found through XDG_DATA_DIRS: at the
// first prompt, if server.fish hasn't loaded, it loads it.

// fishHook is the hook's file; %s is server.fish's path, quoted.
const fishHook = `# Raggedy Console: loads its command server in a fish started again without
# it, as by a config that has bash load ~/.profile and execs fish.
if set -q RAGGEDY_NONCE; and status is-interactive
    function __rc_late --on-event fish_prompt
        functions -e __rc_late
        functions -q __rc_request; and return
        set -g __rc_late
        source %s
    end
end
`

// fishFiles writes server.fish and the hook for it into dir, for fishEnv.
func fishFiles(dir string) error {
	confd := filepath.Join(dir, "fish", "vendor_conf.d")
	if err := os.MkdirAll(confd, 0o700); err != nil {
		return err
	}
	script := filepath.Join(dir, "server.fish")
	if err := os.WriteFile(script, []byte(fishScript), 0o600); err != nil {
		return err
	}
	hook := strings.Replace(fishHook, "%s", fishQuote(script), 1)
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
	s.ptyMu.Lock()
	defer s.ptyMu.Unlock()
	_, err := s.ptmx.WriteString(requestKey)
	return err
}

// fishCompletions makes Completions of fish's candidates: insert,
// candidate and description for each.
func fishCompletions(fields []string) []Completion {
	items := make([]Completion, 0, len(fields)/3)
	for i := 0; i+2 < len(fields); i += 3 {
		insert, label := fields[i], fields[i+1]
		items = append(items, Completion{
			Label:  label,
			Insert: insert,
			Detail: fields[i+2],
			// Fish doesn't say, but these are words with more to come: a
			// directory, an option's "=", a "user@".
			NoSpace: strings.HasSuffix(label, "/") || strings.HasSuffix(label, "=") ||
				strings.HasSuffix(label, "@") || strings.HasSuffix(label, ":"),
		})
	}
	return items
}
