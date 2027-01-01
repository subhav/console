package shell

// Kinds are the shells there's a driver for: PowerShell, and Windows PowerShell,
// 5.1, which Windows comes with.
var Kinds = []string{"pwsh", "powershell"}

func newDriver(_ string, s *Shell) driver { return &powershellDriver{baseDriver{s}} }
