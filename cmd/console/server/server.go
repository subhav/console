// Package server is the console's server (console server): it runs
// sessions (see package session), here or on another machine, each in a
// process of its own, which outlives the connections to it. Run starts one,
// or attaches to one already running, and relays it over stdin and stdout, a
// JSON message per line.
//
// The server and the app share one binary but no code: the server never
// serves HTTP or loads the client, and the app never runs a shell. The
// isolation test in cmd/console keeps it so.
package server

import (
	"encoding/json"
)

// The server's own messages are of the session protocol's form, each a
// JSON object with its type, and no more. The first on a connection to a
// session's socket says what it's for: "attach", to be a client.
// "bye", from the app, says the client is going on purpose; and "detach",
// from the client, that it is, and to leave the session running.

// message is a message of the server's own, of type t.
func message(t string) string { return `{"type":"` + t + `"}` + "\n" }

// messageType is the type of a message.
func messageType(line []byte) string {
	var head struct{ Type string }
	json.Unmarshal(line, &head)
	return head.Type
}
