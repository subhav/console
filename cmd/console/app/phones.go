// The phones that may use the console: pairing one, and its key.

package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// How long a code to pair a phone with is good for, and how many wrong ones
	// are heard before it isn't. It's 50 bits, short enough to type.
	codeFor   = 5 * time.Minute
	codeTries = 10
	codeChars = 10
	// The cookie that has a phone's key, and how long the phone keeps it: as
	// long as browsers do.
	phoneCookie = "raggedy-console-phone"
	keyFor      = 400 * 24 * time.Hour
)

// A phone is one that's paired. It has a key of its own, which only it knows.
type phone struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Paired int64  `json:"paired"`         // in ms since the epoch
	Hash   string `json:"hash,omitempty"` // of its key
}

// phones are those that are paired. The file that lists them is read each
// time, so a phone that's no longer in it is out.
type phones struct {
	file string // "" for nowhere
	addr string // to listen on for them

	mu        sync.Mutex
	listening bool
	code      string // to pair one with, or ""
	until     time.Time
	tries     int
	open      map[*http.Request]phoneRequest
}

// A phoneRequest is one that's being served, such as a session's connection.
type phoneRequest struct {
	phone string // its id
	end   context.CancelFunc
}

// newCode is a code to pair one phone with, in place of the last.
func (p *phones) newCode() (code string, until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.code, p.until, p.tries = rand.Text()[:codeChars], time.Now().Add(codeFor), 0
	return p.code, p.until
}

// pair pairs a phone that has the code, which then is used up, and returns its
// key.
func (p *phones) pair(code, name string) (key string, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.code == "" || time.Now().After(p.until) {
		return "", errors.New("This code has expired. Show a new one on your computer.")
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if subtle.ConstantTimeCompare([]byte(code), []byte(p.code)) != 1 {
		if p.tries++; p.tries == codeTries {
			p.code = ""
		}
		return "", errors.New("That isn't the code.")
	}
	all, err := p.list()
	if err != nil {
		return "", err
	}
	key = rand.Text()
	all = append(all, phone{ID: rand.Text()[:8], Name: name, Paired: time.Now().UnixMilli(), Hash: hashOf(key)})
	if err := p.save(all); err != nil {
		return "", err
	}
	p.code = ""
	return key, nil
}

// remove has a phone's key no longer be good, and ends what it has open.
func (p *phones) remove(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	all, err := p.list()
	if err != nil {
		return err
	}
	if err := p.save(slices.DeleteFunc(all, func(ph phone) bool { return ph.ID == id })); err != nil {
		return err
	}
	p.end(id)
	return nil
}

// end ends what a phone has open, or with "", what all have. Callers hold mu.
func (p *phones) end(id string) {
	for _, r := range p.open {
		if id == "" || r.phone == id {
			r.end()
		}
	}
}

// list reads the file. Callers hold mu.
func (p *phones) list() ([]phone, error) {
	all := []phone{}
	data, err := os.ReadFile(p.file)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	} else if err != nil {
		return nil, err
	}
	return all, json.Unmarshal(data, &all)
}

func (p *phones) save(all []phone) error {
	data, err := json.MarshalIndent(all, "", "\t")
	if err != nil {
		return err
	}
	return writeConfig(p.file, data, 0o600)
}

// hashOf is what's kept of a key, which tells it but doesn't say it. It needn't
// be slow, as a password's: keys are random, and too long to guess.
func hashOf(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// guard admits requests with the key of a phone that's paired, for as long as
// it is.
func (p *phones) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, end := context.WithCancel(r.Context())
		defer end()
		if !p.admit(r, end) {
			http.Error(w, "This phone isn't paired.", http.StatusUnauthorized)
			return
		}
		defer p.served(r)
		next(w, r.WithContext(ctx))
	}
}

func (p *phones) admit(r *http.Request, end context.CancelFunc) bool {
	cookie, err := r.Cookie(phoneCookie)
	if err != nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	all, _ := p.list()
	hash := hashOf(cookie.Value)
	i := slices.IndexFunc(all, func(ph phone) bool { return ph.Hash == hash })
	if i < 0 {
		return false
	}
	if p.open == nil {
		p.open = map[*http.Request]phoneRequest{}
	}
	p.open[r] = phoneRequest{all[i].ID, end}
	return true
}

func (p *phones) served(r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.open, r)
}

// phoneName is what to call a phone in the list of them: as much as its browser
// says of it.
func phoneName(userAgent string) string {
	for _, name := range []string{"iPhone", "iPad", "Android"} {
		if strings.Contains(userAgent, name) {
			return name
		}
	}
	return "Browser"
}
