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
picture() { sleep 2; screencapture -x "pictures/$1.png"; }

./console >pictures/app.log 2>&1 &
sleep 12
picture start
type "ls /"; enter
picture command
touch "/tmp/try it.sh"; chmod +x "/tmp/try it.sh"
for i in 1 2 3 4 5 6 7 8 9; do printf '\e]8;;file:///tmp/try%%20it.sh\a%s a link to a program, to click\e]8;;\a\n' $i; done >/tmp/links
type "cat /tmp/links"; enter; sleep 1
osascript -e 'tell application "System Events" to click at {250, 400}'
picture dialog
osascript -e 'tell application "System Events" to key code 53'
type "ls -l /usr/bin"; enter; sleep 1
type f command; type "root"
picture find
osascript -e 'tell application "System Events" to key code 53'
osascript -e 'tell application "System Events" to keystroke "p" using {command down, shift down}'
picture palette
osascript -e 'tell application "System Events" to key code 53'
type t command; sleep 2
type "git --version; seq 5"; enter
picture tabs
type l command; type "/"
picture address
osascript -e 'tell application "System Events" to key code 53'
osascript -e 'tell application "System Events" to tell appearance preferences to set dark mode to true'
picture dark
# A program's own word for the user having chosen another accent color.
defaults write -g AppleAccentColor -int 5
osascript -l JavaScript -e 'ObjC.import("Foundation"); for (const name of ["AppleColorPreferencesChangedNotification", "AppleAquaColorVariantChanged"]) $.NSDistributedNotificationCenter.defaultCenter.postNotificationNameObject(name, $())'
picture accent
kill $!
./console >>pictures/app.log 2>&1 &
sleep 5
type l command
picture accent-again
osascript -e 'tell application "System Events" to key code 53'
type "nano"; enter
picture nano
kill $!
cat pictures/app.log

swift cmd/console/app/testdata/lab.swift pictures 2>&1 | tee pictures/lab.txt

# Theirs is bash's, which has to be a newer one than a Mac's.
HOMEBREW_NO_AUTO_UPDATE=1 brew install -q bash fish
go test -tags purego ./cmd/console/app
app=$?
go test -timeout 4m -tags nowails ./... && exit $app
