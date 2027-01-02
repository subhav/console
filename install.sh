#!/bin/sh
# Builds the console and installs it for you alone: on Linux, as
# ~/.local/bin/console and among the desktop's apps; in WSL or Git Bash, as the
# Windows app.
# Run it again to update it, even while it's open: open windows stay as they are.
set -e
cd "$(dirname "$0")"
export CGO_ENABLED=0

install_linux() {
	bin=$HOME/.local/bin/console
	share=${XDG_DATA_HOME:-$HOME/.local/share}
	go build -tags purego -o "$bin" ./cmd/console
	install -Dm644 web/static/icon.svg "$share/icons/hicolor/scalable/apps/raggedy-console.svg"
	mkdir -p "$share/applications"
	cat > "$share/applications/raggedy-console.desktop" <<-END
		[Desktop Entry]
		Type=Application
		Name=Raggedy Console
		Comment=A terminal that works like a notebook
		Exec="$bin"
		Icon=raggedy-console
		Categories=System;
		Keywords=terminal;shell;command;prompt;
		StartupWMClass=raggedy-console
	END
	echo "Installed $bin"
}

# The app, and the consoles it runs in WSL and on Windows, in a folder.
install_windows() {
	dir=$1/raggedy-console
	linux=console-linux-$(go env GOARCH)
	mkdir -p "$dir"
	GOOS=windows go build -ldflags=-H=windowsgui -o "$dir/new-console.exe" ./cmd/console
	# The same, as a program that may have a console: for sessions on Windows itself.
	GOOS=windows go build -tags nowails -o "$dir/new-console.com" ./cmd/console
	# Which needs Microsoft's console beside it.
	go generate ./internal/conpty
	for name in conpty.dll OpenConsole.exe; do cp "internal/conpty/$(go env GOARCH)/$name" "$dir/new-$name"; done
	GOOS=linux go build -o "$dir/new-$linux" ./cmd/console

	# Windows won't have a running program overwritten or deleted, but it may be
	# renamed. The old ones go the next time, once they aren't running.
	rm -f "$dir"/old-* 2>/dev/null || true
	for name in console.exe console.com conpty.dll OpenConsole.exe "$linux"; do
		if [ -e "$dir/$name" ]; then mv "$dir/$name" "$dir/old-$$-$name"; fi
		mv "$dir/new-$name" "$dir/$name"
	done
	echo "Installed $dir/console.exe"
}

case $(uname -sr) in
*[Mm]icrosoft*) install_windows "$(wslpath "$(cmd.exe /c 'echo %LOCALAPPDATA%' 2>/dev/null | tr -d '\r' | tail -n 1)")" ;;
MINGW* | MSYS* | CYGWIN*) install_windows "$(cygpath -m "$LOCALAPPDATA")" ;; # for go too, which is Windows'
*) install_linux ;;
esac
