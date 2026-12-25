// Gives a Mac with no Retina screen a virtual one, and makes it the main one,
// for as long as this runs: swift retina.swift. It says "retina" once it's there.
// The classes are CoreGraphics' own, which it keeps private.
import AppKit

setvbuf(stdout, nil, _IOLBF, 0)
let was = CGMainDisplayID()

func make(_ name: String) -> NSObject { (NSClassFromString(name) as! NSObject.Type).init() }
let about = make("CGVirtualDisplayDescriptor")
about.setValue("Retina", forKey: "name")
about.setValue(DispatchQueue.main, forKey: "queue")
about.setValue(2048, forKey: "maxPixelsWide")
about.setValue(1536, forKey: "maxPixelsHigh")
about.setValue(NSValue(size: NSSize(width: 240, height: 180)), forKey: "sizeInMillimeters")
about.setValue(NSValue(point: NSPoint(x: 0.3127, y: 0.329)), forKey: "whitePoint")
about.setValue(NSValue(point: NSPoint(x: 0.64, y: 0.33)), forKey: "redPrimary")
about.setValue(NSValue(point: NSPoint(x: 0.3, y: 0.6)), forKey: "greenPrimary")
about.setValue(NSValue(point: NSPoint(x: 0.15, y: 0.06)), forKey: "bluePrimary")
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

func mode(_ width: UInt32, _ height: UInt32) -> NSObject {
    let (m, c) = alloc("CGVirtualDisplayMode")
    let s = NSSelectorFromString("initWithWidth:height:refreshRate:")
    return unsafeBitCast(imp(c, s), to: InitMode.self)(m, s, width, height, 60).takeUnretainedValue()
}
let settings = make("CGVirtualDisplaySettings")
settings.setValue(1, forKey: "hiDPI")
settings.setValue([mode(2048, 1536), mode(1024, 768)], forKey: "modes")
let (d, displayClass) = alloc("CGVirtualDisplay")
let initDisplay = NSSelectorFromString("initWithDescriptor:")
guard let display = unsafeBitCast(imp(displayClass, initDisplay), to: InitDisplay.self)(d, initDisplay, about)?.takeUnretainedValue() else {
    print("no virtual display")
    exit(1)
}
let apply = NSSelectorFromString("applySettings:")
print("applied", unsafeBitCast(imp(displayClass, apply), to: Apply.self)(display, apply, settings))
let id = display.value(forKey: "displayID") as! CGDirectDisplayID
func wait(_ s: Double) { RunLoop.main.run(until: Date(timeIntervalSinceNow: s)) }
wait(2)
let modes = CGDisplayCopyAllDisplayModes(id, [kCGDisplayShowDuplicateLowResolutionModes: true] as CFDictionary) as? [CGDisplayMode] ?? []
print("display", id, "active", CGDisplayIsActive(id), "online", CGDisplayIsOnline(id), "mirrors", CGDisplayMirrorsDisplay(id))
for m in modes { print("mode", m.width, m.height, m.pixelWidth, m.pixelHeight) }
var config: CGDisplayConfigRef?
CGBeginDisplayConfiguration(&config)
CGConfigureDisplayMirrorOfDisplay(config, id, kCGNullDirectDisplay)
if let sharp = modes.first(where: { $0.width == 1024 && $0.pixelWidth == 2048 }) { CGConfigureDisplayWithDisplayMode(config, id, sharp, nil) }
CGConfigureDisplayOrigin(config, id, 0, 0)
CGConfigureDisplayOrigin(config, was, 1024, 0)
print("main", CGCompleteDisplayConfiguration(config, .forSession).rawValue)
wait(2)
for s in NSScreen.screens { print("screen", s.frame, s.backingScaleFactor) }
print("retina", CGMainDisplayID() == id)
RunLoop.main.run()
