// Shows settings such as ours as the system has them, a SwiftUI form in groups,
// in a light window and a dark one: what settings-window.js is compared with.
// And below them, drop-downs that aren't in a form: AppKit's, and SwiftUI's.
import SwiftUI

struct Settings: View {
    @State var font = ""
    @State var size = "13"
    @State var place = "Address bar"
    @State var shown = [true, true, false, false]
    var body: some View {
        Form {
            Section("Text") {
                TextField("Font", text: $font, prompt: Text("Default"))
                TextField("Size", text: $size)
            }
            Section("Shell status") {
                Picker("Show in", selection: $place) { ForEach(["Address bar", "Prompt"], id: \.self) { Text($0) } }
                Toggle("Git branch", isOn: $shown[0])
                Toggle("Jujutsu change", isOn: $shown[1])
                Toggle("Nix shell", isOn: $shown[2])
                Toggle("Container", isOn: $shown[3])
            }
        }.formStyle(.grouped)
    }
}

struct Place: View {
    @State var place = "Address bar"
    var body: some View {
        Picker("", selection: $place) { ForEach(["Address bar", "Prompt"], id: \.self) { Text($0) } }.labelsHidden()
    }
}

let app = NSApplication.shared
app.setActivationPolicy(.regular)
var windows: [NSWindow] = []
for (i, look) in [NSAppearance.Name.darkAqua, .aqua].enumerated() {
    let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 480, height: 440), styleMask: [.titled, .closable], backing: .buffered, defer: false)
    window.title = "Settings"
    window.appearance = NSAppearance(named: look)
    window.contentView = NSHostingView(rootView: Settings())
    window.setContentSize(NSSize(width: 480, height: 440))
    window.setFrameTopLeftPoint(NSPoint(x: 516 - i * 500, y: Int(NSScreen.main!.frame.height) - 60))
    window.makeKeyAndOrderFront(nil)
    windows.append(window)
}
let plain = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 400, height: 120), styleMask: [.titled, .closable], backing: .buffered, defer: false)
plain.appearance = NSAppearance(named: .aqua)
let button = NSPopUpButton(frame: NSRect(x: 100, y: 70, width: 180, height: 25), pullsDown: false)
button.addItems(withTitles: ["Address bar", "Prompt"])
let picker = NSHostingView(rootView: Place())
picker.frame = NSRect(x: 100, y: 20, width: 180, height: 25)
plain.contentView!.addSubview(button)
plain.contentView!.addSubview(picker)
plain.setFrameTopLeftPoint(NSPoint(x: 16, y: Int(NSScreen.main!.frame.height) - 540))
plain.orderFront(nil)
app.activate(ignoringOtherApps: true)
app.run()
