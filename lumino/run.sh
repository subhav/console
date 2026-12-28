#!/bin/bash
# Runs the same drags on a small workspace of ours, and on one with Lumino:
#   bash lumino/run.sh ~/console /tmp/lumino
# Pictures go in the second folder. Needs node, npm and Playwright.
set -e
here=$(cd "$(dirname "$0")" && pwd)
web=$(cd "$1/web" && pwd)
mkdir -p "$2/spike"
cd "$2"
cp "$here"/*.js "$here"/*.css spike/
cp "$here/run.mjs" .
[ -f package.json ] || npm init -y >/dev/null
npm install --silent --ignore-scripts @lumino/widgets@2.11.0 esbuild
cat > lumino.js <<'END'
export {DockPanel, FocusTracker, TabBar, Widget} from "@lumino/widgets";
export {Drag} from "@lumino/dragdrop";
export {MimeData} from "@lumino/coreutils";
export {h} from "@lumino/virtualdom";
export {MessageLoop} from "@lumino/messaging";
END
node_modules/.bin/esbuild lumino.js --bundle --minify --format=esm --outfile=spike/lumino.js --log-level=error
cat node_modules/@lumino/{dragdrop,widgets}/style/*.css | grep -v @import > spike/lumino.css
# Our style sheets, with Lumino's names beside ours.
for sheet in window platform/windows platform/gnome platform/mac; do
    sed -E 's/rag-tabs/:is(rag-tabs, rag-strip, .lm-TabBar)/g; s/\.strip\b/:is(.strip, .lm-TabBar-content)/g' \
        "$web/static/$sheet.css" > "spike/$(basename $sheet).css"
done
for version in ours theirs; do
    cat > spike/$version.html <<END
<!DOCTYPE html><html><head><meta charset="utf-8"><base href="/spike/">
$(for sheet in /static/app lumino window windows gnome mac common $version; do
    [ $version$sheet = ourslumino ] || echo "<link rel=\"stylesheet\" href=\"$sheet.css\">"; done)
<script type="importmap">{"imports": {"lit": "/vendor/lit.js", "@vendor/codemirror": "/vendor/codemirror.js", "@vendor/modes": "/vendor/modes.js", "@vendor/wails": "/vendor/wails.js", "@vendor/xterm": "/vendor/xterm.js"}}</script>
</head><body><div id="bar">~/project/cache</div><div id="side"></div><div id="work"></div>
<script type="module">import("./$version.js").catch((e) => { window.failed = e.stack; });</script></body></html>
END
done
node run.mjs "$(dirname "$web")"
