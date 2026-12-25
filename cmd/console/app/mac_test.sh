# Tests the app on a Mac, for GitHub's to run, from the top of the repository:
# opens it, has it run a few things, and takes pictures of the screen, in the
# light and in the dark; then runs the tests.
export CGO_ENABLED=0
mkdir -p pictures
sw_vers
PS4='+ ${SECONDS}s '
set -x
go build -tags purego -o console ./cmd/console || exit

# A script waits for as long as the system asks whether it may, and there's
# no one to say.
osascript() { perl -e 'alarm 10; exec @ARGV' /usr/bin/osascript "$@"; }
type() { osascript -e "tell application \"System Events\" to keystroke \"$1\"${2:+ using command down}"; }
enter() { osascript -e 'tell application "System Events" to key code 36'; }
escape() { osascript -e 'tell application "System Events" to key code 53'; }
palette() { osascript -e 'tell application "System Events" to keystroke "p" using {command down, shift down}'; }
click() { osascript -l JavaScript -e "ObjC.import('CoreGraphics'); for (const e of [\$.kCGEventMouseMoved, \$.kCGEventLeftMouseDown, \$.kCGEventLeftMouseUp]) { \$.CGEventPost(\$.kCGHIDEventTap, \$.CGEventCreateMouseEvent(null, e, {x: $1, y: $2}, \$.kCGMouseButtonLeft)); delay(0.1) }"; }
picture() { sleep 2; screencapture -x "pictures/$1.png"; }

swift cmd/console/app/testdata/retina.swift >pictures/retina.txt 2>&1 &
retina=$!
sleep 15
cat pictures/retina.txt

# Colors behind the window, and in it, for glass to show.
perl -e 'binmode STDOUT; print "P6 1024 768 255\n"; for $y (0..767) { for $x (0..1023) { print pack "C3", 127+127*sin($x/60), 127+127*sin($y/50+2), 127+127*sin(($x+$y)/80+4) } }' >/tmp/colors.ppm
sips -s format png /tmp/colors.ppm --out /tmp/colors.png
osascript -e 'tell application "System Events" to set picture of every desktop to "/tmp/colors.png"'
perl -e 'for $y (0..39) { print "\e[48;5;", 16+($y*7+int($_/6)*5)%216, "m", chr(97+($_+$y)%26) for 0..107; print "\e[m\n" }' >/tmp/colors

./console >pictures/app.log 2>&1 &
sleep 12
osascript -e 'tell application "System Events" to tell process "console" to set position of window 1 to {62, 69}'
picture start
type "ls /"; enter
picture command
touch "/tmp/try it.sh"; chmod +x "/tmp/try it.sh"
for i in 1 2 3 4 5 6 7 8 9; do printf '\e]8;;file:///tmp/try%%20it.sh\a%s a link to a program, to click\e]8;;\a\n' $i; done >/tmp/links
type "cat /tmp/links"; enter; sleep 1
click 200 235
picture dialog
escape
type "ls -l /usr/bin"; enter; sleep 1
type f command; type "root"
picture find
escape
palette
picture palette
type about; enter
picture about
escape
click 177 95
picture sessions
escape
click 932 95
picture menu
escape
osascript -e 'tell application "Finder" to activate'
picture unfocused
osascript -e 'tell application "System Events" to set frontmost of process "console" to true'
type t command; sleep 2
type "cat /tmp/colors"; enter
picture tabs
type f command; type "abc"
picture color-find
escape
palette
picture color-palette
escape
click 932 95
picture color-menu
escape
type l command; type "/"
picture address
escape
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to true'
picture dark
type f command; type "abc"
picture dark-find
escape
palette
picture dark-palette
escape
# A program's own word for the user having chosen another accent color.
defaults write -g AppleAccentColor -int 5
osascript -l JavaScript -e 'ObjC.import("Foundation"); for (const name of ["AppleColorPreferencesChangedNotification", "AppleAquaColorVariantChanged"]) $.NSDistributedNotificationCenter.defaultCenter.postNotificationNameObject(name, $())'
picture accent
kill $!
./console >>pictures/app.log 2>&1 &
sleep 5
type l command
picture accent-again
escape
type "nano"; enter
picture nano
kill $!
cat pictures/app.log

swift cmd/console/app/testdata/lab.swift pictures 2>&1 | tee pictures/lab.txt

kill $retina

# Theirs is bash's, which has to be a newer one than a Mac's.
HOMEBREW_NO_AUTO_UPDATE=1 brew install -q bash fish
go test -tags purego ./cmd/console/app
app=$?
go test -timeout 4m -tags nowails ./... && exit $app
