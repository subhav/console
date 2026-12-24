//go:build linux && !nowails && purego

// Package gtk3 has GTK 3 draw the parts of a window as the user's theme has them,
// for the page to show as its own: in a run of the program of its own, as GTK 3
// can't be in one with GTK 4, which the app's windows are.
package gtk3

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"runtime"
	"strings"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Command is the program's command that writes the theme, and nothing else.
const Command = "gtk3-theme"

// Wails loads GTK 4 as its package is initialized, which is too soon for a command
// of main's. This is sooner: packages are initialized by the order of their paths,
// once what they import is (see the Go specification), and this one imports next
// to nothing.
func init() {
	if len(os.Args) != 2 || os.Args[1] != Command {
		return
	}
	runtime.LockOSThread()
	if err := writeTheme(os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

// writeTheme writes the user's theme as a style sheet, in place of
// web/static/platform/gtk3-theme.css: pictures of the parts of a window, as the
// theme draws them, for the page to stretch over its own; and the colors of the
// text on them, their sizes, and how each fades to the next. A theme can draw a
// part any way it likes, with a gradient or a picture of its own, so nothing is
// made of how it does.
//
// GTK knows a part by its place in the window's tree, and needs no window.
func writeTheme(w io.Writer) error {
	if err := load(); err != nil {
		return err
	}
	for _, backdrop := range []bool{false, true} {
		t := &sheet{}
		t.parts(backdrop)
		selector := ".gnome.gtk3"
		if backdrop {
			selector += ".unfocused"
		}
		if _, err := fmt.Fprintf(w, "%s {\n%s}\n%[1]s.low-dpi {\n%[3]s}\n", selector, t.css.String(), t.lowDPI.String()); err != nil {
			return err
		}
	}
	return nil
}

// A gvalue is a GValue.
type gvalue struct {
	gtype uintptr
	data  [2]uint64
}

// GTK 3's functions, and those of what it's made of: see their manuals.
var gtk struct {
	setenv           func(name, value string, overwrite int32) int32
	initCheck        func(argc, argv uintptr) bool
	pathNew          func() uintptr
	pathAppendType   func(path, gtype uintptr) int32
	pathSetName      func(path uintptr, pos int32, name string)
	pathAddClass     func(path uintptr, pos int32, name string)
	pathSetState     func(path uintptr, pos int32, state uint32)
	pathCopy         func(path uintptr) uintptr
	widgetType       func() uintptr
	contextNew       func() uintptr
	contextSetPath   func(context, path uintptr)
	contextSetParent func(context, parent uintptr)
	contextSetState  func(context uintptr, state uint32)
	contextSetScale  func(context uintptr, scale int32)
	contextProperty  func(context uintptr, name string, state uint32, value *gvalue)
	contextColor     func(context uintptr, state uint32, color *[4]float64)
	contextBorder    func(context uintptr, state uint32, border *[4]int16)
	contextPadding   func(context uintptr, state uint32, border *[4]int16)
	contextMargin    func(context uintptr, state uint32, border *[4]int16)
	contextLookup    func(context uintptr, name string, color *[4]float64) bool
	contextFont      func(context uintptr, state uint32) uintptr
	contextString    func(context uintptr, flags uint32) string
	renderBackground func(context, cr uintptr, x, y, width, height float64)
	renderFrame      func(context, cr uintptr, x, y, width, height float64)

	screen       func() uintptr
	screenDPI    func(screen uintptr) float64
	pangoContext func() uintptr
	pangoMetrics func(context, font, language uintptr) uintptr
	fontAscent   func(metrics uintptr) int32
	fontDescent  func(metrics uintptr) int32

	surfaceCreate func(format, width, height int32) uintptr
	surfaceScale  func(surface uintptr, x, y float64)
	surfaceFlush  func(surface uintptr)
	surfaceData   func(surface uintptr) *byte
	surfaceStride func(surface uintptr) int32
	surfaceFree   func(surface uintptr)
	cairoCreate   func(surface uintptr) uintptr
	cairoFree     func(cr uintptr)
}

func load() error {
	lib, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return errors.New("no GTK 3")
	}
	g := &gtk
	// A library's symbols include those of the ones it needs: Cairo's, Pango's.
	for name, f := range map[string]any{
		"setenv":                               &g.setenv,
		"gtk_init_check":                       &g.initCheck,
		"gtk_widget_path_new":                  &g.pathNew,
		"gtk_widget_path_append_type":          &g.pathAppendType,
		"gtk_widget_path_iter_set_object_name": &g.pathSetName,
		"gtk_widget_path_iter_add_class":       &g.pathAddClass,
		"gtk_widget_path_iter_set_state":       &g.pathSetState,
		"gtk_widget_path_copy":                 &g.pathCopy,
		"gtk_widget_get_type":                  &g.widgetType,
		"gtk_style_context_new":                &g.contextNew,
		"gtk_style_context_set_path":           &g.contextSetPath,
		"gtk_style_context_set_parent":         &g.contextSetParent,
		"gtk_style_context_set_state":          &g.contextSetState,
		"gtk_style_context_set_scale":          &g.contextSetScale,
		"gtk_style_context_get_property":       &g.contextProperty,
		"gtk_style_context_get_color":          &g.contextColor,
		"gtk_style_context_get_border":         &g.contextBorder,
		"gtk_style_context_get_padding":        &g.contextPadding,
		"gtk_style_context_get_margin":         &g.contextMargin,
		"gtk_style_context_lookup_color":       &g.contextLookup,
		"gtk_style_context_get_font":           &g.contextFont,
		"gtk_style_context_to_string":          &g.contextString,
		"gdk_screen_get_default":               &g.screen,
		"gdk_screen_get_resolution":            &g.screenDPI,
		"gdk_pango_context_get":                &g.pangoContext,
		"pango_context_get_metrics":            &g.pangoMetrics,
		"pango_font_metrics_get_ascent":        &g.fontAscent,
		"pango_font_metrics_get_descent":       &g.fontDescent,
		"gtk_render_background":                &g.renderBackground,
		"gtk_render_frame":                     &g.renderFrame,
		"cairo_image_surface_create":           &g.surfaceCreate,
		"cairo_surface_set_device_scale":       &g.surfaceScale,
		"cairo_surface_flush":                  &g.surfaceFlush,
		"cairo_image_surface_get_data":         &g.surfaceData,
		"cairo_image_surface_get_stride":       &g.surfaceStride,
		"cairo_surface_destroy":                &g.surfaceFree,
		"cairo_create":                         &g.cairoCreate,
		"cairo_destroy":                        &g.cairoFree,
	} {
		symbol, err := purego.Dlsym(lib, name)
		if err != nil {
			return err
		}
		purego.RegisterFunc(f, symbol)
	}
	g.setenv("GTK_CSS_DEBUG", "1", 1) // or it doesn't keep what contextString writes: see fade
	if !g.initCheck(0, 0) {
		return errors.New("GTK 3 has no display")
	}
	return nil
}

// GTK's states of a part (GtkStateFlags).
const (
	stateActive   = 1 << 0
	stateHover    = 1 << 1
	stateDisabled = 1 << 3
	stateFocused  = 1 << 5
	stateBackdrop = 1 << 6 // of a window that isn't in use
	stateChecked  = 1 << 11
)

// A node is a part of a window: its place in the tree, and how it's drawn.
type node struct {
	path    uintptr
	context uintptr
	state   uint32
}

// child is a part of a part, by its name and classes as CSS has them,
// "button.close", in a state.
func (n node) child(name string, state uint32) node {
	path := gtk.pathNew()
	if n.path != 0 {
		path = gtk.pathCopy(n.path)
	}
	classes := strings.Split(name, ".")
	pos := gtk.pathAppendType(path, gtk.widgetType())
	gtk.pathSetName(path, pos, classes[0])
	for _, class := range classes[1:] {
		gtk.pathAddClass(path, pos, class)
	}
	gtk.pathSetState(path, pos, state)

	c := node{path, gtk.contextNew(), state}
	gtk.contextSetPath(c.context, path)
	if n.context != 0 {
		gtk.contextSetParent(c.context, n.context)
	}
	gtk.contextSetState(c.context, state)
	return c
}

// sides are what's at the top, right, bottom and left of something.
type sides struct{ top, right, bottom, left int }

// sidesOf reads a GtkBorder, which has them in an order of its own.
func (n node) sidesOf(get func(uintptr, uint32, *[4]int16)) sides {
	var b [4]int16
	get(n.context, n.state, &b)
	return sides{left: int(b[0]), right: int(b[1]), top: int(b[2]), bottom: int(b[3])}
}

func (s sides) css() string {
	return fmt.Sprintf("%dpx %dpx %dpx %dpx", s.top, s.right, s.bottom, s.left)
}

func (n node) margin() sides { return n.sidesOf(gtk.contextMargin) }

// size is how much room it takes, with so much in it, or as much as it says at
// least.
func (n node) size(width, height int) (int, int) {
	least := func(name string) int {
		var v gvalue
		gtk.contextProperty(n.context, name, n.state, &v)
		return int(int32(v.data[0]))
	}
	around := n.inside()
	return max(width, least("min-width")) + around.left + around.right,
		max(height, least("min-height")) + around.top + around.bottom
}

// inside is what it has between its edge and what's in it.
func (n node) inside() sides {
	return n.sidesOf(gtk.contextBorder).add(n.sidesOf(gtk.contextPadding))
}

func (s sides) add(o sides) sides {
	return sides{s.top + o.top, s.right + o.right, s.bottom + o.bottom, s.left + o.left}
}

func (n node) text() string {
	var c [4]float64
	gtk.contextColor(n.context, n.state, &c)
	return cssRGBA(c)
}

// line is the height of a line of its text, in the user's font. Larger text,
// which GTK has as more dots per inch, isn't counted: WebKitGTK magnifies all of
// the page for it.
func (n node) line() int {
	metrics := gtk.pangoMetrics(gtk.pangoContext(), gtk.contextFont(n.context, n.state), 0)
	const unit = 1024 // PANGO_SCALE
	height := float64(gtk.fontAscent(metrics)+gtk.fontDescent(metrics)) / unit
	return int(math.Ceil(height * 96 / gtk.screenDPI(gtk.screen())))
}

// fade is how it comes to look so, as CSS has it: "0.2s ease-out". GTK has no
// function that tells, but writes it with the rest of a part's style, a line for
// each property that the theme sets, meant for debugging. Only the first is
// used, where a theme has several: a page fades the picture whole.
func (n node) fade() string {
	const showStyle = 1 << 1 // GTK_STYLE_CONTEXT_PRINT_SHOW_STYLE
	style := gtk.contextString(n.context, showStyle)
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

func cssRGBA(c [4]float64) string {
	byte := func(v float64) int { return int(math.Round(v * 255)) }
	return fmt.Sprintf("rgb(%d %d %d / %.3g)", byte(c[0]), byte(c[1]), byte(c[2]), c[3])
}

// icon is how big an icon in a part is.
const icon = 16

// pictureMargin is how much a picture has around a part, for its shadow: which
// gtk3.css knows.
const pictureMargin = 4

// picture is the part drawn at a size, as CSS has it, with so many pixels to one
// of CSS's. One that's as wide as the window has the window's corners at its ends,
// which are cut off.
func (n node) picture(scale, width, height int, whole bool) string {
	g := &gtk
	g.contextSetScale(n.context, int32(scale))
	w, h := (width+2*pictureMargin)*scale, (height+2*pictureMargin)*scale
	surface := g.surfaceCreate(0, int32(w), int32(h)) // CAIRO_FORMAT_ARGB32
	defer g.surfaceFree(surface)
	g.surfaceScale(surface, float64(scale), float64(scale))
	cr := g.cairoCreate(surface)
	left, across := float64(pictureMargin), float64(width)
	if whole {
		left, across = left-100, across+200
	}
	g.renderBackground(n.context, cr, left, pictureMargin, across, float64(height))
	g.renderFrame(n.context, cr, left, pictureMargin, across, float64(height))
	g.cairoFree(cr)
	g.surfaceFlush(surface)

	stride := int(g.surfaceStride(surface))
	data := unsafe.Slice(g.surfaceData(surface), stride*h)
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			p := *(*uint32)(unsafe.Pointer(&data[y*stride+x*4]))
			img.Set(x, y, color.RGBA{A: uint8(p >> 24), R: uint8(p >> 16), G: uint8(p >> 8), B: uint8(p)})
		}
	}
	var b bytes.Buffer
	(&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&b, img)
	return "url(data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes()) + ")"
}

// A sheet is a rule being written; and one with its pictures for a screen with a
// pixel to one of CSS's, which a theme may have images of its own for. The others
// are for two, and any other number. (There's image-set for this, but WebKitGTK
// shows nothing as one fades to another.)
type sheet struct{ css, lowDPI strings.Builder }

func (t *sheet) set(name, value string) { fmt.Fprintf(&t.css, "  --%s: %s;\n", name, value) }

func (t *sheet) px(name string, n int) { t.set(name, fmt.Sprintf("%dpx", n)) }

// states are the states of a part that a page shows, by what the style sheet
// calls them.
var states = map[string]uint32{
	"": 0, "-hover": stateHover, "-active": stateHover | stateActive, "-disabled": stateDisabled, "-focus": stateFocused, "-front": stateChecked,
}

// parts writes the parts of a window, in use, or behind another (the backdrop).
func (t *sheet) parts(backdrop bool) {
	var everywhere uint32
	if backdrop {
		everywhere = stateBackdrop
	}
	const window = "window.background.csd "
	const bar = window + "headerbar.titlebar "
	const header = window + "notebook header.top "
	const tab = header + "tabs tab "
	// at is the part at the end of a path, "headerbar.titlebar entry", in a state.
	at := func(path string, state uint32) node {
		var n node
		names := strings.Fields(path)
		for _, name := range names[:len(names)-1] {
			n = n.child(name, everywhere)
		}
		return n.child(names[len(names)-1], everywhere|state)
	}
	// draw writes a part, in those of its states there are.
	draw := func(name, path string, width, height int, in ...string) {
		for _, state := range append([]string{""}, in...) {
			n := at(path, states[state])
			whole := path == bar || path == header
			t.set("gtk-"+name+state, n.picture(2, width, height, whole))
			fmt.Fprintf(&t.lowDPI, "  --gtk-%s: %s;\n", name+state, n.picture(1, width, height, whole))
			t.set("gtk-"+name+state+"-fade", n.fade())
			if strings.Contains(path, "button") {
				inside := "image"
				if strings.Contains(path, ".text-button") {
					inside = "label"
				}
				n = n.child(inside, everywhere) // a theme may draw an icon itself, and hide the button's
			}
			t.set("gtk-"+name+state+"-text", n.text())
		}
	}

	// What's in the bar is as high as it is, but for its own margins.
	button, field := at(bar+"button.image-button", 0), at(bar+"entry", 0)
	line := field.line()
	buttonWidth, buttonHeight := button.size(icon, icon)
	_, fieldHeight := field.size(0, line)
	_, barHeight := at(bar, 0).size(0, max(
		buttonHeight+button.margin().top+button.margin().bottom,
		fieldHeight+field.margin().top+field.margin().bottom))
	inner := barHeight - at(bar, 0).inside().top - at(bar, 0).inside().bottom
	buttonHeight = inner - button.margin().top - button.margin().bottom
	fieldHeight = inner - field.margin().top - field.margin().bottom
	draw("bar", bar, 32, barHeight)
	draw("button", bar+"button.image-button", buttonWidth, buttonHeight, "-hover", "-active", "-disabled")
	draw("field", bar+"entry", 64, fieldHeight, "-focus")

	for _, name := range []string{"minimize", "maximize", "close"} {
		path := bar + "box.right.horizontal button.titlebutton." + name
		width, height := at(path, 0).size(icon, icon)
		draw(name, path, width, height, "-hover", "-active")
		if !backdrop {
			t.px("gtk-"+name+"-width", width)
			t.px("gtk-"+name+"-height", height)
			t.set("gtk-"+name+"-margin", at(path, 0).margin().css())
		}
	}

	// The tabs' own margins, and within them what the strip has around them: which
	// they may be over, as one in front is over the line under them all.
	const closer = tab + "button.flat.image-button"
	_, tabHeight := at(tab, 0).size(0, max(icon+8, line))
	around := at(tab, 0).margin().add(at(header, 0).inside())
	strip := tabHeight + around.top + around.bottom
	draw("tabs", header, 32, strip)
	draw("tab", tab, 64, tabHeight, "-hover", "-front")
	draw("tab-close", closer, icon+8, icon+8, "-hover", "-active")

	const answer = "messagedialog.background.csd box.vertical.dialog-vbox box.horizontal.dialog-action-box buttonbox.linked.horizontal.dialog-action-area button.text-button"
	_, answerHeight := at(answer, 0).size(0, max(24, line))
	draw("answer", answer, 64, answerHeight, "-hover", "-active")

	if backdrop {
		return // the rest is as it was
	}
	root := at(window, 0)
	for _, name := range []string{"bg", "fg", "base", "text", "selected"} {
		theirs := "theme_" + name + "_color"
		if name == "selected" {
			theirs = "theme_selected_bg_color"
		}
		var c [4]float64
		if !gtk.contextLookup(root.context, theirs, &c) {
			continue
		}
		t.set("theme-"+name, cssRGBA(c))
		if name == "bg" {
			scheme := "light"
			if c[0]+c[1]+c[2] < 1.5 {
				scheme = "dark"
			}
			fmt.Fprintf(&t.css, "  color-scheme: %s;\n", scheme)
		}
	}
	t.px("bar-height", barHeight)
	t.px("tool-width", buttonWidth)
	t.px("tool-height", buttonHeight)
	t.px("gtk-field-height", fieldHeight)
	t.px("strip-height", strip)
	t.px("gtk-tab-height", tabHeight)
	t.set("gtk-tab-margin", around.css())
	t.px("gtk-answer-height", answerHeight)
}
