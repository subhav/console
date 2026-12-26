package shell

import (
	"reflect"
	"testing"
)

func TestSplitWords(t *testing.T) {
	for _, c := range []struct {
		before string
		words  []string
		cur    word
		line   string
	}{
		{"", nil, word{}, ""},
		{"ls", nil, word{raw: "ls", value: "ls"}, "ls"},
		{"ls ", []string{"ls"}, word{}, "ls "},
		{"ls -l fo", []string{"ls", "-l"}, word{raw: "fo", value: "fo"}, "ls -l fo"},
		{`cat my\ fi`, []string{"cat"}, word{raw: `my\ fi`, value: "my fi"}, `cat my\ fi`},
		{`cat 'my fi`, []string{"cat"}, word{raw: `'my fi`, value: "my fi", quote: '\''}, `cat 'my fi`},
		{`cat "a \"b`, []string{"cat"}, word{raw: `"a \"b`, value: `a "b`, quote: '"'}, `cat "a \"b`},
		{`echo "x y" z`, []string{"echo", "x y"}, word{raw: "z", value: "z"}, `echo "x y" z`},
		{"make && git ch", []string{"git"}, word{raw: "ch", value: "ch"}, "git ch"},
		{"ls | gr", nil, word{raw: "gr", value: "gr"}, "gr"},
		{"if true; then gi", nil, word{raw: "gi", value: "gi"}, "then gi"},
		{"FOO=1 BAR=2 git st", []string{"git"}, word{raw: "st", value: "st"}, "FOO=1 BAR=2 git st"},
	} {
		split, cur, line := splitWords(c.before)
		var words []string
		for _, w := range split {
			words = append(words, w.value)
		}
		if !reflect.DeepEqual(words, c.words) || cur != c.cur || line != c.line {
			t.Errorf("%q: got %q %+v %q; want %q %+v %q", c.before, words, cur, line, c.words, c.cur, c.line)
		}
	}
	if words, _, _ := splitWords(`cat 'a b' c\ d x`); words[1].raw != "'a b'" || words[2].raw != `c\ d` {
		t.Errorf("raw words: %+v", words)
	}
}

func TestQuoteWord(t *testing.T) {
	for _, c := range []struct {
		s        string
		quote    byte
		finished bool
		want     string
	}{
		{"my file", 0, true, `my\ file`},
		{"~/a b/", 0, false, `~/a\ b/`},
		{"x~y", 0, true, `x\~y`},
		{"it's", '\'', true, `'it'\''s'`},
		{"a dir/", '\'', false, `'a dir/`},
		{`$a"b`, '"', true, `"\$a\"b"`},
	} {
		if got := quoteWord(c.s, c.quote, c.finished); got != c.want {
			t.Errorf("quoteWord(%q, %q, %v) = %q; want %q", c.s, c.quote, c.finished, got, c.want)
		}
	}
}

func TestParseHistory(t *testing.T) {
	text := "    1  ??echo one\n    2* \x1fcat <<EOF\n  3  not an entry\nEOF\n    3  \x1fls"
	want := []string{"echo one", "cat <<EOF\n  3  not an entry\nEOF", "ls"}
	if got := parseHistory(text); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
