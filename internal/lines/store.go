package lines

import "unicode/utf8"

// Store keeps final lines compactly: their text in one buffer, and their
// spans as offsets into it with styles as numbers. With no pointers per
// line, a million lines take a few allocations, and nothing the garbage
// collector has to look through.
//
// Lines are numbered from 0, from the first stored; the first Base were
// dropped (see Drop).
type Store struct {
	base   int
	text   []byte
	spans  []span   // all the lines' spans, in order
	ends   []uint32 // where each line's spans end, in spans
	styles []*Style // span.style-1
	index  map[Style]uint32
	last   *Style // a style looked up, and its number, as lines often share one
	lastN  uint32
}

type span struct {
	end   uint32 // where its text ends, in text
	style uint32 // 0 for plain text
}

// Len is how many lines were stored, dropped ones too.
func (s *Store) Len() int { return s.base + len(s.ends) }

// Base is how many lines, the first, were dropped.
func (s *Store) Base() int { return s.base }

// Size is about how much memory the lines kept take, in bytes.
func (s *Store) Size() int { return len(s.text) + 8*len(s.spans) + 4*len(s.ends) }

// Line is line i, which must be kept.
func (s *Store) Line(i int) Line {
	first, last := s.spanRange(i - s.base)
	out := make(Line, 0, last-first) // not nil: an empty line is [] in JSON
	start := s.textStart(first)
	for _, sp := range s.spans[first:last] {
		var style *Style
		if sp.style > 0 {
			style = s.styles[sp.style-1]
		}
		out = append(out, Span{string(s.text[start:sp.end]), style})
		start = int(sp.end)
	}
	return out
}

// Lines is lines from to to, which must be kept.
func (s *Store) Lines(from, to int) []Line {
	out := make([]Line, 0, to-from)
	for i := from; i < to; i++ {
		out = append(out, s.Line(i))
	}
	return out
}

// Text is line i's text, without its styles; it's the store's own, not to
// be changed.
func (s *Store) Text(i int) []byte {
	first, last := s.spanRange(i - s.base)
	if first == last {
		return nil
	}
	return s.text[s.textStart(first):s.spans[last-1].end]
}

// Drop forgets the first n lines kept.
func (s *Store) Drop(n int) {
	n = min(n, len(s.ends))
	if n <= 0 {
		return
	}
	spans := s.ends[n-1]
	text := s.textStart(int(spans))
	// Copied, so the memory of those dropped goes.
	kept := make([]span, len(s.spans)-int(spans))
	for k, sp := range s.spans[spans:] {
		kept[k] = span{sp.end - uint32(text), sp.style}
	}
	ends := make([]uint32, len(s.ends)-n)
	for k, e := range s.ends[n:] {
		ends[k] = e - spans
	}
	s.text = append([]byte(nil), s.text[text:]...)
	s.spans, s.ends = kept, ends
	s.base += n
}

// spanRange is where line k of those kept has its spans.
func (s *Store) spanRange(k int) (first, last int) {
	if k > 0 {
		first = int(s.ends[k-1])
	}
	return first, int(s.ends[k])
}

// textStart is where span k's text starts.
func (s *Store) textStart(k int) int {
	if k == 0 {
		return 0
	}
	return int(s.spans[k-1].end)
}

// add stores a line still being rendered.
func (s *Store) add(l cells) {
	for k := range l.chars {
		s.text = utf8.AppendRune(s.text, l.chars[k])
		if k+1 == len(l.chars) || !sameStyle(l.styles[k+1], l.styles[k]) {
			s.spans = append(s.spans, span{uint32(len(s.text)), s.number(l.styles[k])})
		}
	}
	s.ends = append(s.ends, uint32(len(s.spans)))
}

// number is style's number, 0 for plain text.
func (s *Store) number(style *Style) uint32 {
	if style == nil {
		return 0
	}
	if style == s.last {
		return s.lastN
	}
	n := s.index[*style]
	if n == 0 {
		if s.index == nil {
			s.index = map[Style]uint32{}
		}
		s.styles = append(s.styles, style)
		n = uint32(len(s.styles))
		s.index[*style] = n
	}
	s.last, s.lastN = style, n
	return n
}
