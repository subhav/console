package shell

import (
	"bytes"
	"os"
	"time"
)

// readOutput sends what commands write, to the terminal and to stderr, until
// all that hold them have closed them.
func (s *Shell) readOutput(nonce string) {
	defer s.readers.Done()
	inOrder([2]<-chan []byte{chunks(s.ptmx), chunks(s.errR)}, [2]*splitter{
		newSplitter(nonce, s.output("stdout"), func(id int) { s.signal(id, nil) }),
		newSplitter(nonce, s.output("stderr"), func(id int) { s.signal(id, nil) }),
	})
}

// chunks reads f to its end, which closes the channel.
func chunks(f *os.File) <-chan []byte {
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

// output sends what's written to a stream: by a command, or with id 0, by the
// shell itself.
func (s *Shell) output(stream string) func(id int, data []byte) {
	return func(id int, data []byte) {
		s.emit(Output{ID: id, Stream: stream, Data: string(data)})
	}
}
