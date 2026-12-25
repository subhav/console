package lines

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
)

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

// intern is a pointer to s, shared with other text in the same style, or nil
// if it's plain.
func (r *Renderer) intern(s Style) *Style {
	if s == (Style{}) {
		return nil
	}
	if p := r.styles[s]; p != nil {
		return p
	}
	if r.styles == nil || len(r.styles) > 1000 {
		r.styles = map[Style]*Style{}
	}
	p := new(s) // not &s, which would make every call allocate it
	r.styles[s] = p
	return p
}

// sgr sets the style as a Select Graphic Rendition sequence says.
func (r *Renderer) sgr(params []byte) {
	s := r.style.orPlain()
	nums := make([]int, 0, 16)
	for param := range bytes.SplitSeq(params, []byte(";")) {
		if bytes.IndexByte(param, ':') < 0 {
			nums = append(nums, number(param))
			continue
		}
		// One with parts of its own, as 4:3 (a curly underline) and
		// 38:2::255:0:0, is apart from those before and after it.
		s.set(nums)
		nums = nums[:0]
		var parts []int
		for part := range bytes.SplitSeq(param, []byte(":")) {
			parts = append(parts, number(part))
		}
		s.setParts(parts)
	}
	s.set(nums)
	r.style = r.intern(s)
}

// number is a parameter's number, or 0 if it's empty.
func number(param []byte) int {
	n, _ := strconv.Atoi(string(param))
	return n
}

// setParts applies one parameter given in parts.
func (s *Style) setParts(parts []int) {
	switch parts[0] {
	case 4:
		s.Underline = parts[1] != 0
	case 38, 48:
		if parts[1] == 2 && len(parts) > 5 {
			parts = slices.Delete(parts, 2, 3) // the color space
		}
		s.set(parts)
	}
}

// set applies parameters.
func (s *Style) set(params []int) {
	at := func(i int) int {
		if i < len(params) {
			return params[i]
		}
		return 0
	}
	for i := 0; i < len(params); i++ {
		switch p := params[i]; {
		case p == 0:
			*s = Style{Link: s.Link} // a link isn't a style
		case p == 1:
			s.Bold = true
		case p == 2:
			s.Dim = true
		case p == 3:
			s.Italic = true
		case p == 4 || p == 21: // 21 is double
			s.Underline = true
		case p == 7:
			s.Inverse = true
		case p == 9:
			s.Strike = true
		case p == 22:
			s.Bold, s.Dim = false, false
		case p == 23:
			s.Italic = false
		case p == 24:
			s.Underline = false
		case p == 27:
			s.Inverse = false
		case p == 29:
			s.Strike = false
		case p >= 30 && p <= 37:
			s.Fg = strconv.Itoa(p - 30)
		case p >= 90 && p <= 97:
			s.Fg = strconv.Itoa(p - 90 + 8)
		case p == 39:
			s.Fg = ""
		case p >= 40 && p <= 47:
			s.Bg = strconv.Itoa(p - 40)
		case p >= 100 && p <= 107:
			s.Bg = strconv.Itoa(p - 100 + 8)
		case p == 49:
			s.Bg = ""
		case p == 38 || p == 48 || p == 58: // 58 is the underline's, which isn't shown
			color := ""
			switch at(i + 1) {
			case 5:
				color = strconv.Itoa(min(255, at(i+2)))
				i += 2
			case 2:
				color = fmt.Sprintf("#%02x%02x%02x", min(255, at(i+2)), min(255, at(i+3)), min(255, at(i+4)))
				i += 4
			}
			if color != "" && p == 38 {
				s.Fg = color
			} else if color != "" && p == 48 {
				s.Bg = color
			}
		}
	}
}
