package msys

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/raggedy/console/internal/process"
)

// Install is an installation of one. Its programs have a Unix's files,
// folders, terminals and signals, which Windows knows nothing of. Each installation is
// one of its own.
type Install struct {
	bin    string            // the folder of its programs, and of its runtime
	drives string            // what its name for C: is in: "/", or "/cygdrive/"
	names  map[string]string // of folders, by its names for them: Windows'
	Git    bool              // whether it's Git's
}

// Of is what a program is on, or nil if it's a program of Windows' own.
func Of(program string) *Install {
	bin := filepath.Dir(program)
	for runtime, drives := range map[string]string{"msys-2.0.dll": "/", "cygwin1.dll": "/cygdrive/"} {
		if _, err := os.Stat(filepath.Join(bin, runtime)); err == nil {
			_, err := os.Stat(filepath.Join(bin, `..\..\git-bash.exe`))
			return &Install{bin, drives, map[string]string{}, err == nil}
		}
	}
	return nil
}

// Program is the path of one of its own.
func (p *Install) Program(name string) string { return filepath.Join(p.bin, name+".exe") }

// Folders are where there may be programs of each: Git's, MSYS2's, and Cygwin's.
func Folders() []string {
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

// Files are what a program of its can be started with, where each stands for
// itself in a command.
type Files struct {
	In, Out *os.File // to read and to write: one pipe, for both
	Stderr  *os.File
	TTY     *os.File // the terminal it's started in
}

// Command is cmd, a program on p, to be started by Windows, which can only give it
// three files; and it has no terminal unless one of them is the console. So in and out
// share a pipe, which is its stdin, and its stdout is the console. Then a sh
// gives each of files the place it has in cmd.
//
// A program can open such a file again, by its name in /dev/fd, as zsh and fish do, only
// if it's a pipe of its own. So theirs are, with a cat between each and ours.
func (p *Install) Command(cmd *exec.Cmd, files Files) *exec.Cmd {
	from := map[any]string{
		files.In: "<&5", files.Out: ">&5", files.Stderr: ">&7", files.TTY: "<>/dev/tty", nil: "</dev/null",
	}
	if process.Program(cmd.Path) != "bash" {
		// ^C isn't for them.
		from[files.In] = `< <(trap "" INT QUIT TSTP; exec cat <&5)`
		from[files.Out] = `> >(trap "" INT QUIT TSTP; exec cat >&5)`
		from[files.Stderr] = `> >(trap "" INT QUIT TSTP; exec cat >&7)`
	}
	places := []any{cmd.Stdin, cmd.Stdout, cmd.Stderr}
	for _, f := range cmd.ExtraFiles {
		places = append(places, f)
	}
	script := `exec 5<&0 7>&2; exec "$0" "$@"`
	for fd, f := range places {
		script += fmt.Sprintf(" %d%s", fd, from[f])
	}
	// In its own folder of programs, which it has by this name too.
	args := append([]string{"-c", script + " 5<&- 7>&-", "/usr/bin/" + process.Program(cmd.Path)}, cmd.Args[1:]...)
	sh := exec.Command(p.Program("bash"), args...)
	sh.Stdin, sh.Stderr, sh.Dir = files.In, files.Stderr, cmd.Dir
	sh.Env = append(cmd.Env, "CHERE_INVOKING=1") // or the system's profile goes home
	if set := slices.ContainsFunc(sh.Env, func(kv string) bool { return strings.HasPrefix(kv, "MSYSTEM=") }); !set && p.Git {
		sh.Env = append(sh.Env, "MSYSTEM=MINGW64") // as git-bash.exe has it, for the PATH
	}
	return sh
}

var (
	windowsDrive = regexp.MustCompile(`^([A-Za-z]):($|[/\\])`)
	msysDrive    = regexp.MustCompile(`^([a-z])($|/)`)
)

// Windows is Windows' name for a folder that its programs call dir.
func (p *Install) Windows(dir string) string {
	if path, ok := strings.CutPrefix(dir, p.drives); ok {
		if m := msysDrive.FindString(path); m != "" {
			return strings.ToUpper(path[:1]) + ":/" + path[len(m):]
		}
	}
	if name, known := p.names[dir]; known {
		return name
	}
	out, err := exec.Command(p.Program("cygpath"), "-m", "--", dir).Output()
	if err != nil {
		return dir
	}
	name := strings.TrimRight(string(out), "\r\n")
	p.names[dir] = name
	return name
}

// Path is its programs' name for a file, by Windows' for it.
func (p *Install) Path(name string) string {
	if !windowsDrive.MatchString(name) {
		return name
	}
	return strings.TrimSuffix(p.drives+strings.ToLower(name[:1])+"/"+filepath.ToSlash(name[2:])[min(1, len(name)-2):], "/")
}
