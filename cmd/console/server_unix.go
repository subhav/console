//go:build !windows

package main

import (
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"

	"github.com/raggedy/console/cmd/console/relay"
	"github.com/raggedy/console/cmd/console/server"
	"github.com/raggedy/console/internal/pager"
)

// pagerMain runs the pager, if this program was run as one.
func pagerMain() (int, bool) {
	if !pager.Invoked() {
		return 0, false
	}
	return pager.Main(), true
}

func runServer() {
	if *stdio {
		server.Stdio(server.Config{Dir: *startDir, Shell: *shellCmd})
	}
	// The client, and a session for each of its pages: each run as a child,
	// as a launcher's are, so a session is the same whatever runs it.
	exe, err := os.Executable()
	if err != nil {
		log.Fatal(err)
	}
	args := append([]string{"-stdio"}, sessionArgs()...)
	sessions := &relay.Relay{Command: func() *exec.Cmd { return exec.Command(exe, args...) }}
	token := relay.NewToken()
	mux := http.NewServeMux()
	mux.Handle("/", relay.Client(client()))
	mux.Handle("/ws", relay.Guard(token, sessions))
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Open http://%s/#token=%s", ln.Addr(), token)
	log.Fatal(http.Serve(ln, mux))
}
