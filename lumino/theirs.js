import {DockPanel, Drag, FocusTracker, MessageLoop, MimeData, TabBar, Widget, h} from "./lumino.js";
import {render} from "lit";
import {ring, symbol} from "/src/icons.js";
import {SESSIONS, view, rows} from "./common.js";
// --- counted from here
const FACTORY = "application/vnd.lumino.widget-factory";

/** Draws tabs as ours are, so that our style sheets fit. */
class Renderer extends TabBar.Renderer {
    closeIconSelector = ".close";

    renderTab(data) {
        const {title, current} = data;
        const {state} = title.dataset;
        return h.li({
            key: this.createTabKey(data), className: `lm-TabBar-tab tab ${current ? "lm-mod-current front" : ""}`,
            title: title.caption, style: this.createTabStyle(data), dataset: title.dataset, ...this.createTabARIA(data),
        },
        // Its elements aren't Lit's, so an icon draws itself.
        h.span({className: `state ${state}`}, {render: (el) => render(state === "busy" ? ring : symbol("console"), el), unrender: (el) => render(null, el)}),
        h.span({className: "label"}, title.label),
        h.button({className: "close"}, {render: (el) => render(symbol("close"), el), unrender: (el) => render(null, el)}));
    }
}
const renderer = new Renderer();

/** A session's view, as Lumino has them. */
class View extends Widget {
    constructor(tab, node) {
        super({node});
        this.tab = tab;
        this.id = tab.id;
        Object.assign(this.title, {label: tab.label, closable: true, dataset: {state: tab.state}});
    }

    onActivateRequest() {
        this.node.focus();
    }

    onCloseRequest() {
        this.parent = null;
    }
}

export class Workspace {
    constructor(el, viewOf, onChange) {
        this.viewOf = viewOf;
        this.views = new Map();
        this.dock = new DockPanel({
            spacing: 1,
            renderer: {
                createTabBar: () => {
                    const bar = new TabBar({renderer, tabsMovable: true, allowDeselect: false});
                    bar.addClass("lm-DockPanel-tabBar");
                    return bar;
                },
                createHandle: () => DockPanel.defaultRenderer.createHandle(),
            },
        });
        this.focus = new FocusTracker();
        this.focus.currentChanged.connect(() => this.changed());
        this.dock.layoutModified.connect(() => {
            this.changed();
            onChange();
        });
        Widget.attach(this.dock, el);
        new ResizeObserver(() => this.dock.fit()).observe(el);
    }

    changed() {
        const bars = [...this.dock.tabBars()];
        // One tab, in one pane, has no strip.
        const alone = bars.length === 1 && bars[0].titles.length < 2;
        for (const bar of bars) {
            bar.setHidden(alone);
            bar.toggleClass("other", !bar.titles.some((t) => t.owner === this.focus.currentWidget));
        }
    }

    widget(tab) {
        let view = this.views.get(tab.id);
        if (!view) {
            view = new View(tab, this.viewOf(tab));
            this.views.set(tab.id, view);
            this.focus.add(view);
        }
        return view;
    }

    put(tab) {
        const view = this.widget(tab);
        this.dock.addWidget(view, {mode: "tab-after", ref: this.focus.currentWidget});
        this.dock.activateWidget(view);
    }

    /** Drags a tab in from outside: over the panel, the drag is Lumino's. */
    dragIn(tab, e, done) {
        const data = new MimeData();
        data.setData(FACTORY, () => this.widget(tab));
        const image = document.createElement("div");
        image.className = "ghost";
        image.style.display = "block";
        image.textContent = tab.label;
        new Drag({mimeData: data, dragImage: image, supportedActions: "move", proposedAction: "move"}).start(e.clientX, e.clientY)
            .then((action) => action === "move" && done());
    }

    /** Lets tabs be dropped on el. */
    dropOut(el, dropped) {
        for (const type of ["lm-dragenter", "lm-dragover", "lm-dragleave", "lm-drop"]) el.addEventListener(type, (e) => {
            if (!e.mimeData.hasData(FACTORY)) return;
            e.preventDefault();
            e.stopPropagation();
            e.dropAction = e.proposedAction;
            if (type !== "lm-drop") return;
            const view = e.mimeData.getData(FACTORY)();
            view.parent = null;
            dropped(view.tab);
        });
    }

    save(area = this.dock.saveLayout().main) {
        return area?.type === "split-area" ? {...area, children: area.children.map((c) => this.save(c))}
            : area && {...area, widgets: area.widgets.map((w) => w.id)};
    }

    restore(saved, tabOf) {
        const make = (a) => a.type === "split-area" ? {...a, children: a.children.map(make)} : {...a, widgets: a.widgets.map((id) => this.widget(tabOf(id)))};
        this.dock.restoreLayout({main: saved && make(saved)});
    }
}
// --- to here; the sidebar, for both:
let aside = ["logs", "npm"];
const work = window.work = new Workspace(document.querySelector("#work"), (t) => view(t.id), () => {});
function side() {
    rows(aside, (e, id) => { e.preventDefault(); work.dragIn(SESSIONS[id], e, () => { aside = aside.filter((i) => i !== id); side(); }); });
}
work.dropOut(document.querySelector("#side"), (tab) => { if (!aside.includes(tab.id)) aside.push(tab.id); side(); });
side();
for (const id of ["cache", "fix", "test"]) work.put(SESSIONS[id]);
window.state = () => ({layout: work.save(), aside}); window.ready = true;
