package app

import (
	"os/exec"
	"strings"
)

// shellQuote quotes s for a POSIX shell, or fish: ssh runs a command line
// in the user's shell there.
func shellQuote(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_@%+=:,./-") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// sshCommand runs the console that's installed on c.SSH.
func sshCommand(c Config) *remote {
	console := c.SSHConsole
	if console == "" {
		console = "console"
	}
	return &remote{run: func(args ...string) *exec.Cmd {
		command := shellQuote(console)
		for _, arg := range args {
			command += " " + shellQuote(arg)
		}
		return exec.Command("ssh", c.SSH, command)
	}}
}
