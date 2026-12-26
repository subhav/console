//go:build purego && !nowails

package app

import (
	"log"
	"sync"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var loadAppKit = sync.OnceFunc(func() {
	if _, err := purego.Dlopen("/System/Library/Frameworks/AppKit.framework/AppKit", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		log.Printf("AppKit: %v", err)
	}
})

// class is one of AppKit's, or Foundation's. Wails loads them only once its
// app runs, and what's asked of a class that isn't there is just nil.
func class(name string) objc.ID {
	loadAppKit()
	return objc.ID(objc.GetClass(name))
}

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func nsString(s string) objc.ID { return class("NSString").Send(sel("stringWithUTF8String:"), s) }
