// Gives a Mac with no Retina screen a virtual one, and makes it the main one,
// for as long as this runs: swift retina.swift. It says "retina" once it's there.
// The classes are CoreGraphics' own, which it keeps private.
import AppKit

setvbuf(stdout, nil, _IOLBF, 0)
var count: UInt32 = 0
let was = CGMainDisplayID()
for m in CGDisplayCopyAllDisplayModes(was, [kCGDisplayShowDuplicateLowResolutionModes: true] as CFDictionary) as! [CGDisplayMode] {
    print("mode", m.width, m.height, m.pixelWidth, m.pixelHeight)
}

func make(_ name: String) -> NSObject { (NSClassFromString(name) as! NSObject.Type).init() }
let about = make("CGVirtualDisplayDescriptor")
about.setValue("Retina", forKey: "name")
about.setValue(DispatchQueue.main, forKey: "queue")
about.setValue(2048, forKey: "maxPixelsWide")
about.setValue(1536, forKey: "maxPixelsHigh")
about.setValue(NSValue(size: NSSize(width: 240, height: 180)), forKey: "sizeInMillimeters")
for (key, n) in [("productID", 0x1234), ("vendorID", 0x3456), ("serialNum", 1)] { about.setValue(n, forKey: key) }

typealias New = @convention(c) (AnyObject, Selector) -> Unmanaged<NSObject>
typealias InitMode = @convention(c) (AnyObject, Selector, UInt32, UInt32, Double) -> Unmanaged<NSObject>
typealias InitDisplay = @convention(c) (AnyObject, Selector, NSObject) -> Unmanaged<NSObject>?
typealias Apply = @convention(c) (AnyObject, Selector, NSObject) -> Bool
func alloc(_ name: String) -> (AnyObject, AnyClass) {
    let c: AnyClass = NSClassFromString(name)!
    let s = NSSelectorFromString("alloc")
    let f = unsafeBitCast(method_getImplementation(class_getClassMethod(c, s)!), to: New.self)
    return (f(c, s).takeUnretainedValue(), c)
}
func imp(_ c: AnyClass, _ s: Selector) -> IMP { method_getImplementation(class_getInstanceMethod(c, s)!) }

let (m, modeClass) = alloc("CGVirtualDisplayMode")
let initMode = NSSelectorFromString("initWithWidth:height:refreshRate:")
let mode = unsafeBitCast(imp(modeClass, initMode), to: InitMode.self)(m, initMode, 1024, 768, 60).takeUnretainedValue()
let settings = make("CGVirtualDisplaySettings")
settings.setValue(1, forKey: "hiDPI")
settings.setValue([mode], forKey: "modes")
let (d, displayClass) = alloc("CGVirtualDisplay")
let initDisplay = NSSelectorFromString("initWithDescriptor:")
guard let display = unsafeBitCast(imp(displayClass, initDisplay), to: InitDisplay.self)(d, initDisplay, about)?.takeUnretainedValue() else {
    print("no virtual display")
    exit(1)
}
let apply = NSSelectorFromString("applySettings:")
print("applied", unsafeBitCast(imp(displayClass, apply), to: Apply.self)(display, apply, settings))
let id = display.value(forKey: "displayID") as! CGDirectDisplayID
RunLoop.main.run(until: Date(timeIntervalSinceNow: 2))
var config: CGDisplayConfigRef?
CGBeginDisplayConfiguration(&config)
CGConfigureDisplayOrigin(config, id, 0, 0)
CGConfigureDisplayOrigin(config, was, 1024, 0)
print("main", CGCompleteDisplayConfiguration(config, .forSession).rawValue)
RunLoop.main.run(until: Date(timeIntervalSinceNow: 2))
let now = CGDisplayCopyDisplayMode(CGMainDisplayID())!
print("retina", CGMainDisplayID() == id, now.width, now.pixelWidth)
RunLoop.main.run()
