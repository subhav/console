#!/bin/bash
# Records the demo with the console in a checkout, into a new folder:
#   bash demo/run.sh ~/console /tmp/demo
# With EXTENDED=1, with the scenes on editing and answering programs too.
# With STILLS=1, takes a picture of each step instead.
set -e
demo=$(cd "$(dirname "$0")" && pwd)
export WEB=$(cd "$1/web" && pwd) DEMO=$demo SHELL=/bin/bash
mkdir "$2"
export OUT=$(cd "$2" && pwd)
cd "$WEB"
node --test "$demo/demo.mjs" </dev/null
[ "$STILLS" ] || python3 "$demo/cut.py" "$OUT" "$OUT/demo.mp4"
