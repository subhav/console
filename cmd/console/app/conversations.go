package app

import (
	"net/http"
	"slices"
)

// conversationFile has the conversations with agents that there are, on any
// host, as the agents last listed them. An agent has to be started to be asked,
// so this is how they're found without one.
type conversationFile struct {
	keptList[conversation]
}

// A conversation is one of them.
type conversation struct {
	Host    string `json:"host"` // what pages call it (place.To)
	Dir     string `json:"dir"`  // with home as ~
	ID      string `json:"id"`
	Title   string `json:"title"`
	Updated string `json:"updated"` // when, as the agent says it

	// Removed is whether the user took it out of the list. The agent still has
	// it, and lists it: it's back once it has been gone on with.
	Removed bool `json:"removed,omitempty"`
}

// maxConversations is how many are kept for a host.
const maxConversations = 500

// listed has a host's be those its agent lists; or those of a folder, if that's
// what it listed.
func (f *conversationFile) listed(host, dir string, now []conversation) error {
	return f.change(func(all []conversation) []conversation {
		removed := map[string]string{} // when each was last changed, by its ID
		all = slices.DeleteFunc(all, func(c conversation) bool {
			if c.Host != host || dir != "" && c.Dir != dir {
				return false
			}
			if c.Removed {
				removed[c.ID] = c.Updated
			}
			return true
		})
		for i, c := range now {
			updated, was := removed[c.ID]
			now[i].Host, now[i].Removed = host, was && updated == c.Updated
		}
		n := map[string]int{}
		return slices.DeleteFunc(append(now, all...), func(c conversation) bool {
			n[c.Host]++
			return n[c.Host] > maxConversations
		})
	})
}

// remove takes one out of the list.
func (f *conversationFile) remove(host, id string) error {
	return f.change(func(all []conversation) []conversation {
		for i, c := range all {
			if c.Host == host && c.ID == id {
				all[i].Removed = true
			}
		}
		return all
	})
}

func (f *conversationFile) serve(w http.ResponseWriter, _ *http.Request) {
	serveList(w, slices.DeleteFunc(f.read(), func(c conversation) bool { return c.Removed }))
}

// serveListed is told what an agent listed.
func (f *conversationFile) serveListed(w http.ResponseWriter, r *http.Request) {
	var by struct {
		Host          string         `json:"host"`
		Dir           string         `json:"dir"` // "" for all
		Conversations []conversation `json:"conversations"`
	}
	if asked(w, r, &by) {
		done(w, f.listed(by.Host, by.Dir, by.Conversations))
	}
}

// serveRemove is told of one to take out.
func (f *conversationFile) serveRemove(w http.ResponseWriter, r *http.Request) {
	var one struct {
		Host string `json:"host"`
		ID   string `json:"id"`
	}
	if asked(w, r, &one) {
		done(w, f.remove(one.Host, one.ID))
	}
}
