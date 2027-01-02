package shell

import (
	"bufio"
	"reflect"
	"slices"
	"strings"
)

// readControl handles the shell's responses, until it closes its end.
func (s *Shell) readControl() {
	defer s.readers.Done()
	in := &responses{path: s.folder, r: bufio.NewReader(s.responses)}
	for {
		kind := in.field()
		if in.err != nil {
			return
		}
		if e := s.control(kind, in); e != nil && in.err == nil {
			s.emit(e)
		}
	}
}

// control reads and handles a response, of kind. It returns the event that is,
// if it's one.
func (s *Shell) control(kind string, in *responses) Event {
	switch kind {
	case "ready":
		dir := in.folder()
		s.driver.ready()
		s.mu.Lock()
		s.ready, s.early = true, nil
		s.mu.Unlock()
		return Ready{Dir: dir}
	case "done":
		id, code, dir := in.number(), in.number(), in.folder()
		if in.err != nil {
			return nil
		}
		// The shell doesn't read the terminal, so it's ours to reset
		// between commands.
		unread := s.takeUnread()
		s.terminal.Reset()
		s.signal(id, &pending{code: code, dir: dir, unread: unread})
		return nil
	case "dir":
		return Dir{Dir: in.folder()}
	case "vars": // after each of these
		e := Vars{Vars: map[string]string{}, Back: in.field() != "", Forward: in.field() != ""}
		for _, name := range s.vars {
			e.Vars[name] = in.field()
		}
		if reflect.DeepEqual(e, s.lastVars) {
			return nil
		}
		s.lastVars = e
		return e
	case "variables":
		var vars []Variable
		for fields := in.fields(); len(fields) >= 3; fields = fields[3:] {
			vars = append(vars, Variable{Name: fields[0], Value: fields[1], Exported: fields[2] != ""})
		}
		return Variables{Variables: sorted(vars)}
	}
	return s.driver.control(kind, in)
}

// sorted is vars by name, without regard to case.
func sorted(vars []Variable) []Variable {
	slices.SortFunc(vars, func(a, b Variable) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return vars
}

// takeUnread takes lines typed to a command that it ended without reading,
// so that the next doesn't get them. They're returned if they were shown as
// they were typed: not a password.
func (s *Shell) takeUnread() string {
	unread := s.terminal.Unread()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !strings.HasSuffix(s.typed, unread) {
		return ""
	}
	return unread
}

// signal records one of the three "done" signals for a command, with the
// result if it came from the control channel, and emits Exit after the last.
func (s *Shell) signal(id int, result *pending) {
	s.mu.Lock()
	p, ok := s.pending[id]
	if !ok {
		s.mu.Unlock()
		return
	}
	p.signals++
	if result != nil {
		p.code, p.dir, p.unread = result.code, result.dir, result.unread
	}
	if p.signals < 3 {
		s.mu.Unlock()
		return
	}
	delete(s.pending, id)
	if s.running == id {
		s.running = 0
	}
	later := s.historyLater
	s.historyLater = false
	s.mu.Unlock()
	s.emit(Exit{ID: id, Code: p.code, Dir: p.dir, Unread: p.unread})
	if later {
		s.History()
	}
}
