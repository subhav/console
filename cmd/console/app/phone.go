// What the app serves phones, if it's asked to (-phone): a page of their own,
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
		return nil, fmt.Errorf("-phone is only an address, such as https://devbox.example.ts.net, not %s", given)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
		return nil, errors.New("-phone needs an https address: a phone's key goes over it")
	}
	u.Host, u.Path = strings.ToLower(strings.TrimSuffix(u.Host, ":443")), "/"
	return u, nil
}

func isLoopback(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// servePhones serves phones at address, which whatever has https for it passes
// on to addr. It returns once it's listening.
func (s *server) servePhones(address, addr string) error {
	at, err := phoneAddress(address)
	if err != nil {
		return err
	}
	file, err := phonesFile()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("phones can't be served: %w", err)
	}
	s.phoneAt, s.phones = at, &phones{file: file}
	// What has https for it may be root's, as Tailscale's is. Root could do as it
	// likes with this user's anyway.
	go http.Serve(sameUser(ln, 0), s.phoneHandler())
	log.Printf("Phones can use %s once paired, by way of %s: choose \"Phones\" in the console's palette", at, ln.Addr())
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
	mux.HandleFunc("/ws", s.phones.guard(func(w http.ResponseWriter, r *http.Request) {
		relay, err := s.sessions.relay(r.URL.Query().Get("host"))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		relay.serve(w, r, true)
	}))
	return onlyAt(s.phoneAt, mux)
}

// onlyAt admits requests for an address, by its name, which defeats DNS
// rebinding; and from its own pages, if from any.
func onlyAt(at *url.URL, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	key, err := s.phones.pair(body(r), phoneName(r.UserAgent()))
	if err != nil {
		log.Printf("a phone wasn't paired: %v", err)
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: phoneCookie, Value: key, Path: "/", MaxAge: int(keyFor / time.Second),
		HttpOnly: true, Secure: s.phoneAt.Scheme == "https", SameSite: http.SameSiteStrictMode,
	})
	w.WriteHeader(http.StatusNoContent)
}

// serveCode serves the app's own pages a code to pair a phone with, as a link,
// and as a QR code of it, a string of 0s and 1s for each row, if it fits in one.
func (s *server) serveCode(w http.ResponseWriter, _ *http.Request) {
	code, until := s.phones.newCode()
	link := s.phoneAt.String() + "#pair=" + code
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
