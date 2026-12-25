// Gives a Mac with no Retina screen a virtual one, as its main one, for as long
// as this runs.
#import <AppKit/AppKit.h>

// CoreGraphics has these, but not in its headers.
@interface CGVirtualDisplayDescriptor : NSObject
@property(strong) dispatch_queue_t queue;
@property(strong) NSString *name;
@property unsigned int maxPixelsWide, maxPixelsHigh, productID, vendorID, serialNum;
@property CGSize sizeInMillimeters;
@end
@interface CGVirtualDisplayMode : NSObject
- (instancetype)initWithWidth:(unsigned int)width height:(unsigned int)height refreshRate:(double)rate;
@end
@interface CGVirtualDisplaySettings : NSObject
@property unsigned int hiDPI;
@property(strong) NSArray *modes;
@end
@interface CGVirtualDisplay : NSObject
@property(readonly) CGDirectDisplayID displayID;
- (instancetype)initWithDescriptor:(CGVirtualDisplayDescriptor *)descriptor;
- (BOOL)applySettings:(CGVirtualDisplaySettings *)settings;
@end

int main(void) {
	CGVirtualDisplayDescriptor *about = [CGVirtualDisplayDescriptor new];
	about.queue = dispatch_get_main_queue();
	about.name = @"Retina";
	about.maxPixelsWide = 2048;
	about.maxPixelsHigh = 1536;
	about.sizeInMillimeters = CGSizeMake(240, 180);
	about.productID = about.vendorID = about.serialNum = 1;
	CGVirtualDisplaySettings *settings = [CGVirtualDisplaySettings new];
	settings.hiDPI = 1;
	settings.modes = @[
		[[CGVirtualDisplayMode alloc] initWithWidth:2048 height:1536 refreshRate:60],
		[[CGVirtualDisplayMode alloc] initWithWidth:1024 height:768 refreshRate:60],
	];
	CGVirtualDisplay *display = [[CGVirtualDisplay alloc] initWithDescriptor:about];
	[display applySettings:settings];
	[NSRunLoop.mainRunLoop runUntilDate:[NSDate dateWithTimeIntervalSinceNow:2]];

	CGDirectDisplayID was = CGMainDisplayID();
	CGDisplayConfigRef config;
	CGBeginDisplayConfiguration(&config);
	// Of the modes that are 1024 wide, the one with two pixels to a point.
	NSDictionary *all = @{(__bridge id)kCGDisplayShowDuplicateLowResolutionModes: @YES};
	for (id m in CFBridgingRelease(CGDisplayCopyAllDisplayModes(display.displayID, (__bridge CFDictionaryRef)all))) {
		CGDisplayModeRef mode = (__bridge CGDisplayModeRef)m;
		if (CGDisplayModeGetWidth(mode) == 1024 && CGDisplayModeGetPixelWidth(mode) == 2048)
			CGConfigureDisplayWithDisplayMode(config, display.displayID, mode, NULL);
	}
	CGConfigureDisplayOrigin(config, display.displayID, 0, 0);
	CGConfigureDisplayOrigin(config, was, 1024, 0);
	CGCompleteDisplayConfiguration(config, kCGConfigureForSession);
	[NSRunLoop.mainRunLoop run];
}
