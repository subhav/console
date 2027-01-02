// Makes the extension's package (.vsix): npm run package, for this machine,
// or npm run package linux-arm64 darwin-arm64, for others. The client
// (web/) and the server for the platform go in with it.
import {execFileSync} from "node:child_process";
import {cpSync, mkdirSync, readFileSync, rmSync, writeFileSync} from "node:fs";

const root = new URL("..", import.meta.url).pathname;
const targets = process.argv.slice(2);
if (!targets.length) targets.push(`${process.platform}-${process.arch}`);

const out = `${root}out/`;
const FILES = ["extension.js", "console.js", "page.js", "server.js", "webview", "icon.png", "README.md"];
const CLIENT = ["src/console", "src/ui", "vendor", "static/app.css"];

for (const target of targets) {
    const [os, arch] = target.split("-");
    if (!["linux", "darwin"].includes(os)) throw new Error(`${target}: shells run on Linux and macOS`);
    rmSync(out, {recursive: true, force: true});
    mkdirSync(`${out}bin`, {recursive: true});
    for (const f of FILES) cpSync(root + f, out + f, {recursive: true});
    for (const f of CLIENT) cpSync(`${root}../web/${f}`, `${out}web/${f}`, {recursive: true});
    cpSync(`${root}../LICENSE`, `${out}LICENSE`);
    const {scripts, devDependencies, ...manifest} = JSON.parse(readFileSync(`${root}package.json`, "utf8"));
    writeFileSync(`${out}package.json`, JSON.stringify(manifest, null, 2));
    execFileSync("go", ["build", "-C", `${root}..`, "-trimpath", "-ldflags=-s -w", "-o", `${out}bin/console`, "./cmd/console"], {
        stdio: "inherit",
        env: {...process.env, CGO_ENABLED: "0", GOOS: os, GOARCH: arch === "x64" ? "amd64" : arch},
    });
    execFileSync(`${root}node_modules/.bin/vsce`, ["package", "--no-dependencies", "--target", target, "--out", root], {cwd: out, stdio: "inherit"});
}
rmSync(out, {recursive: true, force: true});
