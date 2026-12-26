package session

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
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
// (OSC 8), or a location found in it. It opens as a file manager would open
// it. The program chose where the link points, and the user may see only its
// text: so what could run is a programError, till they were asked, by its own
// name.
func openFile(o protocol.Open) error {
	path, info, err := linkedFile(o.URI)
	if err != nil {
		return err
	}
	// What a symbolic link names, whose own name may not say what it is.
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return err
	}
	if isProgram(path, info) && !o.Program {
		return &programError{path}
	}
	cmd := opener(path)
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

// readFile is the text of the file a file:// link names, for the client to
// show where it can't be opened (see hasDesktop): a text file, not too big.
func readFile(uri string) (string, error) {
	path, info, err := linkedFile(uri)
	switch {
	case err != nil:
		return "", err
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("can't show %s: it isn't a file", filepath.Base(path))
	case info.Size() > maxShown:
		return "", fmt.Errorf("can't show %s: it's too big", filepath.Base(path))
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
		return "", fmt.Errorf("can't show %s: it isn't text", filepath.Base(path))
	}
	return string(b), nil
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
