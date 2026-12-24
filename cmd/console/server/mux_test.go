package server

import (
	"net"
	"testing"
)

func TestListening(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:0", "[::1]:0", ":0"} {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			t.Logf("%s: %v", addr, err) // no IPv6
			continue
		}
		port := ln.Addr().(*net.TCPAddr).Port
		if !listening(port) {
			t.Errorf("%s isn't", addr)
		}
		if conn, err := dialHere(port); err != nil {
			t.Errorf("%s: %v", addr, err)
		} else {
			conn.Close()
		}
		ln.Close()
		if listening(port) {
			t.Errorf("%s is, though it's closed", addr)
		}
	}
}
