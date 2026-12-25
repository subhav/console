// Tries what a Mac's web view can show of the system's look, for mac_test.sh to
// take pictures of: swift lab.swift PICTURES
import AppKit
import WebKit

let pictures = CommandLine.arguments[1]
let app = NSApplication.shared
app.setActivationPolicy(.regular)
app.finishLaunching()

func shot(_ name: String) {
    let p = Process()
    p.executableURL = URL(fileURLWithPath: "/usr/sbin/screencapture")
    p.arguments = ["-x", "\(pictures)/lab-\(name).png"]
    try? p.run()
    p.waitUntilExit()
}
func wait(_ s: Double) {
    let end = Date(timeIntervalSinceNow: s)
    while let e = app.nextEvent(matching: .any, until: end, inMode: .default, dequeue: true) { app.sendEvent(e) }
}

let effects = ["glass-material", "glass-material-clear", "glass-material-subdued", "glass-material-media-controls", "blur-material-thin", "blur-material", "blur-material-chrome"]
let html = """
<style>
:root { color-scheme: light dark; } body { margin: 0; font: 13px -apple-system; background: Canvas; color: CanvasText; }
.row { position: absolute; left: 10px; display: flex; gap: 10px; align-items: center; height: 36px; }
.b { width: 36px; height: 36px; border-radius: 18px; display: grid; place-items: center; }
.w { width: 220px; }
\(effects.enumerated().map { ".e\($0.offset) { -apple-visual-effect: -apple-system-\($0.element); }" }.joined(separator: "\n"))
pre { font: 13px ui-monospace; margin: 0; }
</style>
<div style="position:absolute;left:0;top:0;width:430px;background:Canvas"></div>
<pre id=t style="position:absolute;left:450px;top:0"></pre>
<div style="position:absolute;left:700px;top:0;width:200px;height:400px;background:linear-gradient(90deg,#36f,#f63)"></div>
\(effects.indices.map { i in [10, 460, 700].map { x in "<div class=row style='top:\(20 + i * 50)px;left:\(x)px'><div class='b e\(i)'>+</div>\(x == 700 ? "" : "<div class='b w e\(i)'>\(effects[i])</div>")</div>" }.joined() }.joined())
<div style="position:absolute;left:10px;top:390px"><button>Button</button> <input type=search placeholder=Search> <select><option>Select</select> <input type=checkbox checked> <progress value=.5></progress> <button disabled>Disabled</button> <input type=submit value=Submit></div>
<script>t.textContent = Array.from({length: 24}, (_, i) => "drwxr-xr-x 12 root wheel " + i).join("\\n")</script>
"""
let ask = """
(() => {
  const out = {supports: {}, colors: {}, fonts: {}};
  for (const e of \(effects)) out.supports[e] = CSS.supports("-apple-visual-effect", "-apple-system-" + e);
  const el = document.body.appendChild(document.createElement("i"));
  for (const c of ["AccentColor","AccentColorText","Highlight","HighlightText","Canvas","CanvasText","Field","ButtonFace","ButtonText","ButtonBorder","GrayText","SelectedItem","SelectedItemText","LinkText","Menu","MenuText","WindowText","ActiveBorder","-apple-system-label","-apple-system-secondary-label","-apple-system-tertiary-label","-apple-system-quaternary-label","-apple-system-text-background","-apple-system-control-background","-apple-system-window-background","-apple-system-under-page-background","-apple-system-separator","-apple-system-grid","-apple-system-control-accent","-apple-system-selected-content-background","-apple-system-unemphasized-selected-content-background","-apple-system-selected-text-background","-apple-system-unemphasized-selected-text-background","-apple-system-placeholder-text","-apple-system-find-highlight-background","-apple-system-container-border","-apple-system-header-text","-apple-system-red","-apple-system-orange","-apple-system-yellow","-apple-system-green","-apple-system-blue","-apple-system-purple","-apple-system-gray","-webkit-focus-ring-color"]) {
    el.style.color = ""; el.style.color = c; out.colors[c] = el.style.color ? getComputedStyle(el).color : "no";
  }
  for (const f of ["caption","menu","message-box","small-caption","status-bar","-apple-system-body","-apple-system-headline"]) { el.style.font = ""; el.style.font = f; const s = getComputedStyle(el); out.fonts[f] = [s.fontSize, s.fontWeight, s.fontFamily].join(" "); }
  return JSON.stringify(out, null, 1);
})()
"""

let window = NSWindow(contentRect: NSRect(x: 60, y: 200, width: 900, height: 440), styleMask: [.titled, .closable, .resizable, .miniaturizable], backing: .buffered, defer: false)
window.title = "Lab"
for system in [false, true] {
    let view = WKWebView(frame: window.contentView!.bounds)
    if system {
        let set = Selector(("_setUseSystemAppearance:"))
        print("_setUseSystemAppearance:", view.responds(to: set))
        typealias Set = @convention(c) (AnyObject, Selector, Bool) -> Void
        unsafeBitCast(view.method(for: set), to: Set.self)(view, set, true)
    }
    view.autoresizingMask = [.width, .height]
    window.contentView!.subviews.forEach { $0.removeFromSuperview() }
    window.contentView!.addSubview(view)
    window.makeKeyAndOrderFront(nil)
    app.activate(ignoringOtherApps: true)
    for dark in [false, true] {
        app.appearance = NSAppearance(named: dark ? .darkAqua : .aqua)
        view.loadHTMLString(html, baseURL: nil)
        wait(3)
        let name = (system ? "system" : "plain") + (dark ? "-dark" : "")
        shot(name)
        view.evaluateJavaScript(ask) { r, e in print("==", name, r ?? e ?? "") }
        wait(0.3)
    }
}
app.appearance = NSAppearance(named: .aqua)

// Lists that scroll: on macOS 15 a second, small thumb is drawn beside the bar's.
let lists = """
<style>body { margin: 0; font: 13px -apple-system; background: linear-gradient(90deg,#fc8,#8cf); height: 440px; }
.p { position: fixed; box-sizing: border-box; inset: 20px auto auto auto; margin: 0; padding: 0; border: 1px solid #999; width: 106px; height: 300px; overflow: hidden; display: flex; flex-direction: column; background: rgb(255 255 255/80%); border-radius: 8px }
.l { overflow-y: auto; padding: 4px } .r { padding: 5px 10px; line-height: 20px } .r:first-child { background: #07f; color: #fff }
</style>
<div class=p style="left:5px">auto<div class=l style=""></div></div>
<div class=p style="left:116px">x hidden<div class=l style="overflow-x:hidden"></div></div>
<div class=p style="left:227px">scroll<div class=l style="overflow-y:scroll"></div></div>
<div class=p style="left:338px">no pad<div class=l style="padding:0"></div></div>
<div class=p style="left:449px">layer<div class=l style="will-change:transform"></div></div>
<div class=p style="left:560px">gutter<div class=l style="scrollbar-gutter:stable"></div></div>
<div class=p style="left:671px">thin<div class=l style="scrollbar-width:thin"></div></div>
<div class=p style="left:782px">colors<div class=l style="scrollbar-color:#888 transparent"></div></div>
<script>for (const l of document.querySelectorAll(".l")) l.innerHTML = Array.from({length: 20}, (_, i) => "<div class=r>Row " + i + "</div>").join("");</script>
"""
for system in [false, true] {
    let view = WKWebView(frame: window.contentView!.bounds)
    if system {
        let set = Selector(("_setUseSystemAppearance:"))
        typealias Set = @convention(c) (AnyObject, Selector, Bool) -> Void
        unsafeBitCast(view.method(for: set), to: Set.self)(view, set, true)
    }
    window.contentView!.subviews.forEach { $0.removeFromSuperview() }
    window.contentView!.addSubview(view)
    view.loadHTMLString(lists, baseURL: nil)
    wait(3)
    shot("lists" + (system ? "-system" : ""))
}

// AppKit's own, to compare with.
final class Bar: NSObject, NSToolbarDelegate {
    let ids = ["a", "b", "s", "c", "d"].map { NSToolbarItem.Identifier($0) }
    func toolbarAllowedItemIdentifiers(_ t: NSToolbar) -> [NSToolbarItem.Identifier] { ids + [.flexibleSpace, .space] }
    func toolbarDefaultItemIdentifiers(_ t: NSToolbar) -> [NSToolbarItem.Identifier] { [ids[0], .space, ids[1], .flexibleSpace, ids[2], ids[3], ids[4]] }
    func toolbar(_ t: NSToolbar, itemForItemIdentifier id: NSToolbarItem.Identifier, willBeInsertedIntoToolbar: Bool) -> NSToolbarItem? {
        if id.rawValue == "s" { return NSSearchToolbarItem(itemIdentifier: id) }
        let item = NSToolbarItem(itemIdentifier: id)
        item.image = NSImage(systemSymbolName: ["a": "square.on.square", "b": "plus", "c": "magnifyingglass", "d": "ellipsis"][id.rawValue]!, accessibilityDescription: nil)
        item.isBordered = true
        item.target = app
        item.action = #selector(NSApplication.hide(_:))
        return item
    }
}
let bar = Bar()
func native(_ title: String) -> NSWindow {
    let w = NSWindow(contentRect: NSRect(x: 60, y: 200, width: 900, height: 440), styleMask: [.titled, .closable, .resizable, .miniaturizable, .fullSizeContentView], backing: .buffered, defer: false)
    let t = NSToolbar(identifier: "t")
    t.delegate = bar
    t.displayMode = .iconOnly
    w.toolbar = t
    w.toolbarStyle = .unified
    w.title = title
    w.titleVisibility = .hidden
    w.tabbingMode = .preferred
    let text = NSTextView.scrollableTextView()
    (text.documentView as! NSTextView).string = (0..<80).map { "drwxr-xr-x 12 root wheel \($0)" }.joined(separator: "\n")
    w.contentView = text
    return w
}
window.orderOut(nil)
let one = native("project - zsh")
one.makeKeyAndOrderFront(nil)
wait(1); shot("native")
one.addTabbedWindow(native("console - zsh"), ordered: .above)
one.addTabbedWindow(native("notes - fish"), ordered: .above)
one.makeKeyAndOrderFront(nil)
wait(1); shot("native-tabs")
app.appearance = NSAppearance(named: .darkAqua)
wait(1); shot("native-tabs-dark")
app.appearance = NSAppearance(named: .aqua)
let alert = NSAlert()
alert.alertStyle = .warning
alert.messageText = "Open “deploy.sh”?"
alert.informativeText = "This is a program, and opening it could run it.\n\n/home/me/project/deploy.sh"
alert.addButton(withTitle: "Cancel").keyEquivalent = ""
alert.addButton(withTitle: "Open").keyEquivalent = ""
for dark in [false, true] {
    app.appearance = NSAppearance(named: dark ? .darkAqua : .aqua)
    Timer.scheduledTimer(withTimeInterval: 1, repeats: false) { _ in shot("native-alert" + (dark ? "-dark" : "")); app.abortModal() }.tolerance = 0
    RunLoop.main.add(Timer(timeInterval: 1, repeats: false) { _ in shot("native-alert" + (dark ? "-dark" : "")); app.abortModal() }, forMode: .modalPanel)
    alert.runModal()
    alert.window.orderOut(nil)
    wait(0.5)
}
app.appearance = NSAppearance(named: .aqua)
alert.beginSheetModal(for: one) { _ in }
wait(1.5); shot("native-sheet")
one.endSheet(alert.window)
let other = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 200, height: 80), styleMask: [.titled], backing: .buffered, defer: false)
other.makeKeyAndOrderFront(nil)
wait(1); shot("native-unfocused")
app.appearance = NSAppearance(named: .darkAqua)
wait(1); shot("native-unfocused-dark")
app.appearance = NSAppearance(named: .aqua)
other.orderOut(nil)
one.makeKeyAndOrderFront(nil)
let menu = NSMenu()
for (t, k) in [("New Tab", "t"), ("New Window", "n"), ("", ""), ("Find…", "f"), ("Show Variables", "")] {
    if t == "" { menu.addItem(.separator()); continue }
    let i = menu.addItem(withTitle: t, action: #selector(NSApplication.hide(_:)), keyEquivalent: k); i.target = app
}
RunLoop.main.add(Timer(timeInterval: 1, repeats: false) { _ in shot("native-menu"); menu.cancelTracking() }, forMode: .eventTracking)
menu.popUp(positioning: nil, at: NSPoint(x: 700, y: 380), in: one.contentView)
