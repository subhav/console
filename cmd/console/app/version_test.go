package app

import (
	"os"
	"regexp"
	"testing"
)

// The page's side of Wails' streams (web/vendor-src/wails.js) is of the same
// version as the app's.
func TestWailsVersion(t *testing.T) {
	find := func(file, pattern string) string {
		data, err := os.ReadFile("../../../" + file)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(pattern).FindSubmatch(data)
		if m == nil {
			t.Fatalf("no Wails in %s", file)
		}
		return string(m[1])
	}
	app, page := find("go.mod", `wailsapp/wails/v3 v(\S+)`), find("web/package.json", `"@wailsio/runtime": "(.+)"`)
	if app != page {
		t.Errorf("the app's is %s, and the page's %s: change web/package.json, and npm run vendor", app, page)
	}
}
