package app

import (
	"context"
	"fmt"

	"github.com/coder/websocket"
)

// A page is a connection to one, for one session: a message at a time, each
// way. It's a socket, or for a page of the app's own windows, in this
// process, one of Wails' streams (application.StreamConn), as it is.
//
// Receive fails with errLost once the connection is lost, though the page may
// still be there, and connect again; and otherwise once the page closes it, or
// goes: is closed, or reloaded.
type page interface {
	Receive() ([]byte, error)
	Send([]byte) error
	Close() error
}

// A socket is a WebSocket, of a page in a browser. It can be lost as when the
// computer sleeps: Chromium closes them all, even those on this machine.
type socket struct {
	conn *websocket.Conn
	ctx  context.Context
}

func (s socket) Receive() ([]byte, error) {
	_, msg, err := s.conn.Read(s.ctx)
	if err != nil && websocket.CloseStatus(err) == -1 {
		return nil, fmt.Errorf("%w: %w", errLost, err)
	}
	return msg, err
}

func (s socket) Send(msg []byte) error {
	return s.conn.Write(s.ctx, websocket.MessageText, msg)
}

func (s socket) Close() error { return s.conn.Close(websocket.StatusNormalClosure, "") }
