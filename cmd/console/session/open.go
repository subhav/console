package session

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// maxShown bounds the files readFile reads.
const maxShown = 4 << 20

// readFile is the text of the file a file:// link names, for the client to
// show: a text file, not too big.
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
