package app

import (
	"io"
	"log"
	"net/http"

	"github.com/coder/websocket"
)

// serveAgent relays a coding agent on the host, in ?dir=, to a page's
// WebSocket: the messages of the Agent Client Protocol, which only those two
// know (web/src/agent.js), and before them, "agent", or an error, which
// may also end it.
func (r *Relay) serveAgent(w http.ResponseWriter, req *http.Request) {
	conn, err := websocket.Accept(w, req, &websocket.AcceptOptions{OriginPatterns: nativeOrigins})
	if err != nil {
		log.Println(err)
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(4 << 20) // a question may have a command's output in it
	ctx := req.Context()
	c, a, err := r.ask(map[string]any{"type": "agent", "dir": req.URL.Query().Get("dir")})
	if err != nil {
		conn.Write(ctx, websocket.MessageText, errorMessage(err))
		conn.Close(websocket.StatusInternalError, "")
		return
	}
	go func() {
		defer conn.Close(websocket.StatusNormalClosure, "")
		msg := a.first
		for err == nil && conn.Write(ctx, websocket.MessageText, msg) == nil {
			msg, err = readMessage(a.out)
		}
		io.Copy(io.Discard, a.out) // so that it isn't held up as it ends
		a.stream.Close()
		c.release()
	}()
	fromPage(ctx, conn, a.stream)
	a.stream.Close()
}
