package shell

// fishLoad is the command that loads server.fish, from its path, quoted: as an argument
// it's too long for a posix. It isn't sourced, as "exit" would then end only that.
func fishLoad(path string) string { return "read -lz __rc_script <" + path + "; eval $__rc_script" }

// interruptFish interrupts fish itself, by ^C, as it has the terminal.
func (f *fishDriver) interruptFish() { f.s.terminal.interrupt() }

// externalModes is for one that a config ran again, whose line editor's modes were
// saved: they're left.
func (f *fishDriver) externalModes() {}
