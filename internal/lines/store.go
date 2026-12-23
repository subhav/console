package lines

import (
	"bytes"
	"slices"
	"unicode/utf8"
)

// Store keeps final lines compactly: their text in few buffers, and their
// spans as offsets into those with styles as numbers. With no pointers per
// line, there's little for the garbage collector to look through.
//
// They're in chunks, so that many lines grow without copying, and the first
// go (see Drop) without copying the rest.
//
// Lines are numbered from 0, from the first stored; the first Base were
// dropped.
type Store struct {
	base   int
	len    int
	chunks []*chunk
	styles []*Style // span.style-1
	index  map[Style]uint32
	last   *Style // a style looked up, and its number, as lines often share one
	lastN  uint32
}

// chunkSize is how much a chunk holds before the next is begun, as Store.Size
// counts it.
const chunkSize = 64 << 10

type chunk struct {
	first int // its first line's number
	text  []byte
	spans []span   // all its lines' spans, in order
	ends  []uint32 // where each line's spans end, in spans
}

type span struct {
	end   uint32 // where its text ends, in text
	style uint32 // 0 for plain text
}

// Len is how many lines were stored, dropped ones too.
func (s *Store) Len() int { return s.len }

// Base is how many lines, the first, were dropped.
func (s *Store) Base() int { return s.base }

// Size is about how much memory the lines kept take, in bytes.
func (s *Store) Size() int {
	n := 0
	for _, c := range s.chunks {
		n += c.size()
	}
	return n
}

func (c *chunk) size() int { return len(c.text) + 8*len(c.spans) + 4*len(c.ends) }

// line is where line i, which must be kept, is: its chunk, its spans there,
// and where its text starts.
func (s *Store) line(i int) (c *chunk, spans []span, start int) {
	n, found := slices.BinarySearchFunc(s.chunks, i, func(c *chunk, i int) int { return c.first - i })
	if !found {
		n--
	}
	c = s.chunks[n]
	first := 0
	if k := i - c.first; k > 0 {
		first = int(c.ends[k-1])
	}
	if first > 0 {
		start = int(c.spans[first-1].end)
	}
	return c, c.spans[first:c.ends[i-c.first]], start
}

// Line is line i, which must be kept.
func (s *Store) Line(i int) Line {
	c, spans, start := s.line(i)
	out := make(Line, 0, len(spans)) // not nil: an empty line is [] in JSON
	for _, sp := range spans {
		var style *Style
		if sp.style > 0 {
			style = s.styles[sp.style-1]
		}
		out = append(out, Span{string(c.text[start:sp.end]), style})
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
	c, spans, start := s.line(i)
	if len(spans) == 0 {
		return nil
	}
	return c.text[start:spans[len(spans)-1].end]
}

// Drop forgets the first n lines kept. The memory goes of those whose whole
// chunk does.
func (s *Store) Drop(n int) {
	s.base = min(s.base+max(n, 0), s.len)
	gone := 0
	for gone < len(s.chunks) && s.chunks[gone].first+len(s.chunks[gone].ends) <= s.base {
		gone++
	}
	s.chunks = slices.Delete(s.chunks, 0, gone)
}

// add stores a line still being rendered.
func (s *Store) add(l cells) {
	var c *chunk
	if n := len(s.chunks); n > 0 {
		c = s.chunks[n-1]
	}
	if c == nil || c.size() >= chunkSize {
		if c != nil {
			// It's done with: no more than it takes.
			c.text, c.spans, c.ends = bytes.Clone(c.text), slices.Clone(c.spans), slices.Clone(c.ends)
		}
		c = &chunk{first: s.len}
		s.chunks = append(s.chunks, c)
	}
	for k := range l.chars {
		c.text = utf8.AppendRune(c.text, l.chars[k])
		if k+1 == len(l.chars) || !sameStyle(l.styles[k+1], l.styles[k]) {
			c.spans = append(c.spans, span{uint32(len(c.text)), s.number(l.styles[k])})
		}
	}
	c.ends = append(c.ends, uint32(len(c.spans)))
	s.len++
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
