// Command fetch puts Microsoft's ConPTY, which the console on Windows needs beside
// it, in a folder: conpty.dll and OpenConsole.exe, of the package that's published
// for apps to come with. It does nothing if they're there.
//
//	go run ./internal/conpty/fetch [-arch arm64] folder
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
)

const (
	version = "1.25.261218001"
	address = "https://api.nuget.org/v3-flatcontainer/microsoft.windows.console.conpty/" + version + "/microsoft.windows.console.conpty." + version + ".nupkg"
	sum     = "86e2d70f26646b6d717471d31d3c66651de9c2d96fd3e893a798e1682c9054ed"
)

func main() {
	log.SetFlags(0)
	arch := flag.String("arch", "amd64", "of the Windows it's for: amd64 or arm64")
	flag.Parse()
	theirs := map[string]string{"amd64": "x64", "arm64": "arm64"}[*arch]
	if flag.NArg() != 1 || theirs == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := fetch(flag.Arg(0), theirs); err != nil {
		log.Fatal(err)
	}
}

func fetch(dir, arch string) error {
	// Which version is there.
	note := filepath.Join(dir, "conpty-version.txt")
	want := version + " " + arch + "\n"
	if have, _ := os.ReadFile(note); string(have) == want {
		return nil
	}
	res, err := http.Get(address)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s: %s", address, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return err
	}
	if got := sha256.Sum256(b); hex.EncodeToString(got[:]) != sum {
		return errors.New("the package isn't the one expected")
	}
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return err
	}
	for name, in := range map[string]string{
		"conpty.dll":      "runtimes/win-" + arch + "/native/conpty.dll",
		"OpenConsole.exe": "build/native/runtimes/" + arch + "/OpenConsole.exe",
	} {
		f, err := z.Open(in)
		if err != nil {
			return err
		}
		b, err := io.ReadAll(f)
		if err != nil {
			return err
		}
		// One that's in use can't be written over, but it can be renamed.
		path := filepath.Join(dir, name)
		if _, err := os.Stat(path); err == nil {
			if err := os.Rename(path, filepath.Join(dir, fmt.Sprintf("old-%d-%s", os.Getpid(), name))); err != nil {
				return err
			}
		}
		if err := os.WriteFile(path, b, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(note, []byte(want), 0o644)
}
