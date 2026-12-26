package app

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"io"
	"log"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
)

// sameUser is ln, but only for connections from this user's programs. Other
// users of the machine can connect to a loopback port too, and may have the
// token: it's on the command line of the browser that opens a window, which
// ps shows them. Those of others, users by their ids, may connect as well.
func sameUser(ln net.Listener, others ...int) net.Listener {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		// Windows' browsers connect through WSL, as root or as no one here;
		// and it's one person's machine.
		return ln
	}
	if _, err := os.Stat("/proc/net/tcp"); err != nil {
		return ln
	}
	return sameUserListener{ln, append(others, os.Getuid())}
}

type sameUserListener struct {
	net.Listener
	users []int
}

func (l sameUserListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		client, server := addrPort(conn.RemoteAddr()), addrPort(conn.LocalAddr())
		// From elsewhere, if -addr says to listen for that, it's no user here.
		if !client.Addr().IsLoopback() || slices.Contains(l.users, userOf(client, server)) {
			return conn, nil
		}
		log.Print("refused a connection from another user of this machine")
		conn.Close()
	}
}

func addrPort(addr net.Addr) netip.AddrPort {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok {
		return netip.AddrPort{}
	}
	ap := tcp.AddrPort()
	return netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())
}

// userOf is the user whose socket the client's end of a connection on this
// machine is, or -1. One that's closed already, whose data can still be read, is
// no one's: Linux no longer knows whose it was.
func userOf(client, server netip.AddrPort) int {
	// Twice: Linux may skip one as others come and go while it lists them.
	for range 2 {
		for _, table := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
			f, err := os.Open(table)
			if err != nil {
				continue // no IPv6, say
			}
			uid, found := socketOwner(f, client, server)
			f.Close()
			if found {
				return uid
			}
		}
	}
	return -1
}

// socketOwner is the user whose socket connects local to remote, if table, as
// /proc/net/tcp is, has it open.
func socketOwner(table io.Reader, local, remote netip.AddrPort) (uid int, found bool) {
	lines := bufio.NewScanner(table)
	for lines.Scan() {
		// sl local remote st tx:rx tr:when retrnsmt uid timeout inode ...
		f := strings.Fields(lines.Text())
		if len(f) < 10 || parseAddr(f[1]) != local || parseAddr(f[2]) != remote {
			continue
		}
		uid, err := strconv.Atoi(f[7])
		// A closed socket has no inode, and says it's root's.
		return uid, err == nil && f[9] != "0"
	}
	return 0, false
}

// parseAddr parses an address in /proc/net/tcp: 0100007F:1F90 is
// 127.0.0.1:8080, in 32-bit words of the machine's byte order.
func parseAddr(s string) netip.AddrPort {
	host, port, _ := strings.Cut(s, ":")
	b, err := hex.DecodeString(host)
	if err != nil || len(b)%4 != 0 {
		return netip.AddrPort{}
	}
	for i := 0; i < len(b); i += 4 {
		binary.NativeEndian.PutUint32(b[i:], binary.BigEndian.Uint32(b[i:]))
	}
	ip, _ := netip.AddrFromSlice(b)
	p, err := strconv.ParseUint(port, 16, 16)
	if err != nil {
		return netip.AddrPort{}
	}
	return netip.AddrPortFrom(ip.Unmap(), uint16(p))
}
