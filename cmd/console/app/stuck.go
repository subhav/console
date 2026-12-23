//go:build !nowails && (windows || (purego && (linux || darwin)))

package app

import (
	"log"
	"runtime"
	"time"
)

// watchThread logs what every goroutine is doing, once, if the windows'
// thread stops taking work for as long as limit: stuck, its windows don't
// respond, and once the user ends the app, nothing else says why. invoke has
// the thread run a function, and doesn't wait. It looks now and then, until
// stop.
func watchThread(invoke func(func()), every, limit time.Duration, stop <-chan struct{}) {
	for {
		asked := time.Now()
		answered := make(chan struct{})
		// Its own goroutine, in case that waits after all.
		go invoke(func() { close(answered) })
		select {
		case <-answered:
		case <-stop:
			return
		case <-time.After(limit):
			stacks := make([]byte, 256<<10)
			stacks = stacks[:runtime.Stack(stacks, true)]
			log.Printf("the window hasn't responded for %v:\n%s", limit, stacks)
			select {
			case <-answered:
				log.Printf("the window responds again, after %v", time.Since(asked).Round(time.Millisecond))
			case <-stop:
				return
			}
		}
		select {
		case <-stop:
			return
		case <-time.After(every):
		}
	}
}
