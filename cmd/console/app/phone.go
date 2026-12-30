// What the app serves phones, if the settings have it: a page of their own,
// at the one address the user names. It has a listener of its own too, so that
// what the app's own pages are served stays as closed as it is without: see
// notes/phone.md.

package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/raggedy/console/cmd/console/app/qr"
)

// phoneAddress is the address phones use, as the user gives it: https, as their
// keys go over it, unless it's this computer's own, to try it.
func phoneAddress(given string) (*url.URL, error) {
	if !strings.Contains(given, "://") {
		given = "https://" + given
	}
	u, err := url.Parse(given)
	if err != nil {
		return nil, err
	}
	if u.Host == "" || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, fmt.Errorf("%s isn't only an address, such as https://devbox.example.ts.net", given)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
		return nil, errors.New("phones need an https address, as their keys go over it")
	}
	u.Host, u.Path = strings.ToLower(strings.TrimSuffix(u.Host, ":443")), "/"
	return u, nil
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// phoneAt is the address phones use the console at, or why they can't.
func (s appSettings) phoneAt() (*url.URL, error) {
	switch {
	case !s.experimentOn("phone"):
		return nil, errors.New("it's turned off in Settings")
	case s.PhoneAddress == "":
		return nil, errors.New("there's no address for phones in Settings")
	}
	return phoneAddress(s.PhoneAddress)
}

// usePhones serves phones while the settings have it, by way of whatever has
// https for their address and passes it on to phones.addr. Once they no longer
// do, what phones have open ends.
func (s *server) usePhones(set appSettings) error {
	at, err := set.phoneAt()
	p := s.phones
	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		p.end("")
		return err
	}
	if p.listening {
		return nil
	}
	ln, err := net.Listen("tcp", p.addr)
	if err != nil {
		return err // as another console may serve them; if it goes, this one does
	}
	p.listening = true
	// What has https for it may be root's, as Tailscale's is. Root could do as it
	// likes with this user's anyway.
	go http.Serve(sameUser(ln, 0), s.phoneHandler())
	log.Printf("Phones can use %s once paired, by way of %s", at, ln.Addr())
	return nil
}

// phoneHandler serves the page that phones have, and to those that are paired,
// sessions. It has no more than that takes: not what the app's own pages can do
// on this computer.
func (s *server) phoneHandler() http.Handler {
	mux := http.NewServeMux()
	files := serveClient(s.client)
	mux.Handle("/", files)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/phone.html"
		files.ServeHTTP(w, r)
	})
	mux.HandleFunc("POST /pair", s.servePair)
	mux.HandleFunc("GET /sessions", s.phones.guard(s.sessions.serveSessions))
	mux.HandleFunc("GET /file", s.phones.guard(s.sessions.serveRead))
	mux.HandleFunc("GET /ws", s.phones.guard(func(w http.ResponseWriter, r *http.Request) {
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			log.Println(err)
			return
		}
		defer conn.CloseNow()
		conn.SetReadLimit(64 << 20) // as serveSocket has it
		s.serve(phonePage{socket{conn, r.Context()}})
	}))
	return s.onlyPhones(mux)
}

// A phonePage is a page on a phone. It may go at any time, and leaves its session
// as it is: that's as if the connection was lost.
type phonePage struct{ socket }

func (p phonePage) Receive() ([]byte, error) {
	msg, err := p.socket.Receive()
	if err != nil && !errors.Is(err, errLost) {
		err = fmt.Errorf("%w: %w", errLost, err)
	}
	return msg, err
}

// onlyPhones admits requests while phones may use the console, and for their
// address, by its name, which defeats DNS rebinding; and from its own pages, if
// from any. The settings are read each time, so what's turned off is off.
func (s *server) onlyPhones(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at, err := s.settings.app().phoneAt()
		if err != nil {
			http.Error(w, "Phones can't use the console: "+err.Error(), http.StatusForbidden)
			return
		}
		origin := r.Header.Get("Origin")
		if strings.TrimSuffix(strings.ToLower(r.Host), ":443") != at.Host || origin != "" && origin != at.Scheme+"://"+at.Host {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// servePair gives a phone that has the code a key of its own, in a cookie,
// which no script can read.
func (s *server) servePair(w http.ResponseWriter, r *http.Request) {
	at, err := s.settings.app().phoneAt()
	var key string
	if err == nil {
		key, err = s.phones.pair(body(r), phoneName(r.UserAgent()))
	}
	if err != nil {
		log.Printf("a phone wasn't paired: %v", err)
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: phoneCookie, Value: key, Path: "/", MaxAge: int(keyFor / time.Second),
		HttpOnly: true, Secure: at.Scheme == "https", SameSite: http.SameSiteStrictMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

// serveCode serves the app's own pages a code to pair a phone with, as a link,
// and as a QR code of it, a string of 0s and 1s for each row, if it fits in one.
func (s *server) serveCode(w http.ResponseWriter, _ *http.Request) {
	set := s.settings.app()
	at, err := set.phoneAt()
	if err == nil {
		err = s.usePhones(set)
	}
	if err != nil {
		http.Error(w, "Phones can't be paired: "+err.Error(), http.StatusConflict)
		return
	}
	code, until := s.phones.newCode()
	link := at.String() + "#pair=" + code
	var rows []string
	if modules, err := qr.Encode(link); err == nil {
		for _, row := range modules {
			var b strings.Builder
			for _, dark := range row {
				b.WriteByte(map[bool]byte{false: '0', true: '1'}[dark])
			}
			rows = append(rows, b.String())
		}
	}
	json.NewEncoder(w).Encode(map[string]any{"link": link, "until": until.UnixMilli(), "qr": rows})
}

// servePhoneList serves the phones that are paired, but for what's kept of
// their keys.
func (s *server) servePhoneList(w http.ResponseWriter, _ *http.Request) {
	s.phones.mu.Lock()
	all, err := s.phones.list()
	s.phones.mu.Unlock()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	for i := range all {
		all[i].Hash = ""
	}
	json.NewEncoder(w).Encode(all)
}

// serveUnpair takes a phone's key from it.
func (s *server) serveUnpair(w http.ResponseWriter, r *http.Request) {
	if err := s.phones.remove(body(r)); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
