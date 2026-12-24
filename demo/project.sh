# Makes the demo's project and its history in $1. Everyone in it is invented.
set -e
mkdir -p "$1"; cd "$1"; export HOME="$2" GIT_CONFIG_GLOBAL=/dev/null
git init -q -b main .
cat > go.mod <<'X'
module example.com/router

go 1.24
X
cat > Makefile <<'X'
test:
	@go test -count=1 -v ./...
X
cat > router.go <<'X'
// Package router finds the page for a path.
package router

import "path"

// A Router has a page for each path.
type Router struct{ routes map[string]string }

// Handle gives a path its page.
func (r *Router) Handle(p, page string) {
	r.routes[path.Clean(p)] = page
}

// Match is the page for a path, or "" if there's none.
func (r *Router) Match(p string) string {
	return r.routes[p]
}
X
cat > router_test.go <<'X'
package router

import (
	"fmt"
	"testing"
	"time"
)

func TestMatch(t *testing.T) {
	r := &Router{routes: map[string]string{}}
	for i := range 240 {
		r.Handle(fmt.Sprintf("/users/%d", i), "user")
	}
	for i := range 240 {
		path := fmt.Sprintf("/users/%d", i)
		if i == 171 {
			path += "/"
		}
		t.Run(path[1:], func(t *testing.T) {
			time.Sleep(4 * time.Millisecond)
			if page := r.Match(path); page != "user" {
				t.Errorf("no page for %s", path)
			}
		})
	}
}
X
echo "# router" > README.md
names=("Ada Moreno" "Jun Park" "Priya Nair" "Tomas Lind")
verbs=(Fix Add Test Simplify Document Rename Speed\ up Remove); things=("the route table" "path parameters" "trailing slashes" "the 404 page" "nested routers" "wildcards" "method checks" "the benchmarks" "error messages")
git add -A
for i in $(seq 1 260); do
  n=${names[$((i*7%4))]}; e="$(echo $n | cut -d' ' -f1 | tr A-Z a-z)@example.com"
  d="$((1735000000 + i*86000 + i*i*37%50000)) +0000"
  GIT_AUTHOR_NAME=$n GIT_AUTHOR_EMAIL=$e GIT_COMMITTER_NAME=$n GIT_COMMITTER_EMAIL=$e GIT_AUTHOR_DATE=$d GIT_COMMITTER_DATE=$d git commit -q --allow-empty -m "${verbs[$((i*5%8))]} ${things[$((i*7%9))]}"
done
