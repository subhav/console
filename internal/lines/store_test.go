package lines

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
)

var bold = &Style{Bold: true}

// styled is text in one style.
func styled(text string, style *Style) (l liveLine) {
	for _, ch := range text {
		l = append(l, char{ch, style})
	}
	return l
}

func TestStore(t *testing.T) {
	var s Store
	s.add(append(styled("é", nil), styled("b", bold)...))
	s.add(nil)
	s.add(styled("c", bold))
	s.add(styled("d", nil))
	want := []Line{{{"é", nil}, {"b", bold}}, {}, {{"c", bold}}, {{"d", nil}}}
	if got := s.Lines(0, 4); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if got := string(s.Text(0)); got != "éb" {
		t.Errorf("text %q", got)
	}
	s.Drop(2)
	if s.Base() != 2 || s.Len() != 4 {
		t.Errorf("base %d, len %d", s.Base(), s.Len())
	}
	s.add(styled("e", nil))
	if got := s.Lines(2, 5); !reflect.DeepEqual(got, append(slices.Clone(want[2:]), Line{{"e", nil}})) {
		t.Errorf("after dropping, and more: %v", got)
	}
}

// Lines are found whichever chunk they're in, and dropped with theirs.
func TestStoreChunks(t *testing.T) {
	var s Store
	const n = 50_000
	for i := range n {
		s.add(append(styled("line ", nil), styled(fmt.Sprint(i), bold)...))
	}
	if len(s.chunks) < 10 {
		t.Fatalf("%d chunks", len(s.chunks))
	}
	all := s.Size()
	for _, from := range []int{0, 1, n / 2, n - 1} {
		s.Drop(from - s.Base())
		for _, i := range []int{from, (from + n) / 2, n - 1} {
			if got, want := s.Line(i).Text(), fmt.Sprintf("line %d", i); got != want || string(s.Text(i)) != want {
				t.Fatalf("line %d is %q", i, got)
			}
		}
		if got, most := s.Size(), all*(n-from)/n+2*chunkSize; got > most {
			t.Errorf("%d bytes from line %d on, more than %d", got, from, most)
		}
	}
	s.Drop(n)
	if s.Base() != n || s.Len() != n || s.Size() != 0 {
		t.Errorf("base %d, len %d, size %d", s.Base(), s.Len(), s.Size())
	}
}
