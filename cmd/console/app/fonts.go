package app

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
)

// serveFonts serves the families of the monospace fonts on this computer, as a
// page can't list them without asking the user: monoFonts has them.
func serveFonts(w http.ResponseWriter, _ *http.Request) {
	fonts := append([]string{}, monoFonts()...)
	slices.SortFunc(fonts, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(slices.Compact(fonts))
}
