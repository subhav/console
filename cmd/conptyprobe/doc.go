// Command conptyprobe finds out what Windows' terminal, ConPTY, makes of the
// commands a console would run there: it runs some, in PowerShell 5.1 and 7 and
// in cmd, each in Windows' own ConPTY and in the newer one that can come with an
// app, and writes down all that arrives. See run.sh, and notes/windows-shells.md.
package main
