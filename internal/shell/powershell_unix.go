//go:build unix

package shell

// modeOf: .NET keeps the terminal from echoing or editing lines while PowerShell
// runs, though nothing reads it, unless PowerShell asks for something
// (Read-Host).
func (p *powershellDriver) modeOf(m Mode) Mode {
	if !m.Canonical && !p.s.beingRead() && len(sessionPIDs(p.s.process.Pid)) == 1 {
		m.Echo, m.Canonical = true, true
	}
	return m
}
