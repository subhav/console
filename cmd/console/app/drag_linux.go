//go:build purego && !nowails

package app

import (
	"errors"

	"github.com/ebitengine/purego"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// A tab out of its strip is dragged by GTK, with its picture as the icon, as
// libadwaita's are: so it's seen outside the window, and on Wayland, where no
// program knows where its windows are, the desktop says which it's over. From
// when that starts, the page has no more of the pointer; it's told of it
// instead ("dragged"), and goes on as if it had (dragged, in web/src/ui/tab-strip.js).

// tabType is what's dragged, for the desktop: only this app makes anything of it.
const tabType = "application/x-raggedy-console-tab"

// rootDrop is what a desktop on Wayland takes, let go over no window: it says then
// that it was, and otherwise only that nothing took it. X says which.
const rootDrop = "application/x-rootwindow-drop"

// dragged is the tab. It's GTK's thread's.
var dragged struct {
	down    bool    // the mouse's button is: if it's been let go since the page asked, nothing would end a drag
	picture uintptr // for the next drag, a GdkPaintable; or 0
	held    point
	from    application.Window
	drag    uintptr // GTK's; or 0, before it starts, and once it has ended
	icon    uintptr // in it, a widget
	known   bool    // where it is: since it started, till the next
	over    uint    // the window it's over; or 0
	at      point   // in that
}

// platformPicture has the picture for when it's dragged. Without that, the page
// draws the tab, as far as the window goes.
func platformPicture(p tabPicture) (err error) {
	application.InvokeSync(func() {
		if !gtk.displayIsComposited(gtk.displayGetDefault()) {
			err = errors.New("no pictures of tabs: windows can't be transparent here")
			return
		}
		data := gtk.bytesNew(p.PNG, len(p.PNG))
		defer gtk.bytesUnref(data)
		texture := gtk.textureNewFromBytes(data, 0)
		if texture == 0 {
			err = errors.New("a tab's picture isn't one")
			return
		}
		forgetPicture()
		// As large as in the page: a texture is, by itself, as many as its pixels.
		px := func(n int) float32 { return float32(float64(n) / p.Scale) }
		size := [2]float32{px(int(gtk.textureGetWidth(texture))), px(int(gtk.textureGetHeight(texture)))}
		snapshot := gtk.snapshotNew()
		gtk.snapshotAppendTexture(snapshot, texture, &[4]float32{0, 0, size[0], size[1]})
		gtk.objectUnref(texture) // that has it
		dragged.picture = gtk.snapshotFreeToPaintable(snapshot, &size)
		dragged.held = point{int(px(p.X)), int(px(p.Y))}
	})
	return err
}

func forgetPicture() {
	if dragged.picture != 0 {
		gtk.objectUnref(dragged.picture)
		dragged.picture = 0
	}
}

// platformFloat shows the picture at the pointer, or no longer. The first time,
// GTK starts to drag it.
func platformFloat(window application.Window, on bool) {
	start := false
	application.InvokeSync(func() {
		if dragged.drag != 0 {
			gtk.widgetSetOpacity(dragged.icon, opacity(on))
			return
		}
		start = on && dragged.picture != 0 && dragged.down
	})
	if !start {
		return
	}
	// The page lets go of the pointer before it's taken, or that would call its drag off.
	tell(window, "dragged", nil)
	application.InvokeSync(func() {
		if w := uintptr(window.NativeWindow()); w == 0 || !startDrag(w, window) {
			tellDragged(window, point{}, "canceled")
		}
	})
}

// opacity is a picture's that is shown, or isn't: GTK draws nothing anew in a
// window with nothing at all in it.
func opacity(on bool) float64 {
	if on {
		return 1
	}
	return 1. / 255
}

func pointer() uintptr {
	return gtk.seatGetPointer(gtk.displayGetDefaultSeat(gtk.displayGetDefault()))
}

func startDrag(w uintptr, window application.Window) bool {
	types := []string{tabType}
	if !onX11() {
		types = append(types, rootDrop)
	}
	var contents []uintptr
	for _, mime := range types {
		data := gtk.bytesNew(nil, 0)
		contents = append(contents, gtk.contentForBytes(mime, data))
		gtk.bytesUnref(data)
	}
	content := gtk.contentUnion(&contents[0], uint(len(contents))) // which has them now
	defer gtk.objectUnref(content)
	releaseIn(gtk.windowGetChild(w))
	drag := gtk.dragBegin(gtk.nativeGetSurface(w), pointer(), content, gdkActionMove, 0, 0)
	if drag == 0 {
		return false
	}
	icon := gtk.pictureNew(dragged.picture)
	gtk.dragIconSetChild(gtk.dragIconFor(drag), icon)
	gtk.dragSetHotspot(drag, int32(dragged.held.X), int32(dragged.held.Y))
	forgetPicture() // the icon has it
	dragged.from, dragged.drag, dragged.icon = window, drag, icon
	dragged.known, dragged.over = true, 0
	gtk.signalConnect(drag, "dnd-finished", dragFinished, 0, 0, 0)
	gtk.signalConnect(drag, "cancel", dragCanceled, 0, 0, 0)
	return true
}

// releaseIn has the web view in a widget see the mouse's button let go. It isn't
// told of that once GTK drags, and would take the next press for a second
// button's, which the page isn't told of.
func releaseIn(widget uintptr) {
	for ; widget != 0; widget = gtk.widgetFirstChild(widget) {
		if gtk.typeName(widget) != "WebKitWebView" {
			continue
		}
		controllers := gtk.widgetControllers(widget)
		defer gtk.objectUnref(controllers)
		for i := uint32(0); ; i++ {
			c := gtk.listGetItem(controllers, i)
			if c == 0 {
				return
			}
			if gtk.typeName(c) == "GtkGestureClick" {
				click := gtk.typeFromName("GtkGestureClick")
				params := [4]gvalue{} // it, how many clicks, and where
				for i, t := range []uintptr{click, gtypeInt, gtypeDouble, gtypeDouble} {
					gtk.valueInit(&params[i], t)
				}
				gtk.valueSetObject(&params[0], c)
				gtk.valueSetInt(&params[1], 1)
				gtk.signalEmit(&params[0], gtk.signalLookup("released", click), 0, nil)
				gtk.valueUnset(&params[0])
			}
			gtk.objectUnref(c)
		}
	}
}

// watchTabs has a window told of tabs dragged from it, and over it: before its
// page is, which makes nothing of them.
func watchTabs(w uintptr, window uint) {
	events := gtk.controllerLegacyNew()
	gtk.controllerSetPhase(events, gtkPhaseCapture)
	gtk.signalConnect(events, "event", pointerEvent, 0, 0, 0)
	gtk.widgetAddController(w, events)

	name := []byte(tabType + "\x00")
	types := gtk.formatsNew([]*byte{&name[0]}, 1)
	target := gtk.dropTargetNew(types, gdkActionMove) // which has them now
	gtk.controllerSetPhase(target, gtkPhaseCapture)
	gtk.signalConnect(target, "drag-enter", tabOver, uintptr(window), 0, 0)
	gtk.signalConnect(target, "drag-motion", tabOver, uintptr(window), 0, 0)
	gtk.signalConnect(target, "drag-leave", tabLeft, uintptr(window), 0, 0)
	gtk.signalConnect(target, "drop", tabDropped, uintptr(window), 0, 0)
	gtk.widgetAddController(gtk.windowGetChild(w), target)
}

// away is outside any window, for the page.
var away = point{-10000, -10000}

// moveTo says that the pointer has it over a window, or none.
func moveTo(window uint, at point) {
	dragged.over, dragged.at = window, at
	tellDragged(dragged.from, whereFrom(), "")
}

// whereFrom is where it is in the window it's from.
func whereFrom() point {
	if dragged.over == dragged.from.ID() {
		return dragged.at
	}
	return away
}

// endDrag says that it was let go, or that it's called off.
func endDrag(drag uintptr, end string) {
	if drag == 0 || drag != dragged.drag {
		return // it has been said
	}
	gtk.widgetSetOpacity(dragged.icon, opacity(false)) // or it would be seen to go back
	at := whereFrom()
	if w := uintptr(dragged.from.NativeWindow()); at == away && w != 0 {
		// For a window that opens there: X says where that is, Wayland doesn't.
		var x, y, left, top float64
		surface := gtk.nativeGetSurface(w)
		gtk.nativeGetSurfaceTransform(w, &left, &top)
		if onX11() && gtk.surfaceGetDevicePosition(surface, pointer(), &x, &y, nil) {
			at = point{int(x - left), int(y - top)}
		}
	}
	gtk.objectUnref(drag)
	dragged.drag, dragged.icon, dragged.down = 0, 0, false
	tellDragged(dragged.from, at, end)
}

func tellDragged(window application.Window, at point, end string) {
	tell(window, "dragged", struct {
		point
		End string `json:"end"` // "dropped", "canceled"; or "": it goes on
	}{at, end})
}

func onX11() bool {
	return gtk.typeName(gtk.displayGetDefault()) == "GdkX11Display"
}

// platformOverTabs reports whether the tab dragged is over the window's tabs,
// and where in the window, if GTK drags it. Otherwise that's worked out from
// where the windows are.
func platformOverTabs(window application.Window) (at point, over, known bool) {
	width, height := window.Size()
	application.InvokeSync(func() {
		at, known = dragged.at, dragged.known
		over = dragged.over == window.ID() && Bounds{Width: width, Height: height}.overTabs(at.X, at.Y)
	})
	return at, over, known
}

// What GTK calls, on its thread.
var (
	pointerEvent = purego.NewCallback(func(controller, event, _ uintptr) uintptr {
		switch kind := gtk.eventType(event); kind {
		case gdkTouchBegin:
			dragged.known = false
		case gdkButtonPress, gdkButtonRelease:
			if gtk.eventButton(event) == 1 {
				dragged.down = kind == gdkButtonPress
				dragged.known = false
			}
		}
		return 0
	})
	tabOver = purego.NewCallback(func(target, drop uintptr, x, y float64, window uintptr) uintptr {
		if dragged.drag == 0 {
			return 0 // another process's
		}
		moveTo(uint(window), point{int(x), int(y)})
		return gdkActionMove
	})
	tabLeft = purego.NewCallback(func(target, drop, window uintptr) uintptr {
		if dragged.drag != 0 && dragged.over == uint(window) {
			moveTo(0, away)
		}
		return 0
	})
	tabDropped = purego.NewCallback(func(target, drop uintptr, x, y float64, window uintptr) uintptr {
		if dragged.drag == 0 {
			return 0
		}
		dragged.over, dragged.at = uint(window), point{int(x), int(y)}
		gtk.dropFinish(drop, gdkActionMove)
		endDrag(dragged.drag, "dropped")
		return 1
	})
	// Something else took it: the desktop, let go over no window.
	dragFinished = purego.NewCallback(func(drag, _ uintptr) uintptr {
		endDrag(drag, "dropped")
		return 0
	})
	// Nothing did. On Wayland that's all that's known, also if the user called it
	// off; so it's taken as let go, if it wasn't over a window of ours, which
	// would have taken it.
	dragCanceled = purego.NewCallback(func(drag, reason, _ uintptr) uintptr {
		if int32(reason) == gdkCancelNoTarget || !onX11() && dragged.over == 0 {
			endDrag(drag, "dropped")
		} else {
			endDrag(drag, "canceled")
		}
		return 0
	})
)
