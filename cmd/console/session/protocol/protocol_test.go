package protocol

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/raggedy/console/internal/lines"
)

// Updates are sent as protocol.d.ts says: their type first, and only the
// fields that may be left out are, when empty.
func TestEncode(t *testing.T) {
	for _, tc := range []struct {
		u    Update
		want string
	}{
		{Exit{ID: 1, Code: 0, Dir: "/"}, `{"type":"exit","id":1,"code":0,"dir":"/"}`},
		{Error{Message: "no"}, `{"type":"error","message":"no"}`},
		{Error{ID: 2, Message: "no"}, `{"type":"error","id":2,"message":"no"}`},
		{Lines{CellOf: CellOf{1, 0}, From: 0, Content: []lines.Line{{{Text: "hi"}}}}, `{"type":"lines","id":1,"cell":0,"from":0,"content":[[{"text":"hi"}]]}`},
		{Live{CellOf: CellOf{1, 2}}, `{"type":"live","id":1,"cell":2,"cursor":[0,0]}`},
		{Completions{Answers: Answers{3}}, `{"type":"completions","req":3}`},
		{Mode{ID: 1}, `{"type":"mode","id":1,"echo":false,"canonical":false,"lineEditor":false,"waiting":false}`},
		{Status{}, `{"type":"status"}`},
		{EOFAnswer{}, `{"type":"eofanswer"}`},
	} {
		got, err := Encode(tc.u)
		if err != nil || string(got) != tc.want {
			t.Errorf("%T: %s %v, want %s", tc.u, got, err, tc.want)
		}
		if !json.Valid(got) {
			t.Errorf("%s isn't JSON", got)
		}
	}
}

// An update with no fields, to test Encode with.
type EOFAnswer struct{}

func (EOFAnswer) updateType() string { return "eofanswer" }

func TestDecodeRequest(t *testing.T) {
	r, err := DecodeRequest([]byte(`{"type":"lines","req":4,"id":2,"cell":1,"from":10,"to":12}`))
	if got, ok := r.(*AskLines); err != nil || !ok || *got != (AskLines{Asks{4}, CellOf{2, 1}, 10, 12}) {
		t.Errorf("%+v %v", r, err)
	}
	if r, err := DecodeRequest([]byte(`{"type":"eof"}`)); err != nil || r.requestType() != "eof" {
		t.Errorf("%+v %v", r, err)
	}
	var unknown UnknownType
	if _, err := DecodeRequest([]byte(`{"type":"fly"}`)); !errors.As(err, &unknown) || unknown != "fly" {
		t.Errorf("fly: %v", err)
	}
	var syntax *json.SyntaxError
	if _, err := DecodeRequest([]byte(`not JSON`)); !errors.As(err, &syntax) {
		t.Errorf("not JSON: %v", err)
	}
	for typ, newRequest := range requests {
		if got := newRequest().requestType(); got != typ {
			t.Errorf("requests[%q] makes a %q", typ, got)
		}
	}
}
