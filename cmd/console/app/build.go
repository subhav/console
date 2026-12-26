package app

import (
	"encoding/json"
	"net/http"
	"runtime/debug"
)

// build is the commit this program was built from, if go build could tell.
type build struct {
	Revision string `json:"revision,omitempty"`
	Time     string `json:"time,omitempty"`
	Modified bool   `json:"modified,omitempty"`
}

func buildOf(settings []debug.BuildSetting) build {
	var b build
	for _, s := range settings {
		switch s.Key {
		case "vcs.revision":
			b.Revision = s.Value
		case "vcs.time":
			b.Time = s.Value
		case "vcs.modified":
			b.Modified = s.Value == "true"
		}
	}
	return b
}

func serveBuild(w http.ResponseWriter, _ *http.Request) {
	var b build
	if info, ok := debug.ReadBuildInfo(); ok {
		b = buildOf(info.Settings)
	}
	json.NewEncoder(w).Encode(b)
}
