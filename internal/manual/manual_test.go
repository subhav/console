package manual

import (
	"os"
	"path/filepath"
	"testing"
)

// pages are as man shows them, by name.
var pages = map[string]string{
	"tar.1": `TAR(1)            GNU TAR Manual            TAR(1)

NAME
       tar - an archiving utility

DESCRIPTION
       GNU tar saves many files together.

       It can also restore them.

OPTIONS
       -x, --extract, --get
              Extract files from an archive.  Arguments are optional.

       --exclude=PATTERN
              Exclude files matching PATTERN:

                  *.o     objects

              and so on.

       --exclude-from=FILE
              Exclude those in FILE.
`,
	"git.1": `GIT(1)      Git Manual      GIT(1)

NAME
       git - the stupid content tracker

OPTIONS
       -p, --paginate
           Pipe all output into less.
`,
	// Bold as printers have it, and other hyphens.
	"git-log.1": "GIT-LOG(1)      Git Manual      GIT-LOG(1)\n\nN\bNA\bAM\bME\bE\n       git\u2010log \u2014 Show commit logs\n\nOPTIONS\n" + `       -p, -u, --patch
           Generate patch.

       -U<n>, --unified=<n>
           Generate diffs with <n> lines of context.

       --[no-]mailmap, --[no-]use-mailmap
           Use mailmap file.
`,
	"rsync.1": `rsync(1)      User Commands      rsync(1)

OPTIONS SUMMARY
       --delete                 delete extraneous files
       --force                  force deletion of dirs

       --delete
              This tells rsync to delete extraneous files from the receiving side.

       -4
       --ipv4
              Prefer IPv4.
`,
	"iptables.8": "IPTABLES(8)\n\nNAME\n       iptables - administration tool\n",
}

func TestExplain(t *testing.T) {
	bin := t.TempDir()
	for name, text := range pages {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// One that's missing its pages says so, as minimal systems' man does.
	man := "#!/bin/sh\ncat \"" + bin + "/$2.$1\" 2>/dev/null || echo 'This system has been minimized.'\n"
	if err := os.WriteFile(filepath.Join(bin, "man"), []byte(man), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	var m Manual
	for _, c := range []struct {
		command []string
		word    string
		want    Entry
	}{
		{[]string{"tar"}, "-x", Entry{"-x, --extract, --get", "Extract files from an archive.  Arguments are optional.", "tar(1)"}},
		{[]string{"/bin/tar", "x"}, "--exclude=*.o", Entry{"--exclude=PATTERN", "Exclude files matching PATTERN:\n\n    *.o     objects\n\nand so on.", "tar(1)"}},
		{[]string{"tar"}, "--nosuch", Entry{}},
		{[]string{"git", "log"}, "-Up", Entry{"-p, -u, --patch", "Generate patch.", "git-log(1)"}},
		{[]string{"tar"}, "-", Entry{}},
		{nil, "tar", Entry{"tar", "an archiving utility\n\nGNU tar saves many files together.", "tar(1)"}},
		{nil, "iptables", Entry{"iptables", "administration tool", "iptables(8)"}},
		{nil, "nosuch", Entry{}},
		{nil, "../tar", Entry{}},
		{[]string{"git"}, "-p", Entry{"-p, --paginate", "Pipe all output into less.", "git(1)"}},
		{[]string{"git"}, "log", Entry{"git-log", "Show commit logs", "git-log(1)"}},
		{[]string{"git", "-C", "dir", "log"}, "-p", Entry{"-p, -u, --patch", "Generate patch.", "git-log(1)"}},
		{[]string{"git", "log"}, "-U", Entry{"-U<n>, --unified=<n>", "Generate diffs with <n> lines of context.", "git-log(1)"}},
		{[]string{"git", "log"}, "--no-use-mailmap", Entry{"--[no-]mailmap, --[no-]use-mailmap", "Use mailmap file.", "git-log(1)"}},
		{[]string{"git", "add"}, "log", Entry{}}, // a file
		{[]string{"rsync"}, "--delete", Entry{"--delete", "This tells rsync to delete extraneous files from the receiving side.", "rsync(1)"}},
		{[]string{"rsync"}, "--force", Entry{"--force", "force deletion of dirs", "rsync(1)"}},
		{[]string{"rsync"}, "-4", Entry{"-4\n--ipv4", "Prefer IPv4.", "rsync(1)"}},
		{[]string{"sudo", "git", "log"}, "-p", Entry{}},
	} {
		got, ok := m.Explain(c.command, c.word)
		if !ok {
			got = Entry{}
		}
		if got != c.want {
			t.Errorf("%q %q: %+v, want %+v", c.command, c.word, got, c.want)
		}
	}
}
