package shell

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// A program's history: what a command that reads lines (a REPL: python,
// sqlite3, psql) was given before, for Up and Down while it reads another.
// It's the program's own history file, where it keeps one, and the lines
// sent to a program of that name since this process started, kept only in
// memory.

// maxProgramHistory bounds the entries kept, and read, per program.
const maxProgramHistory = 1000

// historyFiles are programs' history files, by program (see programKey):
// the environment variable naming it, and the file in $HOME otherwise.
var historyFiles = map[string]struct{ env, file string }{
	"python":  {"PYTHON_HISTORY", ".python_history"},
	"sqlite":  {"SQLITE_HISTORY", ".sqlite_history"},
	"psql":    {"PSQL_HISTORY", ".psql_history"},
	"mysql":   {"MYSQL_HISTFILE", ".mysql_history"},
	"mariadb": {"MYSQL_HISTFILE", ".mysql_history"},
	"gdb":     {"GDBHISTFILE", ".gdb_history"},
}

var sent = struct {
	sync.Mutex
	lines map[string][]string
}{lines: map[string][]string{}}

// programKey is a program's name without its version, so python3.12 and
// python3 share a history.
func programKey(name string) string {
	return strings.TrimRight(name, "0123456789.-")
}

// remember records line as given to the program in process group pgid.
func remember(pgid int, line string) {
	key := programKey(processName(pgid))
	if key == "" || line == "" {
		return
	}
	sent.Lock()
	defer sent.Unlock()
	l := sent.lines[key]
	if len(l) > 0 && l[len(l)-1] == line {
		return
	}
	l = append(l, line)
	if len(l) > maxProgramHistory {
		l = l[len(l)-maxProgramHistory:]
	}
	sent.lines[key] = l
}

// programHistory is the history of the program leading process group pgid,
// oldest first, without repeats: the later of two stays.
func programHistory(pgid int) []string {
	key := programKey(processName(pgid))
	if key == "" {
		return nil
	}
	var entries []string
	if f, ok := historyFiles[key]; ok {
		entries = readHistoryFile(historyPath(pgid, f.env, f.file))
	}
	sent.Lock()
	entries = append(entries, sent.lines[key]...)
	sent.Unlock()
	return lastOfEach(entries)
}

// historyPath is where a process keeps the history file named by variable
// env, or file in its home, by its own environment where that's readable.
func historyPath(pid int, env, file string) string {
	vars := map[string]string{}
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/environ"); err == nil {
		for _, kv := range bytes.Split(b, []byte{0}) {
			if k, v, ok := strings.Cut(string(kv), "="); ok {
				vars[k] = v
			}
		}
	} else {
		vars[env], vars["HOME"] = os.Getenv(env), os.Getenv("HOME")
	}
	if p := vars[env]; p != "" {
		return p
	}
	if vars["HOME"] == "" {
		return ""
	}
	return filepath.Join(vars["HOME"], file)
}

// readHistoryFile reads the last entries of a history file, a line each, as
// GNU readline writes it, or libedit (which marks its files, and escapes
// spaces and other characters in octal).
func readHistoryFile(path string) []string {
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	const most = 1 << 20
	if fi, err := f.Stat(); err == nil && fi.Size() > most {
		f.Seek(-most, io.SeekEnd)
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return nil
	}
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	libedit := len(lines) > 0 && lines[0] == "_HiStOrY_V2_"
	if libedit {
		lines = lines[1:]
	}
	var entries []string
	for _, l := range lines {
		if libedit {
			l = unescapeOctal(l)
		}
		if l != "" {
			entries = append(entries, l)
		}
	}
	if len(entries) > maxProgramHistory {
		entries = entries[len(entries)-maxProgramHistory:]
	}
	return entries
}

// unescapeOctal undoes libedit's escapes: \ and three octal digits.
func unescapeOctal(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// lastOfEach drops entries that come again later.
func lastOfEach(entries []string) []string {
	seen := make(map[string]bool, len(entries))
	out := make([]string, 0, len(entries))
	for i := len(entries) - 1; i >= 0; i-- {
		if !seen[entries[i]] {
			seen[entries[i]] = true
			out = append(out, entries[i])
		}
	}
	slices.Reverse(out)
	return out
}
