//go:build purego && !nowails

package app

import (
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

func TestHasGlass(t *testing.T) {
	for version, want := range map[string]bool{"12.7.6": false, "15.5": false, "16.0": false, "26.0": true, "27.1": true, "": false} {
		if got := hasGlass(version); got != want {
			t.Errorf("%q: %v", version, got)
		}
	}
}

// What useSystemLook asks isn't public, so a new WebKit may not have it.
func TestSystemLook(t *testing.T) {
	if _, err := purego.Dlopen("/System/Library/Frameworks/WebKit.framework/WebKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		t.Fatal(err)
	}
	if !objc.Send[bool](class("WKWebView"), sel("instancesRespondToSelector:"), sel("_setUseSystemAppearance:")) {
		t.Error("the web view has no such setting: the page draws its own glass")
	}
}
