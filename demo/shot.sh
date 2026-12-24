#!/bin/bash
# Takes the README's screenshots, light and dark, with the console in a
# checkout, into a new folder:
#   bash demo/shot.sh ~/console /tmp/shot
set -e
demo=$(cd "$(dirname "$0")" && pwd)
export WEB=$(cd "$1/web" && pwd) DEMO=$demo SHELL=/bin/bash
mkdir "$2"
export OUT=$(cd "$2" && pwd)
cd "$WEB"
node --test "$demo/shot.mjs" </dev/null
