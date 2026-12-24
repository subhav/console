// Takes the README's pictures: one window, light and dark, on nothing.
import {execFileSync} from "node:child_process";
import {mkdirSync, mkdtempSync, writeFileSync} from "node:fs";
import {join} from "node:path";
import {test} from "node:test";
const WEB = process.env.WEB, D = process.env.DEMO, OUT = process.env.OUT;
const {startServer, playwright} = await import(`${WEB}/e2e/harness.js`);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
mkdirSync(OUT, {recursive: true});
const W = 1000, H = 452, M = 36;

test("shot", {timeout: 100_000}, async () => {
    const tmp = mkdtempSync("/tmp/console-demo-"), remote = join(tmp, "ada"), bin = join(tmp, "bin"), dir = join(remote, "router");
    mkdirSync(bin); mkdirSync(join(remote, "run"), {recursive: true, mode: 0o700});
    writeFileSync(join(bin, "ssh"), `#!/bin/sh\n[ "$1" = -C ] && shift\nexport HOME=${remote} XDG_RUNTIME_DIR=${remote}/run XDG_CACHE_HOME=${remote}/.cache\ncd && eval "exec $2"\n`, {mode: 0o755});
    const env = {PATH: `${bin}:${process.env.PATH}`, GOCACHE: join(tmp, "gocache"), DISPLAY: "", WAYLAND_DISPLAY: "", VISUAL: "", EDITOR: ""};
    execFileSync("bash", [join(D, "project.sh"), dir, remote], {stdio: "inherit"});
    writeFileSync(join(dir, "Makefile"), "build:\n\t@go list -deps ./... && go build ./...\n\ntest:\n\t@go test -count=1 ./...\n");
    writeFileSync(join(dir, "router_test.go"), `package router

import "testing"

func TestMatch(t *testing.T) {
	r := &Router{routes: map[string]string{}}
	r.Handle("/about", "about")
	r.Handle("/users", "users")

	for p, want := range map[string]string{
		"/about":   "about",
		"/users/":  "users",
		"/missing": "",
	} {
		if got := r.Match(p); got != want {
			t.Errorf("%s: got %q, want %q", p, got, want)
		}
	}
}
`);
    execFileSync("git", ["-c", "user.name=Ada Moreno", "-c", "user.email=ada@example.com", "commit", "-qam", "Build with make"], {cwd: dir});
    writeFileSync(join(dir, "router.go"), execFileSync("git", ["show", "HEAD:router.go"], {cwd: dir}) + "\n// Len is how many paths there are.\nfunc (r *Router) Len() int { return len(r.routes) }\n");
    const {url} = await startServer({env});
    // So that the first make test needn't build.
    try { execFileSync("go", ["test", "./..."], {cwd: dir, env: {...process.env, ...env, HOME: remote}, stdio: "ignore"}); } catch {}
    const browser = await playwright.chromium.launch({args: ["--disable-features=LocalNetworkAccessChecks"]});
    for (const colorScheme of ["light", "dark"]) {
        const context = await browser.newContext({viewport: {width: W + 2 * M, height: H + 2 * M}, deviceScaleFactor: 2, colorScheme});
        await context.addInitScript(() => {
            if (window.top === window) return;
            Object.defineProperty(window, "chrome", {value: {webview: {postMessage() {}}}});
            addEventListener("DOMContentLoaded", () => {
                const s = document.createElement("style");
                s.textContent = `:root{--mono:"JetBrains Mono"!important;--ui:Inter!important;--chrome-font:14px Inter!important} *{font-variant-ligatures:none!important}`;
                document.documentElement.append(s);
            });
            sessionStorage.setItem("platform", "gnome");
            localStorage.setItem("panel-width", "518");
        });
        const server = new URL(url), p = new URLSearchParams(server.hash.slice(1));
        p.delete("app"); p.delete("gtk");
        for (const [k, v] of Object.entries({server: server.host, local: "laptop", host: "devbox", to: "devbox", dir, text: "14"})) p.set(k, v);
        const edge = colorScheme === "dark" ? "rgb(255 255 255/16%)" : "rgb(0 0 0/14%)";
        const stage = `<!DOCTYPE html><style>body{margin:0;background:transparent}div{position:absolute;left:${M}px;top:${M - 10}px;width:${W}px;height:${H}px;border-radius:12px;overflow:hidden;box-shadow:0 0 0 1px ${edge},0 8px 28px rgb(0 0 0/24%)}iframe{border:0;width:100%;height:100%}</style><div><iframe name="w" src="/#${p}"></iframe></div>`;
        await context.route("http://wails.localhost/**", (route) => {
            const path = new URL(route.request().url()).pathname;
            if (path === "/stage") route.fulfill({contentType: "text/html", body: stage});
            else route.fulfill({path: join(WEB, path === "/" ? "index.html" : path)});
        });
        const page = await context.newPage();
        await page.goto("http://wails.localhost/stage");
        const w = page.frameLocator("iframe"), prompt = w.locator(".current .cm-content");
        await prompt.waitFor({timeout: 60_000});
        const idle = () => page.frame("w").waitForFunction(() => !document.querySelector("rag-console").session.running, null, {timeout: 60_000});
        await page.frame("w").evaluate(() => dispatchEvent(new CustomEvent("frame", {detail: {active: true, buttons: ":minimize,maximize,close"}})));
        for (const c of ["git status -s", "make build", "make test"]) {
            await prompt.click(); await page.keyboard.type(c); await page.keyboard.press("Enter"); await sleep(300); await idle();
            if (c === "make build") { await page.keyboard.press("Control+ArrowUp"); await sleep(200); await page.keyboard.press("h"); await page.keyboard.press("Escape"); await sleep(200); }
        }
        await w.locator("a.link", {hasText: "router_test.go"}).last().click();
        await sleep(500);
        await prompt.click();
        await page.keyboard.type("go doc path.Clean | head -n 5");
        await w.locator(".command").last().hover(); await sleep(400);
        await page.screenshot({path: join(OUT, `console-${colorScheme}.png`), omitBackground: true});
        await context.close();
    }
    await browser.close();
});
