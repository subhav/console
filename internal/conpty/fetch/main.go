// Command fetch gets Microsoft's ConPTY, which the console on Windows needs beside it,
// of the package that's published for apps to come with: conpty.dll and
// OpenConsole.exe, in a folder for each architecture, here. go generate runs it, in
// internal/conpty. It does nothing if they're there.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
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
	// Which version is there.
	const note = "amd64/version.txt"
	if have, _ := os.ReadFile(note); string(have) == version {
		return
	}
	z, err := download()
	if err != nil {
		log.Fatal(err)
	}
	for file, in := range map[string]string{
		"amd64/conpty.dll":      "runtimes/win-x64/native/conpty.dll",
		"amd64/OpenConsole.exe": "build/native/runtimes/x64/OpenConsole.exe",
		"arm64/conpty.dll":      "runtimes/win-arm64/native/conpty.dll",
		"arm64/OpenConsole.exe": "build/native/runtimes/arm64/OpenConsole.exe",
	} {
		b, err := fs.ReadFile(z, in)
		if err == nil {
			err = write(file, b)
		}
		if err != nil {
			log.Fatal(err)
		}
	}
	if err := write(note, []byte(version)); err != nil {
		log.Fatal(err)
	}
}

func write(file string, b []byte) error {
	return errors.Join(os.MkdirAll(filepath.Dir(file), 0o755), os.WriteFile(file, b, 0o755))
}

func download() (fs.FS, error) {
	res, err := http.Get(address)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", address, res.Status)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	if got := sha256.Sum256(b); hex.EncodeToString(got[:]) != sum {
		return nil, errors.New("the package isn't the one expected")
	}
	return zip.NewReader(bytes.NewReader(b), int64(len(b)))
}
