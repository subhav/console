// What both have to work with: sessions, a sidebar's rows, and the window around them.
import {html, render} from "lit"; import {symbol, ring} from "/src/icons.js";
export const q = new URLSearchParams(location.search);
document.documentElement.classList.add("app-window", "own", ...(q.get("look") ?? "gnome").split("-"));
const text = {cache: "> ls\n< cache.go  cache_test.go  web\n\ncache >", fix: "Cached entries never expire. Can you find out why, and fix it?", test: "> go test ./...\n< --- FAIL: TestReopen (0.02s)\nx exit 1\n\nstore >", logs: "> tail -f log\n< listening on :8080\n\nlogs >", npm: "> npm run dev\n< ready in 312 ms"};
export const SESSIONS = Object.fromEntries([["cache", "cache", ""], ["fix", "Fix cache expiry", "asking"], ["test", "go test ./...", "failed"], ["logs", "logs", ""], ["npm", "npm run dev", "busy"]].map(([id, label, state]) => [id, {id, label, state, description: ""}]));
window.loads = {};
/** A session's view, that says if it's loaded again. */
export function view(id) { const el = document.createElement("div"); el.className = "view"; el.tabIndex = 0; el.id = "view-" + id; const f = document.createElement("iframe"); f.srcdoc = `<body style="margin:0;font:13px monospace;white-space:pre-wrap">${text[id].replace(/</g, "&lt;")}`; f.addEventListener("load", () => loads[id] = (loads[id] ?? 0) + 1); el.append(f); return el; }
export function rows(ids, press) { render(html`<b>Not in this window</b>${ids.map((id) => html`<div class="row" id="row-${id}" @pointerdown=${(e) => press(e, id)}>${SESSIONS[id].state === "busy" ? ring : symbol("console")} ${SESSIONS[id].label}</div>`)}`, document.querySelector("#side")); }
