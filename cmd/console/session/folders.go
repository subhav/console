package session

// dir is the folder the shell's in, once it has started. Callers hold mu.
func (s *Session) dir() string {
	if s.hello == nil {
		return ""
	}
	return s.hello.Dir
}
