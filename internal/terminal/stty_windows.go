package terminal

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/raggedy/console/internal/terminal/conhost"
	"github.com/raggedy/console/internal/terminal/posix"
)

// stty asks for the modes of the terminal that programs on a posix have. It
// edits their lines, and echoes, by itself, and has Windows send it keys, whatever they
// asked for. What they did ask for, only a program on it can tell: stty. To start that
// from here takes 0.1 s, but a sh that waits to be asked starts it in a fifth of that.
type stty struct {
	in    io.Writer
	out   *bufio.Reader
	saved string // as stty -g says them
	last  State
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

// startStty starts asking in a console, by the sh that on has, which it returns the process
// of.
func startStty(in *conhost.Host, on *posix.Posix) (*stty, int, error) {
	theirIn, ask, err1 := os.Pipe()
	said, theirOut, err2 := os.Pipe()
	defer theirIn.Close()
	defer theirOut.Close()
	err := errors.Join(err1, err2)
	var p *os.Process
	if err == nil {
		sh := exec.Command(on.Program("sh"), "-c", askScript)
		sh.Stdin, sh.Stdout = theirIn, theirOut
		p, err = in.Start(sh)
	}
	if err != nil {
		ask.Close()
		said.Close()
		return nil, 0, err
	}
	defer p.Release()
	m := &stty{in: ask, out: bufio.NewReader(said)}
	m.save()
	return m, p.Pid, nil
}

// ask is for askScript, and returns what it says.
func (m *stty) ask(modes string) string {
	began := time.Now()
	fmt.Fprintln(m.in, modes)
	said, _ := m.out.ReadString('\n')
	said = strings.TrimSpace(said)
	m.at, m.took = time.Now(), time.Since(began)
	// Its flags are for input, output, control, and local ones; then the keys.
	const isig, icanon, echo = 1, 2, 4
	m.last = State{}
	if flags := strings.Split(said, ":"); len(flags) > 3 {
		local, _ := strconv.ParseUint(flags[3], 16, 32)
		m.last = State{Signals: local&isig != 0, Lines: local&icanon != 0, Echo: local&echo != 0}
	}
	return said
}

// look has last be the modes there are: Echo, Lines and Signals.
func (m *stty) look() { m.ask("") }

// lately is the modes, as they were lately: to look takes up a tenth of the time at most.
func (m *stty) lately() State {
	if time.Since(m.at) > 10*m.took {
		m.ask("")
	}
	return m.last
}

// save has those there are be the ones to put back.
func (m *stty) save() { m.saved = m.ask("") }

// interrupt sends ^C's signal to the last job with one of some programs, or if there's
// none, to the shell.
func (m *stty) interrupt(programs []int) {
	ask := "INT"
	for _, pid := range programs {
		ask += fmt.Sprintf(" %d", pid)
	}
	m.ask(ask)
}

// reset puts back those saved, even if they're still there: without that, Git's doesn't
// see to ^C for the programs a shell runs.
func (m *stty) reset() { m.ask(m.saved) }
