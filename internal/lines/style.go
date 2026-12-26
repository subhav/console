package lines

// Style is how text is shown. A color is one of the 256 by number ("1"), or
// "#rrggbb"; "" is the default.
type Style struct {
	Fg        string `json:"fg,omitempty"`
	Bg        string `json:"bg,omitempty"`
	Bold      bool   `json:"bold,omitempty"`
	Dim       bool   `json:"dim,omitempty"`
	Italic    bool   `json:"italic,omitempty"`
	Underline bool   `json:"underline,omitempty"`
	Inverse   bool   `json:"inverse,omitempty"`
	Strike    bool   `json:"strike,omitempty"`
	Link      string `json:"link,omitempty"` // a hyperlink's URI (OSC 8)
	// Not a style: of a line's last character, that the line is longer than
	// maxCol, and goes on in the next.
	Continues bool `json:"continues,omitempty"`
}

// orPlain is a copy of s, to make another style of.
func (s *Style) orPlain() Style {
	if s == nil {
		return Style{}
	}
	return *s
}
