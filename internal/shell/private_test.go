//go:build linux

package shell

import (
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// What a session's shell runs has neither the pipes it's served by, nor the
// nonce, which others would forge its answers and commands' ends with.
func TestChannelIsPrivate(t *testing.T) {
	const bashrc = `
sh ~/probe ~/startup
PROMPT_COMMAND='sh ~/probe ~/hook'
_probe() { sh ~/probe ~/completion; }
complete -F _probe probed
complete -C 'sh ~/probe ~/completer' probed2
`
	const zshrc = `
sh ~/probe ~/startup
precmd() { sh ~/probe ~/hook }
autoload -Uz compinit; compinit -D -u
_probe() { sh ~/probe ~/completion }
compdef _probe probed
setopt allexport
`
	const fishrc = `
sh ~/probe ~/startup
function __pre --on-event fish_preexec; sh ~/probe ~/prehook; end
function __hook --on-event fish_postexec; sh ~/probe ~/hook; end
complete -c probed -f -a '(sh ~/probe ~/completion)'
`
	for _, c := range []struct {
		shell, rc string
		places    []string
	}{
		{"bash", bashrc, []string{"startup", "command", "job", "hook", "completion", "completer"}},
		{"zsh", zshrc, []string{"startup", "command", "job", "hook", "completion"}},
		{"fish", fishrc, []string{"startup", "command", "job", "substitution", "prehook", "hook", "completion"}},
		{"osh", "sh ~/probe ~/startup\n", []string{"startup", "command", "job"}},
	} {
		t.Run(c.shell, func(t *testing.T) {
			h := startIn(t, c.shell, newHome(t, files{
				rcfile[c.shell]: c.rc,
				"probe":         "readlink /proc/$$/fd/* >$1; env >$1.env\n",
			}))

			h.run("sh ~/probe ~/command")
			if c.shell == "fish" { // whose own descriptors go to these, whatever the command's are
				h.run("echo (sh ~/probe ~/substitution)")
			}
			h.run("sh ~/probe ~/job & wait")
			h.complete("probed ")
			h.complete("probed2 ")
			// The pipes still serve, after an interrupt too.
			id := h.begin("sleep 60")
			time.Sleep(300 * time.Millisecond)
			h.s.Interrupt(id)
			h.exit(id)
			h.run(`printf %s "$__rc_nonce" >~/nonce; true`)

			nonce := h.read("nonce")
			if c.shell != "osh" && nonce == "" {
				t.Error("no nonce")
			}
			environ, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", h.s.process.Pid))
			if err != nil {
				t.Fatal(err)
			}
			hasNonce := func(env string) bool {
				return nonce != "" && strings.Contains(env, nonce)
			}
			if hasNonce(string(environ)) {
				t.Error("the shell's environment has the nonce")
			}
			for _, place := range c.places {
				fds := h.read(place)
				if fds == "" {
					t.Errorf("%s: nothing was run", place)
				}
				for name, pipe := range map[string]*os.File{"responses": h.s.responses.(*os.File), "requests": h.s.requests.(*os.File)} {
					info, err := pipe.Stat()
					if err != nil {
						t.Fatal(err)
					}
					if strings.Contains(fds, fmt.Sprintf("pipe:[%d]", info.Sys().(*syscall.Stat_t).Ino)) {
						t.Errorf("%s: has the pipe for %s", place, name)
					}
				}
				if hasNonce(h.read(place + ".env")) {
					t.Errorf("%s: its environment has the nonce", place)
				}
			}
		})
	}
}
