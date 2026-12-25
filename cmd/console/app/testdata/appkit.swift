// A window of AppKit's own, with what the app's has, for mac_test.sh to take
// pictures of and the app's look to be compared with: swift appkit.swift PICTURES
import AppKit

let app = NSApplication.shared
app.setActivationPolicy(.regular)
app.finishLaunching()

func wait(_ s: Double) {
    let end = Date(timeIntervalSinceNow: s)
    while let e = app.nextEvent(matching: .any, until: end, inMode: .default, dequeue: true) { app.sendEvent(e) }
}
func picture(_ name: String) {
    let p = Process()
    p.executableURL = URL(fileURLWithPath: "/usr/sbin/screencapture")
    p.arguments = ["-x", "\(CommandLine.arguments[1])/appkit-\(name).png"]
    try! p.run()
    p.waitUntilExit()
}
// Films what do does, and what comes of it.
func film(_ name: String, _ act: () -> Void) {
    let p = Process()
    p.executableURL = URL(fileURLWithPath: "/usr/sbin/screencapture")
    p.arguments = ["-x", "-v", "-V", "5", "\(CommandLine.arguments[1])/appkit-film-\(name).mov"]
    try! p.run()
    wait(2)
    act()
    while p.isRunning { wait(0.1) }
}
func mouse(_ type: CGEventType, _ at: NSPoint) {
    let y = NSScreen.screens[0].frame.height - at.y
    CGEvent(mouseEventSource: nil, mouseType: type, mouseCursorPosition: CGPoint(x: at.x, y: y), mouseButton: .left)!.post(tap: .cghidEventTap)
}
func pictures(_ name: String) {
    for (look, suffix) in [(NSAppearance.Name.darkAqua, "-dark"), (.aqua, "")] {
        app.appearance = NSAppearance(named: look)
        wait(1)
        picture(name + suffix)
    }
}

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

let front = native("project - zsh")
front.makeKeyAndOrderFront(nil)
app.activate(ignoringOtherApps: true)
front.addTabbedWindow(native("console - zsh"), ordered: .above)
front.addTabbedWindow(native("notes - fish"), ordered: .above)
front.makeKeyAndOrderFront(nil)
pictures("tabs")

// The window's second button, held for a while; and a popover from it.
let plus = NSPoint(x: front.frame.minX + 167, y: front.frame.maxY - 26)
film("press") {
    mouse(.mouseMoved, plus)
    wait(0.5)
    // The button has this thread to itself until it's let go of.
    DispatchQueue.global().asyncAfter(deadline: .now() + 1) {
        mouse(.leftMouseUp, NSPoint(x: plus.x, y: plus.y - 200)) // elsewhere, so it does nothing
    }
    mouse(.leftMouseDown, plus)
}
let popover = NSPopover()
popover.behavior = .transient
popover.contentViewController = NSViewController()
popover.contentViewController!.view = NSView(frame: NSRect(x: 0, y: 0, width: 300, height: 160))
film("popover") {
    if #available(macOS 14, *) { popover.show(relativeTo: front.toolbar!.items[2]) }
}
film("popover-close") { popover.close() }

let alert = NSAlert()
alert.alertStyle = .warning
alert.messageText = "Open “deploy.sh”?"
alert.informativeText = "This is a program, and opening it could run it.\n\n/home/me/project/deploy.sh"
alert.addButton(withTitle: "Cancel")
alert.addButton(withTitle: "Open")
film("dialog") { alert.beginSheetModal(for: front) }
pictures("dialog")
film("dialog-close") { front.endSheet(alert.window) }

let other = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 200, height: 80), styleMask: [.titled], backing: .buffered, defer: false)
other.makeKeyAndOrderFront(nil)
pictures("unfocused")
other.orderOut(nil)
front.makeKeyAndOrderFront(nil)

let menu = NSMenu()
for title in ["New Tab", "New Window", "Find…", "Show Variables"] {
    menu.addItem(withTitle: title, action: #selector(NSApplication.hide(_:)), keyEquivalent: "").target = app
}
// It has the run loop to itself while it's open.
RunLoop.main.add(Timer(timeInterval: 1, repeats: false) { _ in picture("menu"); menu.cancelTracking() }, forMode: .eventTracking)
menu.popUp(positioning: nil, at: NSPoint(x: 700, y: 380), in: front.contentView)
