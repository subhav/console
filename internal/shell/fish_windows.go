package shell

// fishLoad is the command that loads server.fish, from its path, quoted: as an argument
// it's too long for a posix. It isn't sourced, as "exit" would then end only that.
func fishLoad(path string) string { return "read -lz __rc_script <" + path + "; eval $__rc_script" }
