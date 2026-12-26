// Package web holds the client, served as-is: there is no build step for our
// own code. Third-party modules are pre-bundled into vendor/ by `npm run vendor`
// and committed, so `go build` alone produces a working binary.
package web

import "embed"

//go:embed index.html phone.html static src vendor
var FS embed.FS
