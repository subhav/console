package posix

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/raggedy/console/internal/terminal"
)

// Modes asks for the modes of the terminal that programs on a posix have. It
// edits their lines, and echoes, by itself, and has Windows send it keys, whatever they
// asked for. What they did ask for, only a program on it can tell: stty. To start that
// from here takes 0.1 s, but a sh that waits to be asked starts it in a fifth of that.
type Modes struct {
	in    io.Writer
	out   *bufio.Reader
	saved string // as stty -g says them
	last  terminal.State
	at    time.Time
	took  time.Duration
}

// askScript puts the modes it reads in place, or for "", says which there are. And INT has
// it interrupt the last job with one of some programs, by their numbers for Windows, or
// if there's none, the shell, whose process group this is in. It answers once its stty has
// gone, which is in the console too, and has to be the installation's own.
const askScript = `PATH=/usr/bin; trap '' INT QUIT TSTP TTIN TTOU; exec 3<>/dev/tty 2>/dev/null
while read -r ask programs; do
	case $ask in
	"") echo $(exec stty -g <&3) ;;
	INT)
		job=0
		for at in /proc/[0-9]*; do
			read -r pid <$at/winpid && case " $programs " in
			*" $pid "*) read -r job <$at/pgid && job=-$job ;;
			esac
		done
		kill -INT -- $job; echo $(exec stty -g <&3) ;;
	*) stty "$ask" <&3; echo "$ask" ;;
	esac
done`

// Run runs a program, whose stderr has to be the console: it has no terminal
// otherwise.
type Run func(program string, args []string, stdin, stdout *os.File) (pid int, err error)

// StartModes starts asking, by the installation's sh, which it returns the process of.
func (p *Posix) StartModes(run Run) (*Modes, int, error) {
	theirIn, in, err1 := os.Pipe()
	out, theirOut, err2 := os.Pipe()
	defer theirIn.Close()
	defer theirOut.Close()
	err := errors.Join(err1, err2)
	pid := 0
	if err == nil {
		pid, err = run(filepath.Join(p.bin, "sh.exe"), []string{"-c", askScript}, theirIn, theirOut)
	}
	if err != nil {
		in.Close()
		out.Close()
		return nil, 0, err
	}
	m := &Modes{in: in, out: bufio.NewReader(out)}
	m.Save()
	return m, pid, nil
}

// ask is for askScript, and returns what it says.
func (m *Modes) ask(modes string) string {
	began := time.Now()
	fmt.Fprintln(m.in, modes)
	said, _ := m.out.ReadString('\n')
	if os.Getenv("CONHOST_TRACE") != "" {
		fmt.Fprintf(os.Stderr, "TRACE %p asked %q: %q, %v\n", m, modes, said, time.Since(began))
	}
	said = strings.TrimSpace(said)
	m.at, m.took = time.Now(), time.Since(began)
	// Its flags are for input, output, control, and local ones; then the keys.
	const isig, icanon, echo = 1, 2, 4
	m.last = terminal.State{}
	if flags := strings.Split(said, ":"); len(flags) > 3 {
		local, _ := strconv.ParseUint(flags[3], 16, 32)
		m.last = terminal.State{Signals: local&isig != 0, Lines: local&icanon != 0, Echo: local&echo != 0}
	}
	return said
}

// Look is the modes there are: Echo, Lines and Signals.
func (m *Modes) Look() terminal.State {
	m.ask("")
	return m.last
}

// Lately is the modes, as they were lately: to look takes up a tenth of the time at most.
func (m *Modes) Lately() terminal.State {
	if time.Since(m.at) > 10*m.took {
		m.ask("")
	}
	return m.last
}

// Last is the modes as they were last seen.
func (m *Modes) Last() terminal.State { return m.last }

// Save has those there are be the ones to put back.
func (m *Modes) Save() { m.saved = m.ask("") }

// Interrupt sends ^C's signal to the last job with one of some programs, or if there's
// none, to the shell.
func (m *Modes) Interrupt(programs []int) {
	ask := "INT"
	for _, pid := range programs {
		ask += fmt.Sprintf(" %d", pid)
	}
	m.ask(ask)
}

// Reset puts back those saved, even if they're still there: without that, Git's doesn't
// see to ^C for the programs a shell runs.
func (m *Modes) Reset() { m.ask(m.saved) }
