package app

import (
	"slices"
	"testing"
)

func TestParseFonts(t *testing.T) {
	list := "TrueType:JetBrains Mono\nType 1:Courier 10 Pitch\nCFF:Nimbus Mono PS\nPCF:Fixed\nTrueType:\n"
	if got, want := parseFonts(list), []string{"JetBrains Mono", "Nimbus Mono PS"}; !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}
