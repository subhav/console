package host

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A Link is a file:// link to open.
type Link struct {
	URI     string // its fragment may be a line and column: "#12:5"
	Editor  bool   // in the user's editor
	Program bool   // though it's a program, as the user has said to
}

// A ProgramError is why a file doesn't open: it's a program, Path, and the user
// hasn't been asked.
type ProgramError struct{ Path string }

func (e *ProgramError) Error() string { return filepath.Base(e.Path) + " is a program" }

// Open opens a file:// link from a program's output: one it made
// (OSC 8), or a location such as main.go:12:5 found in it, whose fragment
// is the line and column ("#12:5"). It opens as a file manager would open it,
// or in the user's editor. The program chose where the link points, and the
// user may see only its text: so what could run is a ProgramError, till they
// were asked, by its own name. It returns once the application does, which for
// some is as the user closes the file.
func Open(o Link) error {
	path, info, err := linkedFile(o.URI)
	if err != nil {
		return err
	}
	if o.Editor {
		e := findEditor()
		if e == nil {
			return fmt.Errorf("couldn't open %s: there's no editor for it", filepath.Base(path))
		}
		line, col := lineOf(o.URI)
		err = run(e.open(path, line, col))
	} else {
		// What a symbolic link names, whose own name may not say what it is.
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
		if isProgram(path, info) && !o.Program {
			return &ProgramError{path}
		}
		err = opener(path)
	}
	if err != nil {
		return fmt.Errorf("couldn't open %s: %w", filepath.Base(path), err)
	}
	return nil
}

// run runs a command that opens something: its error is what it said, if it did.
func run(cmd *exec.Cmd) error {
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	apart(cmd)
	err := cmd.Run()
	if msg := strings.TrimSpace(stderr.String()); err != nil && msg != "" {
		return errors.New(msg)
	}
	return err
}

// maxShown bounds the files Read reads.
const maxShown = 4 << 20

// pictureKind is what kind of picture a file is, by how it starts, of those that
// are shown as such; or "" if it isn't one.
func pictureKind(file []byte) string {
	starts := func(s string) bool { return bytes.HasPrefix(file, []byte(s)) }
	switch {
	case starts("\x89PNG\r\n\x1a\n"):
		return "image/png"
	case starts("\xff\xd8\xff"):
		return "image/jpeg"
	case starts("GIF8"):
		return "image/gif"
	case starts("RIFF") && len(file) >= 12 && string(file[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

// Read reads the file a file:// link names, for the client to show where it
// can't be opened (see hasDesktop): text or a picture, not too big. It says which,
// as a MIME type.
func Read(uri string) (kind string, data []byte, err error) {
	path, info, err := linkedFile(uri)
	switch {
	case err != nil:
		return "", nil, err
	case !info.Mode().IsRegular():
		return "", nil, fmt.Errorf("can't show %s: it isn't a file", filepath.Base(path))
	case info.Size() > maxShown:
		return "", nil, fmt.Errorf("can't show %s: it's too big", filepath.Base(path))
	}
	if data, err = os.ReadFile(path); err != nil {
		return "", nil, err
	}
	if kind = pictureKind(data); kind != "" {
		return kind, data, nil
	}
	if utf8.Valid(data) && bytes.IndexByte(data, 0) < 0 {
		return "text/plain; charset=utf-8", data, nil
	}
	return "", nil, fmt.Errorf("can't show %s: it isn't text or a picture", filepath.Base(path))
}

// linkedFile is the file a file:// link names, if it's on this machine and
// there.
func linkedFile(uri string) (string, os.FileInfo, error) {
	path, err := localPath(uri)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		return "", nil, fmt.Errorf("there's no %s", path)
	}
	return path, info, err
}

// localPath is the path a file:// URI names, if it's on this machine.
func localPath(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "file" {
		return "", fmt.Errorf("not a file link: %q", uri)
	}
	path := u.Path
	if runtime.GOOS == "windows" {
		path = strings.TrimPrefix(path, "/") // of /C:/Windows
	}
	if !filepath.IsAbs(path) {
		return "", fmt.Errorf("not a file link: %q", uri)
	}
	if !isThisHost(u.Host) {
		return "", fmt.Errorf("%s is on %s, not this machine", filepath.Base(u.Path), u.Host)
	}
	return filepath.Clean(path), nil
}

func isThisHost(host string) bool {
	if host == "" || host == "localhost" {
		return true
	}
	name, err := os.Hostname()
	return err == nil && strings.EqualFold(host, name)
}

// lineOf is the line and column a link's fragment names, 0 for none.
func lineOf(uri string) (line, col int) {
	u, err := url.Parse(uri)
	if err != nil {
		return 0, 0
	}
	l, c, _ := strings.Cut(u.Fragment, ":")
	if line, err = strconv.Atoi(l); err != nil || line < 1 {
		return 0, 0
	}
	if col, err = strconv.Atoi(c); err != nil || col < 1 {
		return line, 0
	}
	return line, col
}
