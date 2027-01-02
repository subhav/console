package shell

import (
	"bytes"
	"io"
	"time"

	"github.com/raggedy/console/internal/vt"
)

// hidden is the command whose output isn't shown: what a shell's line editor
// draws as it completes (see server.zsh).
const hidden = -1

// maxEarly bounds what's kept of a shell's terminal output before it's ready.
const maxEarly = 4096

// readOutput sends what commands write, to the terminal and to stderr, until
// all that hold them have closed them.
func (s *Shell) readOutput(nonce string) {
	defer s.readers.Done()
	stdout := s.terminalSplitter(nonce)
	stderr := newSplitter(nonce,
		func(id int, data []byte) { s.output(id, "stderr", data) },
		func(id int) { s.signal(id, nil) },
	)
	for _, sp := range []*splitter{stdout, stderr} {
		sp.report = func(id int, r vt.Report) {
			if id != hidden {
				s.emit(Report{ID: id, Report: r})
			}
		}
	}
	inOrder([2]<-chan []byte{chunks(&s.terminal), chunks(s.stderr)}, [2]*splitter{stdout, stderr})
}

// chunks reads f to its end, which closes the channel.
func chunks(f io.Reader) <-chan []byte {
	c := make(chan []byte)
	go func() {
		defer close(c)
		buf := make([]byte, 32*1024)
		for {
			n, err := f.Read(buf)
			if n > 0 {
				c <- bytes.Clone(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	return c
}

// promptWait is how long an unfinished line waits for the other stream.
const promptWait = 2 * time.Millisecond

// inOrder writes what comes in from two streams a program writes to, as it
// comes. If it writes to both at once, which was first can't be known: but an
// unfinished line may be a prompt, which is the last thing written before the
// program reads. So one waits a moment, for the other stream to go before
// it. More of its own stream means that it's no prompt.
func inOrder(in [2]<-chan []byte, out [2]*splitter) {
	var held [2][]byte
	var release <-chan time.Time
	for in[0] != nil || in[1] != nil {
		var i int
		var data []byte
		var ok bool
		select {
		case data, ok = <-in[0]:
		case data, ok = <-in[1]:
			i = 1
		case <-release:
			release = nil
			for i, data := range held {
				out[i].Write(data)
				held[i] = nil
			}
			continue
		}
		out[i].Write(held[i])
		held[i] = nil
		switch {
		case !ok:
			in[i] = nil
		case data[len(data)-1] == '\n' || data[len(data)-1] == '\a': // a marker's end
			out[i].Write(data)
		default:
			held[i] = data
			if release == nil {
				release = time.After(promptWait)
			}
		}
	}
}

// terminalSplitter sends what commands write to the terminal, and what that
// says of them.
func (s *Shell) terminalSplitter(nonce string) *splitter {
	sp := newSplitter(nonce, s.terminalOutput, func(id int) {
		s.endPaging() // by a pager that was killed, and never said so
		s.signal(id, nil)
	})
	sp.start = func(id int) {
		s.mu.Lock()
		s.started = id
		s.editor.outputAt = time.Now()
		s.mu.Unlock()
		if id != hidden {
			s.driver.started()
		}
	}
	sp.screen = func(id int, on bool) {
		// Programs that take the full screen set the terminal's mode first.
		// Sent first too, it's known who a key is for once the screen shows.
		if on {
			s.watcher.look(id)
		}
		s.emit(Screen{ID: id, Alternate: on})
	}
	sp.keys = func(k Keys) { s.emit(k) }
	sp.query = s.answerQuery
	sp.openKey = []byte(s.openKey)
	sp.open = func(id int, url string) {
		s.emit(Browse{ID: id, URL: url})
	}
	if s.pagerOn {
		sp.page = func(id, pid int, end bool) {
			if end {
				s.endPaging()
			} else {
				s.startPaging(id, pid)
			}
		}
	}
	return sp
}

// output sends what a command wrote, or with id 0, the shell itself.
func (s *Shell) output(id int, stream string, data []byte) {
	if id == hidden {
		return
	}
	if id == 0 {
		s.keepEarly(data)
	}
	s.emit(Output{ID: id, Stream: stream, Data: string(data)})
	s.stir()
}

// terminalOutput sends what a command wrote to the terminal, but for what's
// a completion's, a pager's, or an echo.
func (s *Shell) terminalOutput(id int, data []byte) {
	if id == hidden || s.captured(id, data) || s.paged(id, data) {
		return
	}
	if data = s.dropEcho(id, data); len(data) == 0 {
		return
	}
	if id == 0 && s.driver.quiet() {
		s.keepEarly(data)
		return
	}
	s.output(id, "stdout", data)
}

// keepEarly keeps the end of what the shell writes before it's ready.
func (s *Shell) keepEarly(data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ready {
		return
	}
	s.early = append(s.early, data...)
	s.early = s.early[max(0, len(s.early)-maxEarly):]
}
