//go:build linux

package shell

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
		shell, rcfile, rc string
		places            []string
	}{
		{"bash", ".bash_profile", bashrc, []string{"startup", "command", "job", "hook", "completion", "completer"}},
		{"zsh", ".zshrc", zshrc, []string{"startup", "command", "job", "hook", "completion"}},
		{"fish", ".config/fish/config.fish", fishrc, []string{"startup", "command", "job", "substitution", "prehook", "hook", "completion"}},
		{"osh", ".config/oils/oshrc", "sh ~/probe ~/startup\n", []string{"startup", "command", "job"}},
	} {
		t.Run(c.shell, func(t *testing.T) {
			if _, err := exec.LookPath(c.shell); err != nil {
				t.Skip(c.shell + " isn't installed")
			}
			home := t.TempDir()
			rcfile := filepath.Join(home, c.rcfile)
			os.MkdirAll(filepath.Dir(rcfile), 0o755)
			for file, text := range map[string]string{
				rcfile:                       c.rc,
				filepath.Join(home, "probe"): "readlink /proc/$$/fd/* >$1; env >$1.env\n",
			} {
				if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			s, err := Start(Options{Shell: c.shell, Dir: home, Env: append(os.Environ(), "HOME="+home, "ZDOTDIR="+home, "XDG_CONFIG_HOME="+home+"/.config")})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			h := &harness{t: t, s: s, out: map[int]map[string]string{}}
			h.until(func(e Event) bool { return e.Kind == Ready })

			h.run(1, "sh ~/probe ~/command")
			if c.shell == "fish" { // whose own descriptors go to these, whatever the command's are
				h.run(7, "echo (sh ~/probe ~/substitution)")
			}
			h.run(2, "sh ~/probe ~/job & wait")
			for i, line := range []string{"probed ", "probed2 "} {
				if err := s.Complete(3+i, 0, line); err != nil {
					t.Fatal(err)
				}
				h.until(func(e Event) bool { return e.Kind == Completions && e.Req == 3+i })
			}
			// The pipes still serve, after an interrupt too.
			s.Run(5, "sleep 60")
			time.Sleep(300 * time.Millisecond)
			s.Interrupt(5)
			h.until(func(e Event) bool { return e.Kind == Exit && e.ID == 5 })
			h.run(6, `printf %s "$__rc_nonce" >~/nonce; true`)

			nonce, _ := os.ReadFile(filepath.Join(home, "nonce"))
			if c.shell != "osh" && len(nonce) == 0 {
				t.Error("no nonce")
			}
			environ, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", s.shell.Process.Pid))
			if err != nil {
				t.Fatal(err)
			}
			hasNonce := func(env []byte) bool {
				return len(nonce) > 0 && strings.Contains(string(env), string(nonce))
			}
			if hasNonce(environ) {
				t.Error("the shell's environment has the nonce")
			}
			for _, place := range c.places {
				files, err := os.ReadFile(filepath.Join(home, place))
				if err != nil {
					t.Errorf("%s: %v", place, err)
				}
				for name, pipe := range map[string]*os.File{"responses": s.respR, "requests": s.req} {
					info, err := pipe.Stat()
					if err != nil {
						t.Fatal(err)
					}
					if strings.Contains(string(files), fmt.Sprintf("pipe:[%d]", info.Sys().(*syscall.Stat_t).Ino)) {
						t.Errorf("%s: has the pipe for %s", place, name)
					}
				}
				if env, _ := os.ReadFile(filepath.Join(home, place+".env")); hasNonce(env) {
					t.Errorf("%s: its environment has the nonce", place)
				}
			}
		})
	}
}
