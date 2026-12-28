import {html, nothing} from "lit";
import {TabStripElement} from "/src/tab-strip.js";
import {keepFocus} from "/src/buttons.js";
import {SESSIONS, view, rows} from "./common.js";
// --- counted from here
/** How near an edge of a pane, as a part of it, a drop splits it there. */
const EDGE = 0.25;
const GAP = 1, MIN = 120;
/** How near the edge of them all, in px, a drop goes beside them all. */
const OUTER = 40;

/** A pane's tabs, any of which can be taken out of them. */
class Strip extends TabStripElement {
    constructor(on) {
        super(undefined, undefined, on);
    }

    /** With one tab it's still shown, if there are other panes: draw() says. */
    updated() {}

    pointerMoved(e) {
        super.pointerMoved(e);
        const {left, right} = this.getBoundingClientRect();
        if (this.drag?.moving && (e.clientX < left || e.clientX > right)) this.drag.out = true;
        if (this.drag?.moving) this.on.drag(this.drag.out ? this.drag.tab : null, e);
    }

    release(dropped, e) {
        const {drag} = this;
        if (drag?.out && drag.moving) {
            this.drag = null;
            this.requestUpdate();
            this.on.drop(dropped ? drag.tab : null, e);
        } else super.release(dropped, e);
    }

    render() {
        return html`<div class="strip ${this.drag?.moving ? "dragging" : ""}" role="tablist" @mousedown=${keepFocus}>
            ${this.tabs.map((tab, i) => this.renderTab(tab, i))}</div>`;
    }
}
customElements.define("rag-strip", Strip);

/**
 * Panes of tabs, side by side or one over another: a tree, whose leaves are
 * panes. Views stay where they are in the page, each put over its pane.
 */
export class Workspace {
    constructor(el, viewOf, putAside) {
        this.el = el;
        this.viewOf = viewOf;
        this.putAside = putAside;
        this.mark = document.createElement("div");
        this.mark.className = "mark";
        this.ghost = document.createElement("div");
        this.ghost.className = "ghost";
        el.append(this.mark);
        document.body.append(this.ghost);
        this.root = this.pane([]);
        this.focus = this.root;
        new ResizeObserver(() => this.draw()).observe(el);
        el.addEventListener("focusin", (e) => {
            this.focus = this.panes().find((p) => p.front?.view === e.target.closest(".view")) ?? this.focus;
            this.draw();
        });
    }

    pane(tabs) {
        const pane = {tabs, front: tabs[0], rect: null, strip: null};
        pane.strip = new Strip({
            show: (tab) => this.show(tab),
            close: (tab) => this.take(tab),
            move: (tab, to) => {
                pane.tabs.splice(pane.tabs.indexOf(tab), 1);
                pane.tabs.splice(to, 0, tab);
                this.draw();
            },
            menu() {},
            drag: (tab, e) => this.drag(tab, e),
            drop: (tab, e) => this.drop(tab, e),
        });
        this.el.append(pane.strip);
        return pane;
    }

    panes(node = this.root) {
        return node.split ? [...this.panes(node.a), ...this.panes(node.b)] : [node];
    }

    parent(child, node = this.root) {
        if (!node.split) return null;
        return node.a === child || node.b === child ? node : this.parent(child, node.a) ?? this.parent(child, node.b);
    }

    replace(node, by) {
        const parent = this.parent(node);
        if (!parent) this.root = by;
        else if (parent.a === node) parent.a = by;
        else parent.b = by;
    }

    show(tab) {
        this.focus = this.panes().find((p) => p.tabs.includes(tab));
        this.focus.front = tab;
        this.draw();
        tab.view.focus();
    }

    /** Puts a tab in a pane, or in a new one at an edge of it. */
    put(tab, pane = this.focus, edge = "", at = pane.tabs?.length) {
        if (edge && pane.tabs?.length === 1 && pane.tabs[0] === tab) return;
        this.take(tab, pane);
        tab.view ??= this.viewOf(tab);
        this.el.append(tab.view.isConnected ? "" : tab.view);
        if (edge) {
            const made = this.pane([tab]), first = edge === "left" || edge === "top";
            this.replace(pane, {split: edge === "left" || edge === "right" ? "row" : "column", at: 0.5, a: first ? made : pane, b: first ? pane : made, handle: null});
        } else pane.tabs.splice(at, 0, tab);
        this.show(tab);
    }

    /** Takes a tab out, and its pane if that's empty, unless it's to be kept. */
    take(tab, keep) {
        const pane = this.panes().find((p) => p.tabs.includes(tab));
        if (!pane) return;
        const i = pane.tabs.indexOf(tab);
        pane.tabs.splice(i, 1);
        if (pane.front === tab) pane.front = pane.tabs[Math.min(i, pane.tabs.length - 1)];
        const parent = this.parent(pane);
        if (!pane.tabs.length && pane !== keep && parent) {
            this.replace(parent, parent.a === pane ? parent.b : parent.a);
            pane.strip.remove();
            parent.handle?.remove();
            if (this.focus === pane) this.focus = this.panes()[0];
        }
        this.draw();
    }

    /** Where a tab let go there would go. */
    target(e) {
        const box = this.el.getBoundingClientRect(), x = e.clientX - box.x, y = e.clientY - box.y;
        const pane = this.panes().find(({rect: r}) => x >= r.x && x < r.x + r.w + GAP && y >= r.y && y < r.y + r.h + GAP);
        if (!pane) return null;
        const {rect: r} = pane, top = pane.strip.offsetHeight;
        if (y < r.y + top || !pane.tabs.length) {
            const over = [...pane.strip.querySelectorAll(".tab")].findIndex((t) => e.clientX < t.getBoundingClientRect().x + t.offsetWidth / 2);
            return {pane, edge: "", at: over < 0 ? pane.tabs.length : over, mark: {...r, h: top}};
        }
        const ends = [[x, "left"], [box.width - x, "right"], [box.height - y, "bottom"]].sort((a, b) => a[0] - b[0])[0];
        if (this.root.split && ends[0] < OUTER) return {pane: this.root, edge: ends[1], mark: half({x: 0, y: 0, w: box.width, h: box.height}, ends[1])};
        const across = (x - r.x) / r.w, down = (y - r.y - top) / (r.h - top);
        const [near, edge] = [[across, "left"], [1 - across, "right"], [down, "top"], [1 - down, "bottom"]].sort((a, b) => a[0] - b[0])[0];
        if (near > EDGE) return {pane, edge: "", mark: r};
        return {pane, edge, mark: half(r, edge)};
    }

    drag(tab, e) {
        const to = tab && this.target(e);
        this.mark.style.display = to ? "block" : "none";
        if (to) place(this.mark, to.mark);
        this.ghost.textContent = tab?.label ?? "";
        this.ghost.style.cssText = tab ? `display: block; left: ${e.clientX + 8}px; top: ${e.clientY + 8}px` : "";
    }

    drop(tab, e) {
        this.drag(null, e);
        if (!tab) return;
        const to = this.target(e);
        if (to) this.put(tab, to.pane, to.edge, to.at);
        else if (this.putAside(tab, e)) this.take(tab);
    }

    handle(node) {
        const el = document.createElement("div");
        el.className = `divider ${node.split === "row" ? "beside" : "below"}`;
        el.addEventListener("pointerdown", (e) => el.setPointerCapture(e.pointerId));
        el.addEventListener("pointermove", (e) => {
            if (!el.hasPointerCapture(e.pointerId)) return;
            const box = this.el.getBoundingClientRect(), {x, y, w, h} = node.rect, row = node.split === "row";
            const size = row ? w : h, at = row ? e.clientX - box.x - x : e.clientY - box.y - y;
            node.at = Math.max(MIN, Math.min(size - MIN, at)) / size;
            this.draw();
        });
        this.el.append(el);
        return el;
    }

    draw(node = this.root, rect = {x: 0, y: 0, w: this.el.clientWidth, h: this.el.clientHeight}) {
        node.rect = rect;
        const {x, y, w, h} = rect;
        if (node.split) {
            const row = node.split === "row", first = Math.round((row ? w : h) * node.at);
            node.handle ??= this.handle(node);
            place(node.handle, row ? {x: x + first, y, w: GAP, h} : {x, y: y + first, w, h: GAP});
            this.draw(node.a, row ? {...rect, w: first} : {...rect, h: first});
            this.draw(node.b, row ? {...rect, x: x + first + GAP, w: w - first - GAP} : {...rect, y: y + first + GAP, h: h - first - GAP});
            return;
        }
        const {strip} = node, top = this.root === node && node.tabs.length < 2 ? 0 : strip.offsetHeight || 36;
        strip.tabs = [...node.tabs];
        strip.front = node.front;
        strip.requestUpdate();
        strip.style.visibility = top ? "" : "hidden";
        strip.classList.toggle("other", node !== this.focus);
        Object.assign(strip.style, {left: `${x}px`, top: `${y}px`, width: `${w}px`});
        for (const tab of node.tabs) {
            tab.view.hidden = tab !== node.front;
            place(tab.view, {x, y: y + top, w, h: h - top});
        }
    }

    save(node = this.root) {
        return node.split ? {split: node.split, at: node.at, a: this.save(node.a), b: this.save(node.b)}
            : {tabs: node.tabs.map((t) => t.id), front: node.front?.id};
    }

    restore(saved, tabOf) {
        const make = (s) => {
            if (s.split) return {split: s.split, at: s.at, a: make(s.a), b: make(s.b), handle: null};
            const pane = this.pane(s.tabs.map(tabOf));
            pane.front = pane.tabs.find((t) => t.id === s.front);
            for (const tab of pane.tabs) {
                tab.view ??= this.viewOf(tab);
                if (!tab.view.isConnected) this.el.append(tab.view); // moved, it'd load again
            }
            return pane;
        };
        for (const pane of this.panes()) pane.strip.remove();
        this.root = make(saved);
        this.focus = this.panes()[0];
        this.draw();
    }
}

/** The half of a rectangle at an edge of it. */
function half(r, edge) {
    if (edge === "left" || edge === "right") return {...r, w: r.w / 2, x: edge === "left" ? r.x : r.x + r.w / 2};
    return {...r, h: r.h / 2, y: edge === "top" ? r.y : r.y + r.h / 2};
}

function place(el, {x, y, w, h}) {
    Object.assign(el.style, {left: `${x}px`, top: `${y}px`, width: `${w}px`, height: `${h}px`});
}
// --- to here; the sidebar, for both:
let aside = ["logs", "npm"];
const over = (e) => e.clientX < 200;
const work = window.work = new Workspace(document.querySelector("#work"), (t) => view(t.id), (tab, e) => over(e) && (aside.push(tab.id), side(), true));
function side() {
    rows(aside, (e, id) => {
        const el = e.currentTarget; el.setPointerCapture(e.pointerId);
        el.onpointermove = (e) => work.drag(SESSIONS[id], e);
        el.onpointerup = (e) => { el.onpointermove = el.onpointerup = null; const to = work.target(e); work.drag(null, e); if (to) { aside = aside.filter((i) => i !== id); side(); work.drop(SESSIONS[id], e); } };
    });
}
side();
for (const id of ["cache", "fix", "test"]) work.put(SESSIONS[id]);
window.state = () => ({layout: work.save(), aside}); window.ready = true;
