package shell

import (
	"bytes"
	"os"
)

// readOutput sends what commands write, to the terminal and to stderr, until
// all that hold them have closed them.
func (s *Shell) readOutput(nonce string) {
	defer s.readers.Done()
	in := [2]<-chan []byte{chunks(s.ptmx), chunks(s.errR)}
	out := [2]*splitter{
		newSplitter(nonce, s.output("stdout"), func(id int) { s.signal(id, nil) }),
		newSplitter(nonce, s.output("stderr"), func(id int) { s.signal(id, nil) }),
	}
	for in[0] != nil || in[1] != nil {
		var i int
		var data []byte
		var ok bool
		select {
		case data, ok = <-in[0]:
		case data, ok = <-in[1]:
			i = 1
		}
		if !ok {
			in[i] = nil
		}
		out[i].Write(data)
	}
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

// output sends what's written to a stream: by a command, or with id 0, by the
// shell itself.
func (s *Shell) output(stream string) func(id int, data []byte) {
	return func(id int, data []byte) {
		s.emit(Output{ID: id, Stream: stream, Data: string(data)})
	}
}
