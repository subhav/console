//go:build unix

package shell

// Kinds are the shells there's a driver for, but for sh, which every system has
// and is only for those with none of these.
var Kinds = []string{"bash", "zsh", "fish", "osh", "ysh", "pwsh"}

// newDriver is the driver for a shell, by its Kind: bash's, for one that
// isn't known.
func newDriver(kind string, s *Shell) driver {
	base := baseDriver{s}
	lines := lineDriver{base, ansiCQuote, map[int]word{}}
	switch kind {
	case "zsh":
		return &zshDriver{lines}
	case "fish":
		return &fishDriver{baseDriver: base}
	case "osh", "ysh":
		return &oilsDriver{baseDriver: base, kind: kind}
	case "pwsh":
		return &powershellDriver{base}
	case "sh":
		lines.quote = shellWord
		return &shDriver{lineDriver: lines}
	}
	return &bashDriver{lines}
}
