package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
)

func TestPhoneAddress(t *testing.T) {
	for given, want := range map[string]string{
		"devbox.example.ts.net":             "https://devbox.example.ts.net/",
		"https://Devbox.example.ts.net/":    "https://devbox.example.ts.net/",
		"https://devbox.example.ts.net:443": "https://devbox.example.ts.net/",
		"https://devbox:8443":               "https://devbox:8443/",
		"http://localhost:14502":            "http://localhost:14502/",
		"http://devbox.example.ts.net":      "",
		"http://192.168.1.2:14502":          "",
		"https://devbox/console":            "",
		"https://":                          "",
	} {
		got, err := phoneAddress(given)
		if want == "" && err == nil || want != "" && (err != nil || got.String() != want) {
			t.Errorf("%s: %v, %v, want %q", given, got, err, want)
		}
	}
}

// A phoneTest is an app that serves phones, at https://devbox.
type phoneTest struct {
	*testing.T
	s       *server
	handler http.Handler
	started string // see fakeHost
}

func newPhoneTest(t *testing.T) *phoneTest {
	started := filepath.Join(t.TempDir(), "started")
	r := relayTo(&remote{run: fakeHost(started)})
	t.Cleanup(r.Close)
	s := &server{
		sessions: &hosts{relays: map[string]*Relay{"": r}},
		client:   fstest.MapFS{"index.html": {Data: []byte("window")}, "phone.html": {Data: []byte("phone")}},
		token:    "token",
		settings: settingsFile{path: filepath.Join(t.TempDir(), "settings.json")},
		phones:   &phones{file: filepath.Join(t.TempDir(), "app", "phones.json"), addr: "127.0.0.1:0"},
	}
	test := &phoneTest{t, s, s.phoneHandler(), started}
	test.at("https://devbox")
	return test
}

// at has the settings say where phones use the console, or with "", that they don't.
func (t *phoneTest) at(address string) {
	set := map[string]json.RawMessage{"experiments": json.RawMessage(`["phone"]`), "phoneAddress": json.RawMessage(strconv.Quote(address))}
	if address == "" {
		set["experiments"] = json.RawMessage(`["agents"]`)
	}
	if err := t.s.settings.change(set); err != nil {
		t.Fatal(err)
	}
}

// ask asks for what only the phones' address has, with a key, if any.
func (t *phoneTest) ask(method, path, body, key string, change ...func(*http.Request)) *http.Response {
	r := httptest.NewRequest(method, "https://devbox"+path, strings.NewReader(body))
	r.Header.Set("User-Agent", "Mozilla/5.0 (iPhone; CPU iPhone OS 26_1 like Mac OS X)")
	if key != "" {
		r.AddCookie(&http.Cookie{Name: phoneCookie, Value: key})
	}
	for _, f := range change {
		f(r)
	}
	w := httptest.NewRecorder()
	t.handler.ServeHTTP(w, r)
	return w.Result()
}

func (t *phoneTest) status(what string, r *http.Response, want int) {
	t.Helper()
	if r.StatusCode != want {
		t.Errorf("%s: %s, want %d", what, r.Status, want)
	}
}

// pair pairs a phone, and returns its key.
func (t *phoneTest) pair() string {
	t.Helper()
	code, _ := t.s.phones.newCode()
	r := t.ask("POST", "/pair", code, "")
	t.status("pairing", r, http.StatusNoContent)
	if len(r.Cookies()) != 1 {
		t.Fatalf("cookies: %v", r.Cookies())
	}
	return r.Cookies()[0].Value
}

func TestPair(t0 *testing.T) {
	t := newPhoneTest(t0)
	t.status("no code out", t.ask("POST", "/pair", "", ""), http.StatusForbidden)
	code, until := t.s.phones.newCode()
	if left := time.Until(until); left > 10*time.Minute {
		t.Errorf("a code is good for %v", left)
	}
	// No code has a 1.
	t.status("the wrong code", t.ask("POST", "/pair", "1"+code[1:], ""), http.StatusForbidden)
	r := t.ask("POST", "/pair", " "+strings.ToLower(code), "") // as one types it
	t.status("the code", r, http.StatusNoContent)
	c := r.Cookies()[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Domain != "" {
		t.Errorf("the key's cookie: %v", c)
	}
	t.status("the code, again", t.ask("POST", "/pair", code, ""), http.StatusForbidden)
	t.status("the key", t.ask("GET", "/sessions", "", c.Value), http.StatusOK)

	// What's kept says no key, and only to the user.
	data, err := os.ReadFile(t.s.phones.file)
	if err != nil || strings.Contains(string(data), c.Value) || !strings.Contains(string(data), "iPhone") {
		t.Errorf("kept: %s, %v", data, err)
	}
	if info, _ := os.Stat(t.s.phones.file); info.Mode().Perm() != 0o600 {
		t.Errorf("kept with mode %v", info.Mode())
	}

	code, _ = t.s.phones.newCode()
	t.s.phones.until = time.Now().Add(-time.Second)
	t.status("a code that has expired", t.ask("POST", "/pair", code, ""), http.StatusForbidden)
	code, _ = t.s.phones.newCode()
	for range codeTries {
		t.ask("POST", "/pair", "guess", "")
	}
	t.status("a code after many wrong ones", t.ask("POST", "/pair", code, ""), http.StatusForbidden)
}

// Neither the app's token nor a phone's key opens what's the other's.
func TestPhoneGuard(t0 *testing.T) {
	t := newPhoneTest(t0)
	key := t.pair()
	t.status("no key", t.ask("GET", "/sessions", "", ""), http.StatusUnauthorized)
	t.status("no key, for a session", t.ask("GET", "/ws", "", ""), http.StatusUnauthorized)
	t.status("the wrong key", t.ask("GET", "/sessions", "", key[1:]), http.StatusUnauthorized)
	t.status("what's kept of a key", t.ask("GET", "/sessions", "", hashOf(key)), http.StatusUnauthorized)
	t.status("the app's token", t.ask("GET", "/sessions?token=token", "", ""), http.StatusUnauthorized)
	for _, path := range []string{"/hosts", "/shown", "/phones", "/build", "/ports"} {
		t.status(path, t.ask("GET", path, "", key), http.StatusNotFound)
	}
	for _, path := range []string{"/new", "/open", "/forward", "/unpair", "/vscode"} {
		if r := t.ask("POST", path, "", key); r.StatusCode < 400 {
			t.Errorf("%s: %s", path, r.Status)
		}
	}
	if page, _ := io.ReadAll(t.ask("GET", "/", "", "").Body); string(page) != "phone" {
		t.Errorf("the page is %s's", page)
	}

	at := func(host string) func(*http.Request) { return func(r *http.Request) { r.Host = host } }
	from := func(origin string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Origin", origin) }
	}
	t.status("with its port", t.ask("GET", "/sessions", "", key, at("DevBox:443")), http.StatusOK)
	t.status("from its own page", t.ask("GET", "/sessions", "", key, from("https://devbox")), http.StatusOK)
	for _, host := range []string{"localhost", "127.0.0.1:14502", "evil.test", "devbox.evil.test"} {
		t.status(host, t.ask("GET", "/", "", key, at(host)), http.StatusForbidden)
	}
	for _, origin := range []string{"https://evil.test", "http://devbox", "null", "http://wails.localhost"} {
		t.status("from "+origin, t.ask("GET", "/ws", "", key, from(origin)), http.StatusForbidden)
	}

	// The app's own address is as it is without phones.
	app := func(target, key string) int {
		r := httptest.NewRequest("GET", target, nil)
		r.AddCookie(&http.Cookie{Name: phoneCookie, Value: key})
		w := httptest.NewRecorder()
		t.s.portHandler().ServeHTTP(w, r)
		return w.Code
	}
	if got := app("http://localhost/sessions", key); got != http.StatusUnauthorized {
		t.Errorf("the app, with a phone's key: %d", got)
	}
	if got := app("http://devbox/sessions?token=token", key); got != http.StatusForbidden {
		t.Errorf("the app, at the phones' address: %d", got)
	}
	if got := app("http://localhost/phones?token=token", ""); got != http.StatusOK {
		t.Errorf("the app's list of phones: %d", got)
	}
	pair := func() int {
		w := httptest.NewRecorder()
		t.s.portHandler().ServeHTTP(w, httptest.NewRequest("POST", "http://localhost/pair?token=token", nil))
		return w.Code
	}
	if got := pair(); got != http.StatusOK {
		t.Errorf("a code to pair with: %d", got)
	}
	t.at("")
	if got := pair(); got != http.StatusConflict {
		t.Errorf("a code to pair with, turned off: %d", got)
	}
	t.status("turned off", t.ask("GET", "/sessions", "", key), http.StatusForbidden)
	t.status("turned off, the page", t.ask("GET", "/", "", ""), http.StatusForbidden)
}

// A phone that goes leaves its session running, and one that's unpaired loses
// it at once.
func TestUnpair(t0 *testing.T) {
	t := newPhoneTest(t0)
	srv := httptest.NewServer(t.handler)
	defer srv.Close()
	t.at(srv.URL)
	dial := func(session, key string) *websocket.Conn {
		conn, _, err := websocket.Dial(t.Context(), srv.URL+"/ws", &websocket.DialOptions{
			HTTPHeader: http.Header{"Origin": {srv.URL}, "Cookie": {phoneCookie + "=" + key}},
		})
		if err != nil {
			t.Fatal(err)
		}
		conn.Write(t.Context(), websocket.MessageText, fmt.Appendf(nil, `{"session": %q}`, session))
		if _, _, err := conn.Read(t.Context()); err != nil {
			t.Fatal(err)
		}
		return conn
	}
	pair := func() string {
		code, _ := t.s.phones.newCode()
		key, err := t.s.phones.pair(code, "Phone")
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	lost, kept := pair(), pair()

	dial("left", kept).Close(websocket.StatusGoingAway, "") // as a page that closes
	var said []byte
	err := os.ErrNotExist
	for range 100 {
		if said, err = os.ReadFile(t.started + "-left"); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil || len(said) > 0 {
		t.Errorf("a session that was left was told %q (%v)", said, err)
	}

	a, b := dial("a", lost), dial("b", kept)
	defer b.CloseNow()
	all, _ := t.s.phones.list()
	if err := t.s.phones.remove(all[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.Read(t.Context()); err == nil {
		t.Error("a phone that's unpaired still reads its session")
	}
	b.Write(t.Context(), websocket.MessageText, []byte(`{"type":"x"}`))
	if _, msg, err := b.Read(t.Context()); err != nil || string(msg) != `{"type":"x"}` {
		t.Errorf("the other phone read %s, %v", msg, err)
	}
	t.at("")
	t.s.usePhones(t.s.settings.app())
	if _, _, err := b.Read(t.Context()); err == nil {
		t.Error("a phone still reads its session, once they're turned off")
	}
	if t.s.phones.admit(&http.Request{Header: http.Header{"Cookie": {phoneCookie + "=" + lost}}}, nil) {
		t.Error("its key is still good")
	}
}
