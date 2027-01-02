//go:build unix

package shell

import (
	"github.com/raggedy/console/internal/process"
	"github.com/raggedy/console/internal/terminal"
)

// modeOf: .NET keeps the terminal from echoing or editing lines while PowerShell
// runs, though nothing reads it, unless PowerShell asks for something
// (Read-Host).
func (p *powershellDriver) modeOf(m Mode, at terminal.State) Mode {
	if !at.Lines && !at.Reading && len(process.InSession(p.s.process.Pid)) == 1 {
		m.Echo, m.Canonical = true, true
	}
	return m
}
