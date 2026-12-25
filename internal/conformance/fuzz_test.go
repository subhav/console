package conformance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/raggedy/console/internal/lines"
	"github.com/raggedy/console/internal/vt"
)

// seed starts f from Ghostty's inputs for fuzzing its parsers, raw bytes. They're
// each split in two, as output comes in writes that end anywhere.
func seed(f *testing.F) {
	inputs, _ := filepath.Glob("testdata/ghostty/*-*")
	if len(inputs) == 0 {
		f.Fatal("no inputs")
	}
	for _, input := range inputs {
		in, err := os.ReadFile(input)
		if err != nil {
			f.Fatal(err)
		}
		f.Add(in[:len(in)/2], in[len(in)/2:])
	}
}

// Whatever it's given, the scanner finds the same however that's split, and
// each byte is in one thing found.
func FuzzScanner(f *testing.F) {
	seed(f)
	f.Fuzz(func(t *testing.T, a, b []byte) {
		scan := func(writes ...[]byte) string {
			var sc vt.Scanner
			var e events
			for _, w := range writes {
				parse(&sc, w, func(f vt.Found, p []byte) {
					if len(p) == 0 {
						t.Fatal("found nothing, which would be forever")
					}
					e.add(f, p, &sc.Seq)
				})
			}
			return e.String()
		}
		if whole, split := scan(append(a[:len(a):len(a)], b...)), scan(a, b); whole != split {
			t.Errorf("whole %q\nsplit %q", whole, split)
		}
	})
}

// As the scanner, the renderer has the same lines. No sequence makes more
// than a few thousand cells, or lines, of its own.
func FuzzRenderer(f *testing.F) {
	seed(f)
	f.Fuzz(func(t *testing.T, a, b []byte) {
		const rows = 24
		render := func(writes ...[]byte) string {
			s := screen{Renderer: lines.NewRenderer(rows)}
			for _, w := range writes {
				s.write(w)
			}
			all, size := s.all(), 0
			for _, l := range all {
				size += 1 + len([]rune(l.Text()))
			}
			if limit := rows + 5000*(len(a)+len(b)); size > limit {
				t.Errorf("%d bytes are %d cells", len(a)+len(b), size)
			}
			out, err := json.Marshal(all)
			if err != nil {
				t.Fatal(err)
			}
			return string(out)
		}
		if whole, split := render(append(a[:len(a):len(a)], b...)), render(a, b); whole != split {
			t.Errorf("whole %.500s\nsplit %.500s", whole, split)
		}
	})
}
