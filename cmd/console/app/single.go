//go:build !nowails && (windows || (purego && (linux || darwin)))

package app

import (
	"crypto/sha256"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// answerWait is how long the app running has to take a launch's window. One
// that's just starting takes a moment.
const answerWait = 5 * time.Second

// join is this app, or if one is running, has that open this one's window,
// and exits: Wails finds it, and sends it what's in SingleInstance. What
// Wails doesn't do is see that a window opens whatever happens to that app,
// so if it doesn't take this one, being stuck, or on its way out, this
// launch gets an app of its own.
func (n *native) join(options application.Options) *application.App {
	if n.config.Alone || !canJoin() {
		return application.New(options)
	}
	alone := func(why any) {
		log.Printf("the console running doesn't take this window (%v): opening it alone", why)
		startAlone(os.Args[1:], "")
		os.Exit(0)
	}
	joining := true // till New returns, if it does
	options.ErrorHandler = func(err error) {
		if joining {
			alone(err)
		}
		log.Print(err)
	}
	options.SingleInstance = &application.SingleInstanceOptions{
		UniqueID:               appID(),
		AdditionalData:         map[string]string{"place": n.config.place().Encode(), "at": time.Now().Format(time.RFC3339Nano)},
		OnSecondInstanceLaunch: n.launched,
	}
	platformHandOff()
	late := time.AfterFunc(answerWait, func() { alone("no answer") })
	app := application.New(options)
	late.Stop()
	joining = false
	return app
}

// launched opens the window of another launch, in front.
func (n *native) launched(other application.SecondInstanceData) {
	if at, err := time.Parse(time.RFC3339Nano, other.AdditionalData["at"]); err != nil || time.Since(at) > answerWait {
		return // it gave up waiting
	}
	if n.ended.Load() {
		startAlone(other.Args[1:], other.WorkingDir)
		return
	}
	<-n.ready // it may come as this app starts
	place := other.AdditionalData["place"]
	log.Printf("another launch: opening a window at %s", place)
	windows := n.app.Window.GetAll()
	if len(windows) == 0 {
		return
	}
	beside := windows[0]
	if current := n.app.Window.Current(); current != nil {
		beside = current
	}
	n.openBeside(beside, place).Focus()
}

// startAlone launches the console again, with these arguments, in a process
// of its own.
func startAlone(args []string, dir string) {
	exe, err := os.Executable()
	if err != nil {
		log.Print(err)
		return
	}
	cmd := exec.Command(exe, append([]string{"-alone"}, args...)...)
	cmd.Dir = dir
	cmd.Stderr = os.Stderr
	detach(cmd)
	if err := cmd.Start(); err != nil {
		log.Print(err)
	}
}

// appID names the app among those running: this build of it, so a new one
// isn't opened by an old one; and on Linux, on this display.
func appID() string {
	exe, _ := os.Executable()
	key := sha256.Sum256(fmt.Append(nil, fileStamp(exe), os.Getenv("WAYLAND_DISPLAY"), os.Getenv("DISPLAY")))
	return fmt.Sprintf("raggedy.console.b%x", key[:8])
}

// fileStamp is what changes as a file does, without reading it; or its path
// alone, if it isn't there.
func fileStamp(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return path
	}
	return fmt.Sprint(path, info.Size(), info.ModTime().UnixNano())
}

// canJoin reports whether apps can find each other: on Linux, over the
// session's bus, without which Wails wouldn't start.
func canJoin() bool {
	if runtime.GOOS != "linux" || os.Getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		return true
	}
	return fileExists(filepath.Join(os.Getenv("XDG_RUNTIME_DIR"), "bus"))
}
