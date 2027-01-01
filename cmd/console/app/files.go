// The host's files that links name, for pages to have opened there, or to show.

package app

import (
	"encoding/json"
	"io"
	"net/http"
)

// serveRead serves the file on a host that a file:// link names (?uri=).
func (h *hosts) serveRead(w http.ResponseWriter, req *http.Request) {
	h.serveFile(w, req, map[string]any{"type": "read", "uri": req.URL.Query().Get("uri")})
}

// serveOpen has a host open a file in an application there, as host.Link says. If
// it's a program, it answers with that, for the page to ask the user.
func (h *hosts) serveOpen(w http.ResponseWriter, req *http.Request) {
	var link map[string]any
	if err := json.Unmarshal([]byte(body(req)), &link); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	link["type"] = "open"
	h.serveFile(w, req, link)
}

// serveConversations serves the conversations with agents that a host finds in
// a folder (?dir=), or those with something in them (&look=): see host.Conversations.
func (h *hosts) serveConversations(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	h.serveFile(w, req, map[string]any{"type": "conversations", "dir": q.Get("dir"), "look": q.Get("look")})
}

// serveFoldersIn serves the folders on a host that a path being typed (?path=)
// may go on to, from a folder (&dir=), for what has no shell there to ask.
func (h *hosts) serveFoldersIn(w http.ResponseWriter, req *http.Request) {
	q := req.URL.Query()
	h.serveFile(w, req, map[string]any{"type": "folders", "dir": q.Get("dir"), "path": q.Get("path")})
}

// serveFile serves what a host answers of files: a file, of the kind it says,
// or if there's none, the answer.
func (h *hosts) serveFile(w http.ResponseWriter, req *http.Request, ask map[string]any) {
	r, err := h.relay(req.URL.Query().Get("host"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	// Only while there's a connection, as for ports: what's lost is the tab's to
	// get back, which may ask for a password.
	c := r.connected()
	if c == nil {
		http.Error(w, errLost.Error(), http.StatusBadGateway)
		return
	}
	s, err := c.openWhile(req.Context(), ask)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer func() {
		s.end()
		c.release()
	}()
	var is struct{ Type, Kind, Message string }
	if json.Unmarshal(s.first, &is); is.Type != ask["type"] {
		http.Error(w, is.Message, http.StatusNotFound)
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if is.Kind == "" {
		w.Header().Set("Content-Type", "application/json")
		w.Write(s.first)
		return
	}
	w.Header().Set("Content-Type", is.Kind)
	io.Copy(w, s.out)
}
