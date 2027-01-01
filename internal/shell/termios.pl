# Says how programs on the MSYS2 runtime have their terminal, which is theirs alone to
# know: Windows is told nothing of it. Each line on stdin is one of:
#
#   look    nothing more
#   save    keep the modes as they are
#   reset   put back those kept
#
# and is answered with whether the terminal makes signals of keys (^C), has lines
# edited, and echoes: 1 or 0 each.
use strict;
use POSIX qw(:termios_h);

$SIG{$_} = 'IGNORE' for qw(INT QUIT TSTP TTIN TTOU);
$| = 1;
open my $tty, '+<', '/dev/tty' or die "/dev/tty: $!";
my ($kept, $now) = (POSIX::Termios->new, POSIX::Termios->new);
while (my $asked = <STDIN>) {
	$kept->getattr(fileno $tty) if $asked =~ /^save/;
	$kept->setattr(fileno $tty, TCSANOW) if $asked =~ /^reset/;
	$now->getattr(fileno $tty);
	print join(' ', map { $now->getlflag & $_ ? 1 : 0 } ISIG, ICANON, ECHO), "\n";
}
