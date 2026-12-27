package host

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/raggedy/console/cmd/console/session/protocol"
)

// A programError is why a file doesn't open: it's a program, and the user
// hasn't been asked.
type programError struct{ path string }

func (e *programError) Error() string { return filepath.Base(e.path) + " is a program" }

// openFile opens a file:// link from a program's output: one it made
// (OSC 8), or a location such as main.go:12:5 found in it, whose fragment
// is the line and column ("#12:5"). It opens as a file manager would open it,
// or in the user's editor. The program chose where the link points, and the
// user may see only its text: so what could run is a programError, till they
// were asked, by its own name.
func openFile(o protocol.Open) error {
	path, info, err := linkedFile(o.URI)
	if err != nil {
		return err
	}
	var cmd *exec.Cmd
	if o.Editor {
		e := findEditor()
		if e == nil {
			return fmt.Errorf("couldn't open %s: there's no editor for it", filepath.Base(path))
		}
		line, col := lineOf(o.URI)
		cmd = e.open(path, line, col)
	} else {
		// What a symbolic link names, whose own name may not say what it is.
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
		if isProgram(path, info) && !o.Program {
			return &programError{path}
		}
		cmd = opener(path)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	// Its own session, so ^C to the session doesn't reach the application.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			err = fmt.Errorf("%s", msg)
		}
		return fmt.Errorf("couldn't open %s: %w", filepath.Base(path), err)
	}
	return nil
}

// maxShown bounds the files readFile reads.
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

// readFile reads the file a file:// link names, for the client to show where it
// can't be opened (see hasDesktop): text or a picture, not too big.
func readFile(uri string) (protocol.File, error) {
	var f protocol.File
	path, info, err := linkedFile(uri)
	switch {
	case err != nil:
		return f, err
	case !info.Mode().IsRegular():
		return f, fmt.Errorf("can't show %s: it isn't a file", filepath.Base(path))
	case info.Size() > maxShown:
		return f, fmt.Errorf("can't show %s: it's too big", filepath.Base(path))
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return f, err
	}
	if f.Picture = pictureKind(b); f.Picture != "" {
		f.Data = base64.StdEncoding.EncodeToString(b)
	} else if utf8.Valid(b) && bytes.IndexByte(b, 0) < 0 {
		f.Data = string(b)
	} else {
		return f, fmt.Errorf("can't show %s: it isn't text or a picture", filepath.Base(path))
	}
	return f, nil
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
	if err != nil || u.Scheme != "file" || !filepath.IsAbs(u.Path) {
		return "", fmt.Errorf("not a file link: %q", uri)
	}
	if !isThisHost(u.Host) {
		return "", fmt.Errorf("%s is on %s, not this machine", filepath.Base(u.Path), u.Host)
	}
	return filepath.Clean(u.Path), nil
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
