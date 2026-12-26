package shell

// History asks for the shell's history, answered by a History event. The
// shell answers between commands: asked while one runs, it answers once it
// has finished.
func (s *Shell) History() error {
	err := s.request("history")
	if err == ErrBusy {
		s.mu.Lock()
		s.historyLater = true
		s.mu.Unlock()
		return nil
	}
	return err
}

// request sends a request that isn't a command: its kind, then its
// arguments, as the shell reads them (see driver.send). The shell
// only reads it between commands, so it's refused while one runs.
func (s *Shell) request(fields ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requestLocked(fields...)
}

// requestLocked is request, with s.mu held.
func (s *Shell) requestLocked(fields ...string) error {
	if err := s.checkIdle(); err != nil {
		return err
	}
	return s.driver.send(fields...)
}
