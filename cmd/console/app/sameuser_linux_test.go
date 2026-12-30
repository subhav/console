package app

import (
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSameUser(t *testing.T) {
	t.Setenv("WSL_DISTRO_NAME", "")
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0"} {
		tcp, err := net.Listen("tcp", addr)
		if err != nil {
			t.Logf("%s: %v", addr, err) // no IPv6, say
			continue
		}
		ln := sameUser(tcp)
		defer ln.Close()
		accepted := make(chan string, 10)
		go func() {
			for {
				conn, err := ln.Accept()
				if err != nil {
					return
				}
				b := make([]byte, 10)
				n, _ := conn.Read(b)
				accepted <- string(b[:n])
				conn.Close()
			}
		}()
		send := func(said string) {
			conn, err := net.Dial("tcp", ln.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.Write([]byte(said))
			time.Sleep(100 * time.Millisecond)
		}
		if os.Getuid() == 0 {
			host, port, _ := net.SplitHostPort(ln.Addr().String())
			// Another user, whose connection waits, or closes at once.
			for _, then := range []string{"; sleep 0.2", ""} {
				cmd := exec.Command("bash", "-c", `exec 3<>/dev/tcp/$1/$2 && printf other >&3`+then, "bash", host, port)
				cmd.Dir = "/"
				cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Logf("bash: %v, %s", err, out)
				}
			}
		}
		send("ours")
		select {
		case got := <-accepted:
			if got != "ours" {
				t.Errorf("%s: accepted %q", addr, got)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s: this user's connection wasn't accepted", addr)
		}
	}
}

// One of another's, if they're let in too.
func TestSameUserOthers(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("only root can connect as another user")
	}
	t.Setenv("WSL_DISTRO_NAME", "")
	tcp, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ln := sameUser(tcp, 65534)
	defer ln.Close()
	tcp.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second))
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	cmd := exec.Command("bash", "-c", `exec 3<>/dev/tcp/$1/$2 && sleep 1`, "bash", host, port)
	cmd.Dir = "/"
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	conn, err := ln.Accept()
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
}

func TestSocketOwner(t *testing.T) {
	const table = `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 0100007F:1F90 0100007F:CD88 01 00000000:00000000 00:00000000 00000000     0        0 154141 1
   1: 0100007F:CD88 0100007F:1F90 01 00000000:00000000 00:00000000 00000000  1000        0 157806 1
   2: 0100007F:CD89 0100007F:1F90 05 00000000:00000000 00:00000000 00000000     0        0 0 1
   3: 00000000000000000000000001000000:CD88 00000000000000000000000001000000:1F90 01 00000000:00000000 00:00000000 00000000  1001        0 157807 1
   4: 0000000000000000FFFF00000100007F:CD8A 0000000000000000FFFF00000100007F:1F90 01 00000000:00000000 00:00000000 00000000  1002        0 157808 1
`
	for client, want := range map[string]int{
		"127.0.0.1:52616": 1000,
		"127.0.0.1:52617": -1, // closed
		"127.0.0.1:52618": 1002,
		"127.0.0.1:1":     -1,
		"[::1]:52616":     1001,
	} {
		local := netip.MustParseAddrPort(client)
		uid, found := socketOwner(strings.NewReader(table), local, netip.AddrPortFrom(local.Addr(), 8080))
		if !found {
			uid = -1
		}
		if uid != want {
			t.Errorf("%s: %d, want %d", client, uid, want)
		}
	}
}
