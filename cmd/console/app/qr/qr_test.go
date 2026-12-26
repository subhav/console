package qr

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
)

func (c Code) String() string {
	var b strings.Builder
	for _, row := range c {
		for _, dark := range row {
			b.WriteString(map[bool]string{true: "##", false: "  "}[dark])
		}
		b.WriteString("\n")
	}
	return b.String()
}

// These were read back by another program (jsQR), as was text of every length
// up to the longest: a change to one is to be read back again.
func TestEncode(t *testing.T) {
	const link = "https://devbox.example.ts.net/#pair=ABCDEFGHJK"
	for _, tc := range []struct {
		text string
		size int
		sum  string
	}{
		{link[:1], 21, "af20d8ffb6ed"},
		{link, 33, "97caaa189c58"},
		{strings.Repeat(link, 3)[:120], 45, "839cc22fc3a6"}, // with its version in it
		{strings.Repeat(link, 5)[:213], 57, "98bff3dd9c60"},
	} {
		c, err := Encode(tc.text)
		if err != nil {
			t.Fatal(err)
		}
		if sum := fmt.Sprintf("%x", sha256.Sum256([]byte(c.String())))[:12]; len(c) != tc.size || sum != tc.sum {
			t.Errorf("%d bytes: %d modules a side, %s, not %d, %s\n%v", len(tc.text), len(c), sum, tc.size, tc.sum, c)
		}
	}
	if _, err := Encode(strings.Repeat("a", 214)); err != ErrTooLong {
		t.Errorf("too long: %v", err)
	}
}

// The example in the standard's annex on error correction, "01234567".
func TestCorrect(t *testing.T) {
	data := []byte{0x10, 0x20, 0x0c, 0x56, 0x61, 0x80, 0xec, 0x11, 0xec, 0x11, 0xec, 0x11, 0xec, 0x11, 0xec, 0x11}
	want := []byte{0xa5, 0x24, 0xd4, 0xc1, 0xed, 0x36, 0xc7, 0x87, 0x2c, 0x55}
	if got := correct(data, 10); string(got) != string(want) {
		t.Errorf("% x, want % x", got, want)
	}
}
