//go:build purego && !nowails

package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strings"
	"unsafe"
)

// This has GTK draw the parts of a window as the user's theme has them, for the
// page to show as its own, in place of web/static/platform/gtk3-theme.css:
// pictures of them, for the page to stretch over its own; and the colors of the
// text on them, their sizes, and how each fades to the next. A theme can draw a
// part any way it likes, with a gradient or a picture of its own, so nothing is
// made of how it does.
//
// It's GTK 4 that does, for the look of GTK 3's apps, as it's there anyway: most
// themes are the same for both. One that's only for GTK 3 is Adwaita here, as it
// is in any app of GTK 4's.

// GTK's states of a part (GtkStateFlags).
const (
	stateActive   = 1 << 0
	stateHover    = 1 << 1
	stateDisabled = 1 << 3
	stateFocused  = 1 << 5
	stateChecked  = 1 << 11
)

// A part is a part of a window: a widget that's only there to have a style, by
// its place among others.
type part struct {
	widget uintptr
	style  uintptr
}

// newPart is a part in another, or in none, by its name and classes as CSS has
// them, "button.close", in a state.
func newPart(in part, name string, state uint32) part {
	classes := strings.Split(name, ".")
	widget := gtk.objectNew(gtk.boxType(), "css-name", classes[0], 0)
	for _, class := range classes[1:] {
		gtk.addClass(widget, class)
	}
	if in.widget != 0 {
		gtk.widgetSetParent(widget, in.widget)
	}
	gtk.setStateFlags(widget, state, true)
	return part{widget, gtk.styleContext(widget)}
}

// sides are what's at the top, right, bottom and left of something.
type sides struct{ top, right, bottom, left int }

func (s sides) add(o sides) sides {
	return sides{s.top + o.top, s.right + o.right, s.bottom + o.bottom, s.left + o.left}
}

func (s sides) css() string {
	return fmt.Sprintf("%dpx %dpx %dpx %dpx", s.top, s.right, s.bottom, s.left)
}

// sidesOf reads a GtkBorder, which has them in an order of its own.
func (p part) sidesOf(get func(uintptr, *[4]int16)) sides {
	var b [4]int16
	get(p.style, &b)
	return sides{left: int(b[0]), right: int(b[1]), top: int(b[2]), bottom: int(b[3])}
}

func (p part) margin() sides { return p.sidesOf(gtk.styleMargin) }

// inside is what it has between its edge and what's in it.
func (p part) inside() sides {
	return p.sidesOf(gtk.styleBorder).add(p.sidesOf(gtk.stylePadding))
}

// size is how much room it takes, with so much in it, or as much as it says at
// least; but for its margin.
func (p part) size(width, height int) (int, int) {
	in := gtk.boxNew(0, 0)
	gtk.setSizeRequest(in, int32(width), int32(height))
	gtk.widgetSetParent(in, p.widget)
	defer gtk.widgetUnparent(in)
	var w, h, natural int32
	gtk.measure(p.widget, 0, -1, &w, &natural, 0, 0)
	gtk.measure(p.widget, 1, -1, &h, &natural, 0, 0)
	m := p.margin()
	return int(w) - m.left - m.right, int(h) - m.top - m.bottom
}

func (p part) text() string {
	var c [4]float32
	gtk.styleColor(p.style, &c)
	return cssRGBA(c)
}

// line is the height of a line of its text, in the user's font. Larger text,
// which GTK has as more dots per inch, isn't counted: WebKitGTK magnifies all of
// the page for it.
func (p part) line() int {
	context := gtk.pangoContext(p.widget)
	metrics := gtk.pangoMetrics(context, 0, 0)
	defer gtk.metricsUnref(metrics)
	const unit = 1024 // PANGO_SCALE
	height := float64(gtk.fontAscent(metrics)+gtk.fontDescent(metrics)) / unit
	return int(math.Ceil(height * 96 / gtk.pangoDPI(context)))
}

// fade is how it comes to look so, as CSS has it: "0.2s ease-out". GTK has no
// function that tells, but writes it with the rest of a part's style, a line for
// each property that the theme sets, meant for debugging (see platformApp). Only
// the first is used, where a theme has several: a page fades the picture whole.
func (p part) fade() string {
	const showStyle = 1 << 1 // GTK_STYLE_CONTEXT_PRINT_SHOW_STYLE
	style := gtk.styleString(p.style, showStyle)
	if !strings.Contains(style, ";") {
		return "0.2s cubic-bezier(0.25,0.46,0.45,0.94)" // it wrote none: Adwaita's
	}
	first := func(property, usual string) string {
		_, value, ok := strings.Cut(style, "\n  "+property+": ")
		if !ok {
			return usual
		}
		value, _, _ = strings.Cut(value, ";")
		value, _, _ = strings.Cut(value, ", ")
		return value
	}
	duration := first("transition-duration", "0")
	if duration == "0" || first("transition-property", "all") == "none" {
		return "0s"
	}
	return duration + " " + first("transition-timing-function", "ease")
}

func cssRGBA(c [4]float32) string {
	byte := func(v float32) int { return int(math.Round(float64(v) * 255)) }
	return fmt.Sprintf("rgb(%d %d %d / %.3g)", byte(c[0]), byte(c[1]), byte(c[2]), c[3])
}

// icon is how big an icon in a part is.
const icon = 16

// pictureMargin is how much a picture has around a part, for its shadow: which
// gtk3.css knows.
const pictureMargin = 4

// A picture is of a part, as Cairo has it: a pixel is a number, its alpha the
// highest byte, and its colors, already multiplied by that, after it.
type picture struct {
	width, height int
	pixels        []uint32
}

// draw draws a part at a size, with so many pixels to one of CSS's; and the image
// in it, if it has one, which may have a background too. One that's as wide as
// the window has the window's corners at its ends, which are cut off.
func (p part) draw(scale, width, height int, whole bool, image part) picture {
	w, h := (width+2*pictureMargin)*scale, (height+2*pictureMargin)*scale
	surface := gtk.surfaceCreate(0, int32(w), int32(h)) // CAIRO_FORMAT_ARGB32
	defer gtk.surfaceDestroy(surface)
	gtk.surfaceSetScale(surface, float64(scale), float64(scale))
	cr := gtk.cairoCreate(surface)
	render := func(p part, x, y, width, height float64) {
		gtk.styleSetScale(p.style, int32(scale))
		gtk.renderBackground(p.style, cr, x, y, width, height)
		gtk.renderFrame(p.style, cr, x, y, width, height)
	}
	left, across := float64(pictureMargin), float64(width)
	if whole {
		left, across = left-100, across+200
	}
	render(p, left, pictureMargin, across, float64(height))
	if image.widget != 0 {
		iw, ih := image.size(icon, icon)
		render(image, pictureMargin+float64(width-iw)/2, pictureMargin+float64(height-ih)/2, float64(iw), float64(ih))
	}
	gtk.cairoDestroy(cr)
	gtk.surfaceFlush(surface)
	// A row of these is as long as its pixels are.
	pixels := unsafe.Slice(gtk.surfaceData(surface), w*h)
	return picture{w, h, append([]uint32(nil), pixels...)}
}

func (p picture) css() string {
	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	for i, v := range p.pixels {
		img.Set(i%p.width, i/p.width, color.RGBA{A: uint8(v >> 24), R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v)})
	}
	var b bytes.Buffer
	(&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, img)
	return "url(data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes()) + ")"
}

// A sheet is a rule for the page, and one with its pictures for a screen with a
// pixel to one of CSS's, which a theme may have images of its own for. The others
// are for two, and any other number. (There's image-set for this, but WebKitGTK
// shows nothing as one fades to another.)
type sheet struct {
	selector         string
	css              strings.Builder
	pictures, lowDPI []namedPicture
}

type namedPicture struct {
	name string
	picture
}

func (s *sheet) set(name, value string) { fmt.Fprintf(&s.css, "  --%s: %s;\n", name, value) }

func (s *sheet) px(name string, n int) { s.set(name, fmt.Sprintf("%dpx", n)) }

// writeTheme is the style sheet that a theme is.
func writeTheme(sheets []*sheet) []byte {
	var b bytes.Buffer
	for _, s := range sheets {
		rule := func(selector, css string, pictures []namedPicture) {
			fmt.Fprintf(&b, "%s {\n%s", selector, css)
			for _, p := range pictures {
				fmt.Fprintf(&b, "  --gtk-%s: %s;\n", p.name, p.css())
			}
			b.WriteString("}\n")
		}
		rule(s.selector, s.css.String(), s.pictures)
		rule(s.selector+".low-dpi", "", s.lowDPI)
	}
	return b.Bytes()
}

// states are the states of a part that a page shows, by what the style sheet
// calls them.
var states = map[string]uint32{
	"": 0, "-hover": stateHover, "-active": stateHover | stateActive, "-disabled": stateDisabled, "-focus": stateFocused, "-front": stateChecked,
}

// drawTheme draws the parts of a window, in use, and behind another (the
// backdrop).
func drawTheme() []*sheet {
	front, behind := &sheet{selector: ".gnome.gtk3"}, &sheet{selector: ".gnome.gtk3.unfocused"}
	front.parts(0)
	behind.parts(gtkBackdrop)
	return []*sheet{front, behind}
}

// parts draws the parts of a window that's all in a state.
func (s *sheet) parts(everywhere uint32) {
	const window = "window.background.csd "
	const bar = window + "headerbar.titlebar "
	const inBar = bar + "windowhandle box "
	const tool = inBar + "box.start.horizontal button.image-button"
	const entry = inBar + "entry"
	const header = window + "notebook header.top "
	const tab = header + "tabs tab "

	// at is the part at the end of a path, "headerbar.titlebar entry", in a state.
	var windows []uintptr
	at := func(path string, state uint32) part {
		var p part
		names := strings.Fields(path)
		for i, name := range names {
			of := everywhere
			if i == len(names)-1 {
				of |= state
			}
			p = newPart(p, name, of)
			if i == 0 {
				windows = append(windows, gtk.objectRefSink(p.widget))
			}
		}
		return p
	}
	defer func() {
		for _, w := range windows {
			gtk.objectUnref(w) // and all in it
		}
	}()

	// draw adds a part, in those of its states there are.
	draw := func(name, path string, width, height int, in ...string) {
		for _, state := range append([]string{""}, in...) {
			p := at(path, states[state])
			s.set("gtk-"+name+state+"-fade", p.fade())
			var image part
			text := p
			switch {
			case strings.Contains(path, ".text-button"):
				text = newPart(p, "label", everywhere)
			case strings.Contains(path, "button"):
				image = newPart(p, "image", everywhere)
				text = image // a theme may draw an icon itself, and hide the button's
			}
			s.set("gtk-"+name+state+"-text", text.text())
			whole := path == bar || path == header
			s.pictures = append(s.pictures, namedPicture{name + state, p.draw(2, width, height, whole, image)})
			s.lowDPI = append(s.lowDPI, namedPicture{name + state, p.draw(1, width, height, whole, image)})
		}
	}

	// What's in the bar is as high as it is, but for its own margins.
	button, field := at(tool, 0), at(entry, 0)
	line := field.line()
	buttonWidth, buttonHeight := button.size(icon, icon)
	_, fieldHeight := field.size(0, line)
	barHeight := max(
		buttonHeight+button.margin().top+button.margin().bottom,
		fieldHeight+field.margin().top+field.margin().bottom)
	var around sides
	for _, path := range []string{inBar, bar + "windowhandle", bar} {
		p := at(path, 0)
		_, barHeight = p.size(0, barHeight)
		around = around.add(p.inside())
	}
	inner := barHeight - around.top - around.bottom
	buttonHeight = inner - button.margin().top - button.margin().bottom
	fieldHeight = inner - field.margin().top - field.margin().bottom
	draw("bar", bar, 32, barHeight)
	draw("button", tool, buttonWidth, buttonHeight, "-hover", "-active", "-disabled")
	draw("field", entry, 64, fieldHeight, "-focus")
	for _, name := range []string{"minimize", "maximize", "close"} {
		path := inBar + "box.end.horizontal windowcontrols.end button." + name
		p := at(path, 0)
		width, height := p.size(newPart(at(path, 0), "image", everywhere).size(icon, icon))
		draw(name, path, width, height, "-hover", "-active")
		if everywhere == 0 {
			s.px("gtk-"+name+"-width", width)
			s.px("gtk-"+name+"-height", height)
			s.set("gtk-"+name+"-margin", p.margin().css())
		}
	}
	// The tabs' own margins, and within them what the strip has around them: which
	// they may be over, as one in front is over the line under them all.
	_, tabHeight := at(tab, 0).size(0, max(icon+8, line))
	beside := at(tab, 0).margin().add(at(header, 0).inside())
	strip := tabHeight + beside.top + beside.bottom
	draw("tabs", header, 32, strip)
	draw("tab", tab, 64, tabHeight, "-hover", "-front")
	draw("tab-close", tab+"button.flat.image-button", icon+8, icon+8, "-hover", "-active")

	const answer = "window.background.csd.dialog.message box.vertical.dialog-vbox box.horizontal.dialog-action-box box.linked.horizontal.dialog-action-area button.text-button"
	_, answerHeight := at(answer, 0).size(0, max(24, line))
	draw("answer", answer, 64, answerHeight, "-hover", "-active")
	if everywhere != 0 {
		return // the rest is as it was
	}

	root := at(window, 0)
	for _, color := range [][2]string{
		{"bg", "theme_bg_color"}, {"fg", "theme_fg_color"}, {"base", "theme_base_color"}, {"text", "theme_text_color"},
		{"selected", "theme_selected_bg_color"}, {"selected-text", "theme_selected_fg_color"},
	} {
		name, theirs := color[0], color[1]
		var c [4]float32
		if !gtk.styleLookupColor(root.style, theirs, &c) {
			continue
		}
		s.set("theme-"+name, cssRGBA(c))
		if name == "bg" {
			scheme := "light"
			if c[0]+c[1]+c[2] < 1.5 {
				scheme = "dark"
			}
			fmt.Fprintf(&s.css, "  color-scheme: %s;\n", scheme)
		}
	}
	s.px("bar-height", barHeight)
	s.px("tool-width", buttonWidth)
	s.px("tool-height", buttonHeight)
	s.px("gtk-field-height", fieldHeight)
	s.px("strip-height", strip)
	s.px("gtk-tab-height", tabHeight)
	s.set("gtk-tab-margin", beside.css())
	s.px("gtk-answer-height", answerHeight)
}
