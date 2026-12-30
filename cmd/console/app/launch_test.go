package app

import (
	"encoding/json"
	"os"
	"testing"
)

// examples are those of the page's own tests, for it and the app to be the same.
func examples(t *testing.T, name string, into any) {
	t.Helper()
	data, err := os.ReadFile("../../../web/test/shared/" + name)
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestLaunch(t *testing.T) {
	var all []struct {
		Query  string
		Launch launch
	}
	examples(t, "launch.json", &all)
	for _, e := range all {
		if got := e.Launch.query().Encode(); got != e.Query {
			t.Errorf("%+v: %s, want %s", e.Launch, got, e.Query)
		}
		if got := parsePlace(e.Query); got != e.Launch.Place {
			t.Errorf("%s: at %+v, want %+v", e.Query, got, e.Launch.Place)
		}
	}
}

func TestLaunchAt(t *testing.T) {
	first := launch{Token: "t", Place: place{To: "devbox"}}
	if got := first.withPlace(place{}); got != first {
		t.Errorf("nowhere else: %+v", got)
	}
	for _, p := range []place{{Host: ".", Dir: "/a b"}, {To: "devbox", Session: "x"}} {
		if got := first.withPlace(p); got != (launch{Token: "t", Place: p}) {
			t.Errorf("at %+v: %+v", p, got)
		}
	}
}
