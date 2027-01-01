# Tests the app on a Mac, for GitHub's to run, from the top of the repository:
# opens it on a Retina screen, has it run a few things, and takes pictures of
# them, still and moving, and of a window of AppKit's own to compare with; then
# runs the tests.
export CGO_ENABLED=0
mkdir -p pictures
sw_vers
PS4='+ ${SECONDS}s '
set -x

# Which WebKit an app has, by what it can do: not always that of the Safari there.
webkit() {
	osascript -l JavaScript -e 'ObjC.import("AppKit"); ObjC.import("WebKit"); $.NSApplication.sharedApplication
		const view = $.WKWebView.alloc.initWithFrame($.NSMakeRect(0, 0, 100, 100))
		view.loadHTMLStringBaseURL(`<script>document.title = Object.entries({
			"light-dark()": ["color", "light-dark(red, blue)"], "anchor()": ["top", "anchor(bottom)"],
			"scroll()": ["animation-timeline", "scroll()"], "field-sizing": ["field-sizing", "content"],
			"overflow-anchor": ["overflow-anchor", "none"],
		}).map(([name, css]) => name + " " + CSS.supports(...css)).join(", ")</script>`, $())
		for (let i = 0; i < 50 && !view.title.js; i++) $.NSRunLoop.currentRunLoop.runUntilDate($.NSDate.dateWithTimeIntervalSinceNow(0.1))
		"web view: " + view.title.js'
	defaults read /System/Library/Frameworks/WebKit.framework/Resources/Info CFBundleVersion
	defaults read /Applications/Safari.app/Contents/Info CFBundleShortVersionString
}

go build -tags purego -o console ./cmd/console || exit
webkit

# What waits for as long as the system asks whether it may, and there's no one
# to say.
within() { perl -e 'alarm shift; exec @ARGV' "$@"; }
osascript() { within 10 /usr/bin/osascript "$@"; }
tell() { osascript -e "tell application \"System Events\" to $1"; }
type() { tell "keystroke \"$1\"${2:+ using command down}"; }
enter() { tell 'key code 36'; }
escape() { tell 'key code 53'; }
palette() { tell 'keystroke "p" using {command down, shift down}'; }
click() {
	osascript -l JavaScript -e "ObjC.import('CoreGraphics')
		for (const e of [\$.kCGEventMouseMoved, \$.kCGEventLeftMouseDown, \$.kCGEventLeftMouseUp]) {
			\$.CGEventPost(\$.kCGHIDEventTap, \$.CGEventCreateMouseEvent(null, e, {x: $1, y: $2}, \$.kCGMouseButtonLeft))
			delay(0.1)
		}"
}
picture() { sleep 2; screencapture -x "pictures/$1.png"; }
# Films what's done after its name, and three seconds from there on: what moves.
film() {
	local name=$1; shift
	within 15 screencapture -x -v -V 5 "pictures/$name.mov" &
	local filming=$!
	sleep 2
	"$@"
	wait $filming
}

# GitHub's have it look its plainest: with no glass, and nothing that moves.
for less in reduceMotion reduceTransparency; do within 10 defaults write com.apple.universalaccess $less -bool false; done
osascript -l JavaScript -e 'ObjC.import("AppKit"); const w = $.NSWorkspace.sharedWorkspace
	"reduced: motion " + w.accessibilityDisplayShouldReduceMotion + ", transparency " + w.accessibilityDisplayShouldReduceTransparency'

clang -fobjc-arc -framework AppKit -o /tmp/retina cmd/console/app/testdata/retina.m
/tmp/retina &
retina=$!
sleep 6

# Colors behind the window, and to print in it, for glass to show.
perl -e 'binmode STDOUT; print "P6 1024 768 255\n";
	for $y (0..767) { for $x (0..1023) {
		print pack "C3", 127+127*sin($x/60), 127+127*sin($y/50+2), 127+127*sin(($x+$y)/80+4)
	} }' >/tmp/colors.ppm
sips -s format png /tmp/colors.ppm --out /tmp/colors.png
tell 'set picture of every desktop to "/tmp/colors.png"'
perl -e 'for $y (0..39) {
	print "\e[48;5;", 16+($y*7+int($_/6)*5)%216, "m", chr(97+($_+$y)%26) for 0..107;
	print "\e[m\n"
}' >/tmp/colors

./console >pictures/app.log 2>&1 &
console=$!
sleep 12
tell 'tell process "console" to set position of window 1 to {62, 69}'
type "ls /"; enter
picture command
touch "/tmp/try it.sh"; chmod +x "/tmp/try it.sh"
for i in 1 2 3 4 5 6 7 8 9; do printf '\e]8;;file:///tmp/try%%20it.sh\a%s a link to a program, to click\e]8;;\a\n' $i; done >/tmp/links
type "cat /tmp/links"; enter; sleep 1
film film-dialog click 200 235
picture dialog
escape
type t command; sleep 2
mkdir -p /tmp/project
type "cd /tmp/project"; enter; sleep 1
type "cat /tmp/colors"; enter
picture tabs
type f command; type "abc"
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
type l command; type "/"
picture address
escape; escape
film film-palette palette
escape
film film-sessions click 177 95
escape
film film-find type f command
escape
# Its window comes up over the console's, and has its own frame.
type , command
picture settings
osascript -e 'tell application "System Events" to tell process "console" to get {name, position, size} of every window'
settings=$(osascript -e 'tell application "System Events" to tell process "console" to get position of window "Settings"' | tr -d ,)
at() { click $((${settings% *} + $1)) $((${settings#* } + $2)); }
# group clicks on one of the list down the side, counted from 0.
case $(sw_vers -productVersion) in
1[0-5].*) group() { at 90 $((51 + 28 * $1)); } ;;
*) group() { at 90 $((65 + 32 * $1)); } ;;
esac
group 1
picture settings-text
group 2
picture settings-colors
group 4
picture settings-status
film film-switch at 632 128
film film-select at 555 91
picture select
escape
type w command
osascript -e 'tell application "Finder" to activate'
picture unfocused
# Dark by the settings, though the system is light: the window's own parts too.
set=~/Library/Application\ Support/raggedy-console/settings.json
mv "$set" /tmp/settings.json 2>/dev/null || true
echo '{"appearance": "dark", "alwaysShowTabBar": true}' >"$set"
tell 'set frontmost of process "console" to true'
picture set-dark
rm "$set"; mv /tmp/settings.json "$set" 2>/dev/null || true
osascript -e 'tell application "Finder" to activate'; sleep 1
tell 'set frontmost of process "console" to true'
tell 'tell appearance preferences to set dark mode to true'
picture tabs-dark
type f command; type "abc"
picture find-dark
escape
palette
picture palette-dark
escape
type , command
picture settings-dark
type w command
# A program's own word for the user having chosen another accent color.
defaults write -g AppleAccentColor -int 5
osascript -l JavaScript -e 'ObjC.import("Foundation")
	for (const name of ["AppleColorPreferencesChangedNotification", "AppleAquaColorVariantChanged"])
		$.NSDistributedNotificationCenter.defaultCenter.postNotificationNameObject(name, $())'
picture accent
kill $console
./console >>pictures/app.log 2>&1 &
console=$!
sleep 5
type l command
picture accent-again
escape
type "nano"; enter
picture nano
kill $console
cat pictures/app.log

within 120 swift cmd/console/app/testdata/appkit.swift pictures
swiftc -o /tmp/form -framework SwiftUI cmd/console/app/testdata/form.swift && {
	/tmp/form &
	form=$!
	sleep 3
	picture form
	click 452 285
	picture form-select
	escape
	click 216 554 # its title bar
	click 206 608
	picture popup-appkit
	escape
	click 206 658
	picture popup-swiftui
	escape
	kill $form
}
swiftc -o /tmp/controls cmd/console/app/testdata/controls.swift
/tmp/controls cmd/console/app/testdata/controls.html &
controls=$!
sleep 4
picture controls
n=0
# A list, a datalist, a file, a date and a color, whose panel stays.
for at in "130 27" "465 163" "420 129" "410 61" "405 95"; do
	n=$((n + 1))
	click $((60 + ${at% *})) $((60 + 28 + ${at#* }))
	picture controls-$n
	escape
	click 560 440; sleep 1
done
kill $controls
kill $retina

# Theirs is bash's, which has to be a newer one than a Mac's.
HOMEBREW_NO_AUTO_UPDATE=1 brew install -q bash fish
go test -tags purego ./cmd/console/app
app=$?
go test -timeout 4m -tags nowails ./... && exit $app
