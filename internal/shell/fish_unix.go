//go:build unix

package shell

// fishLoad is the command that loads server.fish.
func fishLoad(string) string { return fishScript }
