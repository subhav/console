// Shows controls.html in a web view, plain, at a place that mac_test.sh knows.
import WebKit
let app = NSApplication.shared
app.setActivationPolicy(.regular)
let window = NSWindow(contentRect: NSRect(x: 60, y: 200, width: 600, height: 420), styleMask: [.titled, .closable], backing: .buffered, defer: false)
window.setFrameTopLeftPoint(NSPoint(x: 60, y: NSScreen.main!.frame.height - 60))
class Files: NSObject, WKUIDelegate {
    func webView(_ webView: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters, initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
        NSOpenPanel().begin { _ in completionHandler(nil) }
    }
}
let files = Files()
let web = WKWebView(frame: .zero)
web.uiDelegate = files
window.contentView = web
let page = URL(fileURLWithPath: CommandLine.arguments[1])
web.loadFileURL(page, allowingReadAccessTo: page.deletingLastPathComponent())
window.makeKeyAndOrderFront(nil)
app.activate(ignoringOtherApps: true)
app.run()
