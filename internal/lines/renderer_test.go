package lines

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/raggedy/console/internal/vt"
)

// feed renders p as the session does: parsed by sc, which carries on from
// the last write.
func feed(r *Renderer, sc *vt.Scanner, p []byte) {
	for len(p) > 0 {
		n, found := sc.Next(p)
		r.Render(found, p[:n], &sc.Seq)
		p = p[n:]
	}
}

// write renders p, which ends with whole sequences.
func (r *Renderer) write(p []byte) { feed(r, new(vt.Scanner), p) }

// render is all of input's lines.
func render(input string) []Line {
	r := NewRenderer(1 << 30)
	r.write([]byte(input))
	return append(final(r), r.Live()...)
}

// final is r's final lines, those kept.
func final(r *Renderer) []Line {
	f := r.Final()
	return f.Lines(f.Base(), f.Len())
}

func TestFixtures(t *testing.T) {
	data, err := os.ReadFile("testdata/render.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixtures []struct {
		Name, Input string
		Lines       []Line
	}
	if err := json.Unmarshal(data, &fixtures); err != nil {
		t.Fatal(err)
	}
	for _, f := range fixtures {
		if got := render(f.Input); !reflect.DeepEqual(got, f.Lines) {
			want, _ := json.Marshal(f.Lines)
			have, _ := json.Marshal(got)
			t.Errorf("%s:\n got %s\nwant %s", f.Name, have, want)
		}
	}
}

func BenchmarkWrite(b *testing.B) {
	line := []byte("some output line \x1b[32mok\x1b[0m\r\n")
	r, sc := NewRenderer(24), new(vt.Scanner)
	b.SetBytes(int64(len(line)))
	for i := 0; i < b.N; i++ {
		feed(r, sc, line)
		if i%100 == 0 {
			r.Final().Drop(100)
		}
	}
}
