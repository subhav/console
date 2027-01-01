package session

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// dir is the folder the shell's in, once it has started. Callers hold mu.
func (s *Session) dir() string {
	if s.hello == nil {
		return ""
	}
	return s.hello.Dir
}

// from is dir, for a path the user typed.
func (s *Session) from() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dir()
}

// folder is the full path of a folder as the user typed it, if there's one:
// from the one the shell's in, or home (~).
func (s *Session) folder(typed string) (string, error) {
	path := fullPath(s.from(), typed)
	info, err := os.Stat(path)
	switch {
	case os.IsNotExist(err):
		return "", fmt.Errorf("there's no folder %s", typed)
	case err != nil:
		return "", fmt.Errorf("can't go to %s: %w", typed, errors.Unwrap(err))
	case !info.IsDir():
		return "", fmt.Errorf("%s isn't a folder", typed)
	}
	return path, nil
}

// fullPath is a path typed in dir.
func fullPath(dir, typed string) string {
	if typed == "~" || strings.HasPrefix(filepath.ToSlash(typed), "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, typed[1:])
		}
	}
	if v := filepath.VolumeName(typed); v != "" && v == typed {
		typed += "/" // C: is the folder last gone to there
	}
	if filepath.IsAbs(typed) {
		return filepath.Clean(typed)
	}
	return filepath.Join(dir, typed)
}

// maxFolders is how many folders are offered for a path.
const maxFolders = 100

// folders are those a path being typed in dir may go on to: in the folder
// it names so far, those whose names start as it ends, in any case; hidden
// ones only if it ends in a dot name. They're as it was typed.
func folders(dir, typed string) []string {
	if typed == "~" {
		return []string{"~"}
	}
	typed = filepath.ToSlash(typed)
	parent, start := typed[:strings.LastIndexByte(typed, '/')+1], filepath.Base("/"+typed)
	if strings.HasSuffix(typed, "/") || typed == "" {
		start = ""
	}
	in := fullPath(dir, parent)
	entries, err := os.ReadDir(in)
	if err != nil {
		return nil
	}
	var found []string
	for _, e := range entries {
		name := e.Name()
		if len(name) < len(start) || !strings.EqualFold(name[:len(start)], start) ||
			strings.HasPrefix(name, ".") && !strings.HasPrefix(start, ".") {
			continue
		}
		if !e.IsDir() {
			if e.Type()&os.ModeSymlink == 0 {
				continue
			}
			if info, err := os.Stat(filepath.Join(in, name)); err != nil || !info.IsDir() {
				continue
			}
		}
		if found = append(found, parent+name); len(found) == maxFolders {
			break
		}
	}
	return found
}
