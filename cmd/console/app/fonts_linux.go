package app

import (
	"log"
	"os/exec"
	"strings"
)

// monoFonts are Fontconfig's, of those with English: some of the others are of
// one width as they have only pictures.
func monoFonts() []string {
	out, err := exec.Command("fc-list", "-f", "%{fontformat}:%{family[0]}\n", ":spacing=mono:lang=en").Output()
	if err != nil {
		log.Println("listing the fonts:", err)
	}
	return parseFonts(string(out))
}

// parseFonts leaves out those of formats that browsers don't draw, such as X's.
func parseFonts(list string) []string {
	var fonts []string
	for line := range strings.Lines(list) {
		format, family, _ := strings.Cut(strings.TrimSpace(line), ":")
		if (format == "TrueType" || format == "CFF") && family != "" {
			fonts = append(fonts, family)
		}
	}
	return fonts
}
