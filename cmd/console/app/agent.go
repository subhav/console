package app

import "io"

// serveAgent relays a coding agent on the host, in a folder, to a page:
// the messages of the Agent Client Protocol, which only those two know
// (web/src/agent.js), and before them, "agent", or an error, which may also
// end it.
func (r *Relay) serveAgent(p page, dir string) {
	c, a, err := r.ask(map[string]any{"type": "agent", "dir": dir})
	if err != nil {
		sendError(p, err)
		return
	}
	go func() {
		defer p.Close()
		msg := a.first
		for err == nil && p.Send(msg) == nil {
			msg, err = readMessage(a.out)
		}
		io.Copy(io.Discard, a.out) // so that it isn't held up as it ends
		a.stream.Close()
		c.release()
	}()
	fromPage(p, a.stream, func([]byte) {})
	a.stream.Close()
}
