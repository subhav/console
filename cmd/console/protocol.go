package main

// Messages exchanged over the session WebSocket, as JSON.
// Keep in sync with web/src/protocol.d.ts.

// Request is a client → server message. Type selects which fields are used.
type Request struct {
	Type    string `json:"type"` // "run" | "cancel"
	ID      int    `json:"id"`
	Command string `json:"command,omitempty"`
}

// Update is a server → client message. Type selects which fields are used.
type Update struct {
	Type    string `json:"type"` // "hello" | "started" | "output" | "exit" | "error"
	ID      int    `json:"id,omitempty"`
	Shell   string `json:"shell,omitempty"`
	Dir     string `json:"dir,omitempty"`
	Stream  string `json:"stream,omitempty"` // "stdout" | "stderr"
	Data    string `json:"data,omitempty"`
	Code    *int   `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}
