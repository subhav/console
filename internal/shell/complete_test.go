package shell

import (
	"reflect"
	"testing"
)

func TestParseHistory(t *testing.T) {
	text := "    1  ??echo one\n    2* \x1fcat <<EOF\n  3  not an entry\nEOF\n    3  \x1fls"
	want := []string{"echo one", "cat <<EOF\n  3  not an entry\nEOF", "ls"}
	if got := parseHistory(text); !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
