package shell

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// posix is a Unix for programs on Windows, which a shell may be on: MSYS2's runtime,
// which Git for Windows comes with too, or Cygwin's. Its programs have a Unix's files,
// folders, terminals and signals, which Windows knows nothing of. Each installation is
// one of its own.
type posix struct {
	bin    string            // the folder of its programs, and of its runtime
	drives string            // what its name for C: is in: "/", or "/cygdrive/"
	names  map[string]string // of folders, by its names for them: Windows'
	git    bool              // whether it's Git's
}

// posixOf is what a shell is on, or nil if it's a program of Windows' own.
func posixOf(shell string) *posix {
	bin := filepath.Dir(shell)
	for runtime, drives := range map[string]string{"msys-2.0.dll": "/", "cygwin1.dll": "/cygdrive/"} {
		if _, err := os.Stat(filepath.Join(bin, runtime)); err == nil {
			_, err := os.Stat(filepath.Join(bin, `..\..\git-bash.exe`))
			return &posix{bin, drives, map[string]string{}, err == nil}
		}
	}
	return nil
}

// posixFolders are where there may be programs of each: Git's, MSYS2's, and Cygwin's.
func posixFolders() []string {
	var folders []string
	for _, at := range []struct {
		root      registry.Key
		key, name string
		in        string
	}{
		{registry.CURRENT_USER, `Software\GitForWindows`, "InstallPath", `usr\bin`},
		{registry.LOCAL_MACHINE, `Software\GitForWindows`, "InstallPath", `usr\bin`},
		{registry.LOCAL_MACHINE, `Software\Cygwin\setup`, "rootdir", "bin"},
	} {
		key, err := registry.OpenKey(at.root, at.key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		if dir, _, err := key.GetStringValue(at.name); err == nil {
			folders = append(folders, filepath.Join(dir, at.in))
		}
		key.Close()
	}
	// MSYS2 doesn't say where it is, but it's seldom elsewhere.
	return append(folders, filepath.Join(os.Getenv("SystemDrive")+`\`, `msys64\usr\bin`))
}

// command is cmd, a shell on p, to be started by Windows, which can only give it
// three files; and it has no terminal unless one of them is the console. So requests and
// responses share a pipe, which is its stdin, and its stdout is the console. Then a sh
// gives each of them the place it has in cmd, where those of ch stand for them.
//
// A program can open such a file again, by its name in /dev/fd, as zsh and fish do, only
// if it's a pipe of the posix's own. So theirs are, with a cat between each and ours.
func (p *posix) command(cmd *exec.Cmd, ch channel) *exec.Cmd {
	from := map[any]string{
		ch.requests: "<&5", ch.responses: ">&5", ch.stderr: ">&7", ch.tty: "<>/dev/tty", nil: "</dev/null",
	}
	if programName(cmd.Path) != "bash" {
		// ^C isn't for them.
		from[ch.requests] = `< <(trap "" INT QUIT TSTP; exec cat <&5)`
		from[ch.responses] = `> >(trap "" INT QUIT TSTP; exec cat >&5)`
		from[ch.stderr] = `> >(trap "" INT QUIT TSTP; exec cat >&7)`
	}
	files := []any{cmd.Stdin, cmd.Stdout, cmd.Stderr}
	for _, f := range cmd.ExtraFiles {
		files = append(files, f)
	}
	script := `exec 5<&0 7>&2; exec "$0" "$@"`
	for fd, f := range files {
		script += fmt.Sprintf(" %d%s", fd, from[f])
	}
	// In its own folder of programs, which it has by this name too.
	args := append([]string{"-c", script + " 5<&- 7>&-", "/usr/bin/" + programName(cmd.Path)}, cmd.Args[1:]...)
	sh := exec.Command(filepath.Join(p.bin, "bash.exe"), args...)
	sh.Stdin, sh.Stderr, sh.Dir = ch.requests, ch.stderr, cmd.Dir
	sh.Env = append(cmd.Env, "CHERE_INVOKING=1") // or the system's profile goes home
	if _, set := lookupEnv(sh.Env, "MSYSTEM"); !set && p.git {
		sh.Env = append(sh.Env, "MSYSTEM=MINGW64") // as git-bash.exe has it, for the PATH
	}
	return sh
}

var (
	windowsDrive = regexp.MustCompile(`^([A-Za-z]):($|[/\\])`)
	posixDrive   = regexp.MustCompile(`^([a-z])($|/)`)
)

// windows is Windows' name for a folder that the shell calls dir.
func (p *posix) windows(dir string) string {
	if path, ok := strings.CutPrefix(dir, p.drives); ok {
		if m := posixDrive.FindString(path); m != "" {
			return strings.ToUpper(path[:1]) + ":/" + path[len(m):]
		}
	}
	if name, known := p.names[dir]; known {
		return name
	}
	out, err := exec.Command(filepath.Join(p.bin, "cygpath.exe"), "-m", "--", dir).Output()
	if err != nil {
		return dir
	}
	name := strings.TrimRight(string(out), "\r\n")
	p.names[dir] = name
	return name
}

// path is the shell's name for a file, by Windows' for it.
func (p *posix) path(name string) string {
	if !windowsDrive.MatchString(name) {
		return name
	}
	return strings.TrimSuffix(p.drives+strings.ToLower(name[:1])+"/"+filepath.ToSlash(name[2:])[min(1, len(name)-2):], "/")
}

// folder is how the client has the shell's name for a folder: as Windows does, but with
// slashes.
func (s *Shell) folder(dir string) string {
	if p := s.terminal.posix; p != nil {
		return p.windows(dir)
	}
	return filepath.ToSlash(dir)
}

// path is the shell's name for a file of ours, or of the client's.
func (s *Shell) path(name string) string {
	if p := s.terminal.posix; p != nil {
		return p.path(name)
	}
	return name
}

// posixModes asks for the modes of the terminal that programs on a posix have. It
// edits their lines, and echoes, by itself, and has Windows send it keys, whatever they
// asked for. What they did ask for, only a program on it can tell: stty. To start that
// from here takes 0.1 s, but a sh that waits to be asked starts it in a fifth of that.
type posixModes struct {
	in    io.Writer
	out   *bufio.Reader
	saved string // as stty -g says them
	last  uint32 // as a console's
	at    time.Time
	took  time.Duration
}

// posixAsk puts the modes it reads in place, or for "", says which there are. And INT has
// it interrupt the last job with one of some programs, by their numbers for Windows, or
// if there's none, the shell, whose process group this is in. Its stty has to be the installation's own.
const posixAsk = `PATH=/usr/bin; trap '' INT QUIT TSTP TTIN TTOU; exec 3<>/dev/tty 2>/dev/null
while read -r ask programs; do
	case $ask in
	"") stty -g <&3 || echo ;;
	INT)
		job=0
		for at in /proc/[0-9]*; do
			read -r pid <$at/winpid && case " $programs " in
			*" $pid "*) read -r job <$at/pgid && job=-$job ;;
			esac
		done
		kill -INT -- $job; stty -g <&3 || echo ;;
	*) stty "$ask" <&3; echo "$ask" ;;
	esac
done`

// startPosixModes starts sh, which is the shell's installation's.
func startPosixModes(sh string) (*posixModes, int, error) {
	cmd := exec.Command(sh, "-c", posixAsk)
	// It has the console as its stderr, without which it has no terminal.
	console, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
	if err != nil {
		return nil, 0, err
	}
	defer console.Close()
	cmd.Stderr = console
	ask, err1 := cmd.StdinPipe()
	out, err2 := cmd.StdoutPipe()
	if err := errors.Join(err1, err2); err != nil {
		return nil, 0, err
	}
	if err := cmd.Start(); err != nil {
		return nil, 0, err
	}
	m := &posixModes{in: ask, out: bufio.NewReader(out)}
	m.saved = m.look()
	return m, cmd.Process.Pid, nil
}

// look returns the modes there are.
func (m *posixModes) look() string { return m.ask("") }

// ask is for posixAsk, and returns what it says.
func (m *posixModes) ask(modes string) string {
	began := time.Now()
	fmt.Fprintln(m.in, modes)
	said, _ := m.out.ReadString('\n')
	said = strings.TrimSpace(said)
	m.at, m.took = time.Now(), time.Since(began)
	// Its flags are for input, output, control, and local ones; then the keys.
	const isig, icanon, echo = 1, 2, 4
	m.last = 0
	if flags := strings.Split(said, ":"); len(flags) > 3 {
		local, _ := strconv.ParseUint(flags[3], 16, 32)
		for flag, mode := range map[uint64]uint32{
			isig:   windows.ENABLE_PROCESSED_INPUT,
			icanon: windows.ENABLE_LINE_INPUT,
			echo:   windows.ENABLE_ECHO_INPUT,
		} {
			if local&flag != 0 {
				m.last |= mode
			}
		}
	}
	return said
}

// now is the modes, as they were lately: to look takes up a tenth of the time at most.
func (m *posixModes) now() uint32 {
	if time.Since(m.at) > 10*m.took {
		m.look()
	}
	return m.last
}

// reset puts back those saved, even if they're still there: without that, Git's doesn't
// see to ^C for the programs a shell runs.
func (m *posixModes) reset() { m.ask(m.saved) }
