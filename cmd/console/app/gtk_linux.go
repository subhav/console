//go:build purego && !nowails

package app

import (
	"errors"
	"reflect"
	"sync"

	"github.com/ebitengine/purego"
)

// gtk is what this asks of GTK itself: what Wails doesn't.
// Each has the name its library has for it.
var gtk struct {
	boxNew            func(orientation, spacing int32) uintptr         `c:"gtk_box_new"`
	setVisible        func(widget uintptr, visible bool)               `c:"gtk_widget_set_visible"`
	setOverflow       func(widget uintptr, overflow int32)             `c:"gtk_widget_set_overflow"`
	getStateFlags     func(widget uintptr) uint32                      `c:"gtk_widget_get_state_flags"`
	setTitlebar       func(window, titlebar uintptr)                   `c:"gtk_window_set_titlebar"`
	initCheck         func() bool                                      `c:"gtk_init_check"`
	settingsDefault   func() uintptr                                   `c:"gtk_settings_get_default"`
	objectGetProperty func(object uintptr, name string, value *gvalue) `c:"g_object_get_property"`
	objectSetProperty func(object uintptr, name string, value *gvalue) `c:"g_object_set_property"`
	valueInit         func(value *gvalue, gtype uintptr) *gvalue       `c:"g_value_init"`
	valueGetString    func(value *gvalue) string                       `c:"g_value_get_string"`
	valueUnset        func(value *gvalue)                              `c:"g_value_unset"`

	displayGetDefault     func() uintptr                                   `c:"gdk_display_get_default"`
	cssProviderNew        func() uintptr                                   `c:"gtk_css_provider_new"`
	cssProviderLoad       func(provider uintptr, css string, length int)   `c:"gtk_css_provider_load_from_data"`
	addProviderForDisplay func(display, provider uintptr, priority uint32) `c:"gtk_style_context_add_provider_for_display"`

	// For drawing the theme, with those of Pango's and Cairo's that takes.
	setenv         func(name, value string, overwrite int32) int32                                                                 `c:"setenv"`
	objectNew      func(gtype uintptr, property, value string, end uintptr) uintptr                                                `c:"g_object_new"`
	objectRefSink  func(object uintptr) uintptr                                                                                    `c:"g_object_ref_sink"`
	resetSetting   func(settings uintptr, name string)                                                                             `c:"gtk_settings_reset_property"`
	boxType        func() uintptr                                                                                                  `c:"gtk_box_get_type"`
	addClass       func(widget uintptr, class string)                                                                              `c:"gtk_widget_add_css_class"`
	setStateFlags  func(widget uintptr, flags uint32, clear bool)                                                                  `c:"gtk_widget_set_state_flags"`
	setSizeRequest func(widget uintptr, width, height int32)                                                                       `c:"gtk_widget_set_size_request"`
	measure        func(widget uintptr, orientation, forSize int32, least, natural *int32, leastBaseline, naturalBaseline uintptr) `c:"gtk_widget_measure"`

	styleContext     func(widget uintptr) uintptr                             `c:"gtk_widget_get_style_context"`
	styleSetScale    func(style uintptr, scale int32)                         `c:"gtk_style_context_set_scale"`
	styleColor       func(style uintptr, color *[4]float32)                   `c:"gtk_style_context_get_color"`
	styleBorder      func(style uintptr, border *[4]int16)                    `c:"gtk_style_context_get_border"`
	stylePadding     func(style uintptr, border *[4]int16)                    `c:"gtk_style_context_get_padding"`
	styleMargin      func(style uintptr, border *[4]int16)                    `c:"gtk_style_context_get_margin"`
	styleLookupColor func(style uintptr, name string, color *[4]float32) bool `c:"gtk_style_context_lookup_color"`
	styleString      func(style uintptr, flags uint32) string                 `c:"gtk_style_context_to_string"`
	renderBackground func(style, cr uintptr, x, y, width, height float64)     `c:"gtk_render_background"`
	renderFrame      func(style, cr uintptr, x, y, width, height float64)     `c:"gtk_render_frame"`

	pangoContext func(widget uintptr) uintptr                  `c:"gtk_widget_get_pango_context"`
	pangoDPI     func(context uintptr) float64                 `c:"pango_cairo_context_get_resolution"`
	pangoMetrics func(context, font, language uintptr) uintptr `c:"pango_context_get_metrics"`
	metricsUnref func(metrics uintptr)                         `c:"pango_font_metrics_unref"`
	fontAscent   func(metrics uintptr) int32                   `c:"pango_font_metrics_get_ascent"`
	fontDescent  func(metrics uintptr) int32                   `c:"pango_font_metrics_get_descent"`

	surfaceCreate   func(format, width, height int32) uintptr `c:"cairo_image_surface_create"`
	surfaceSetScale func(surface uintptr, x, y float64)       `c:"cairo_surface_set_device_scale"`
	surfaceFlush    func(surface uintptr)                     `c:"cairo_surface_flush"`
	surfaceData     func(surface uintptr) *uint32             `c:"cairo_image_surface_get_data"`
	surfaceDestroy  func(surface uintptr)                     `c:"cairo_surface_destroy"`
	cairoCreate     func(surface uintptr) uintptr             `c:"cairo_create"`
	cairoDestroy    func(cr uintptr)                          `c:"cairo_destroy"`

	// For the title bar's clicks.
	gestureClickNew     func() uintptr                        `c:"gtk_gesture_click_new"`
	gestureSetButton    func(gesture uintptr, button uint32)  `c:"gtk_gesture_single_set_button"`
	controllerSetPhase  func(controller uintptr, phase int32) `c:"gtk_event_controller_set_propagation_phase"`
	controllerEvent     func(controller uintptr) uintptr      `c:"gtk_event_controller_get_current_event"`
	widgetAddController func(widget, controller uintptr)      `c:"gtk_widget_add_controller"`
	eventRef            func(event uintptr) uintptr           `c:"gdk_event_ref"`
	eventUnref          func(event uintptr)                   `c:"gdk_event_unref"`
	nativeGetSurface    func(native uintptr) uintptr          `c:"gtk_native_get_surface"`
	toplevelLower       func(toplevel uintptr) bool           `c:"gdk_toplevel_lower"`
	toplevelWindowMenu  func(toplevel, event uintptr) bool    `c:"gdk_toplevel_show_window_menu"`

	// For menus.
	windowGetChild       func(window uintptr) uintptr                                                             `c:"gtk_window_get_child"`
	menuNew              func() uintptr                                                                           `c:"g_menu_new"`
	menuAppendSection    func(menu, label, section uintptr)                                                       `c:"g_menu_append_section"`
	menuAppendItem       func(menu, item uintptr)                                                                 `c:"g_menu_append_item"`
	menuItemNew          func(label, action string) uintptr                                                       `c:"g_menu_item_new"`
	menuItemSetAttribute func(item uintptr, name string, value uintptr)                                           `c:"g_menu_item_set_attribute_value"`
	variantNewString     func(s string) uintptr                                                                   `c:"g_variant_new_string"`
	variantGetString     func(v, length uintptr) string                                                           `c:"g_variant_get_string"`
	variantTypeNew       func(s string) uintptr                                                                   `c:"g_variant_type_new"`
	simpleActionNew      func(name string, parameter uintptr) uintptr                                             `c:"g_simple_action_new"`
	simpleActionStateful func(name string, parameter, state uintptr) uintptr                                      `c:"g_simple_action_new_stateful"`
	simpleActionGroupNew func() uintptr                                                                           `c:"g_simple_action_group_new"`
	actionMapAdd         func(group, action uintptr)                                                              `c:"g_action_map_add_action"`
	insertActionGroup    func(widget uintptr, name string, group uintptr)                                         `c:"gtk_widget_insert_action_group"`
	popoverMenuNew       func(menu uintptr) uintptr                                                               `c:"gtk_popover_menu_new_from_model"`
	popoverSetPointingTo func(popover uintptr, rect *gdkRectangle)                                                `c:"gtk_popover_set_pointing_to"`
	popoverSetHasArrow   func(popover uintptr, has bool)                                                          `c:"gtk_popover_set_has_arrow"`
	popoverPopup         func(popover uintptr)                                                                    `c:"gtk_popover_popup"`
	widgetSetHalign      func(widget uintptr, align int32)                                                        `c:"gtk_widget_set_halign"`
	widgetSetParent      func(widget, parent uintptr)                                                             `c:"gtk_widget_set_parent"`
	widgetUnparent       func(widget uintptr)                                                                     `c:"gtk_widget_unparent"`
	signalConnect        func(object uintptr, signal string, callback, data, destroy uintptr, flags int32) uint64 `c:"g_signal_connect_data"`
	idleAdd              func(callback, data uintptr) uint32                                                      `c:"g_idle_add"`
	objectUnref          func(object uintptr)                                                                     `c:"g_object_unref"`

	// For dragging tabs.
	bytesNew                  func(data []byte, size int) uintptr                                            `c:"g_bytes_new"`
	bytesUnref                func(bytes uintptr)                                                            `c:"g_bytes_unref"`
	typeName                  func(instance uintptr) string                                                  `c:"g_type_name_from_instance"`
	textureNewFromBytes       func(bytes, err uintptr) uintptr                                               `c:"gdk_texture_new_from_bytes"`
	textureGetWidth           func(texture uintptr) int32                                                    `c:"gdk_texture_get_width"`
	textureGetHeight          func(texture uintptr) int32                                                    `c:"gdk_texture_get_height"`
	pictureNew                func(paintable uintptr) uintptr                                                `c:"gtk_picture_new_for_paintable"`
	snapshotNew               func() uintptr                                                                 `c:"gtk_snapshot_new"`
	snapshotAppendTexture     func(snapshot, texture uintptr, bounds *[4]float32)                            `c:"gtk_snapshot_append_texture"`
	snapshotFreeToPaintable   func(snapshot uintptr, size *[2]float32) uintptr                               `c:"gtk_snapshot_free_to_paintable"`
	widgetSetOpacity          func(widget uintptr, opacity float64)                                          `c:"gtk_widget_set_opacity"`
	displayGetDefaultSeat     func(display uintptr) uintptr                                                  `c:"gdk_display_get_default_seat"`
	displayIsComposited       func(display uintptr) bool                                                     `c:"gdk_display_is_composited"`
	seatGetPointer            func(seat uintptr) uintptr                                                     `c:"gdk_seat_get_pointer"`
	controllerLegacyNew       func() uintptr                                                                 `c:"gtk_event_controller_legacy_new"`
	widgetFirstChild          func(widget uintptr) uintptr                                                   `c:"gtk_widget_get_first_child"`
	widgetControllers         func(widget uintptr) uintptr                                                   `c:"gtk_widget_observe_controllers"`
	listGetItem               func(list uintptr, i uint32) uintptr                                           `c:"g_list_model_get_item"`
	typeFromName              func(name string) uintptr                                                      `c:"g_type_from_name"`
	signalLookup              func(name string, gtype uintptr) uint32                                        `c:"g_signal_lookup"`
	signalEmit                func(params *gvalue, signal, detail uint32, result *gvalue)                    `c:"g_signal_emitv"`
	valueSetObject            func(value *gvalue, object uintptr)                                            `c:"g_value_set_object"`
	valueSetString            func(value *gvalue, s string)                                                  `c:"g_value_set_string"`
	valueSetInt               func(value *gvalue, n int32)                                                   `c:"g_value_set_int"`
	eventType                 func(event uintptr) int32                                                      `c:"gdk_event_get_event_type"`
	eventButton               func(event uintptr) uint32                                                     `c:"gdk_button_event_get_button"`
	surfaceGetDevicePosition  func(surface, device uintptr, x, y *float64, modifiers *uint32) bool           `c:"gdk_surface_get_device_position"`
	nativeGetSurfaceTransform func(native uintptr, x, y *float64)                                            `c:"gtk_native_get_surface_transform"`
	contentForBytes           func(mime string, bytes uintptr) uintptr                                       `c:"gdk_content_provider_new_for_bytes"`
	contentUnion              func(providers *uintptr, n uint) uintptr                                       `c:"gdk_content_provider_new_union"`
	formatsNew                func(mimes []*byte, n uint32) uintptr                                          `c:"gdk_content_formats_new"`
	dragBegin                 func(surface, device, content uintptr, actions uint32, dx, dy float64) uintptr `c:"gdk_drag_begin"`
	dragSetHotspot            func(drag uintptr, x, y int32)                                                 `c:"gdk_drag_set_hotspot"`
	dragIconFor               func(drag uintptr) uintptr                                                     `c:"gtk_drag_icon_get_for_drag"`
	dragIconSetChild          func(icon, child uintptr)                                                      `c:"gtk_drag_icon_set_child"`
	dropTargetNew             func(formats uintptr, actions uint32) uintptr                                  `c:"gtk_drop_target_async_new"`
	dropFinish                func(drop uintptr, action uint32)                                              `c:"gdk_drop_finish"`

	// Nil without libadwaita.
	adwInit           func()
	adwStyle          func() uintptr
	adwHighContrast   func(style uintptr) bool
	adwSetColorScheme func(style uintptr, scheme int32)
}

// gvalue is a GValue.
type gvalue struct {
	gtype uintptr
	data  [2]uint64
}

type gdkRectangle struct{ x, y, width, height int32 }

const (
	gtypeBool         = 5 << 2  // G_TYPE_BOOLEAN
	gtypeInt          = 6 << 2  // G_TYPE_INT
	gtypeDouble       = 15 << 2 // G_TYPE_DOUBLE
	gtypeString       = 16 << 2 // G_TYPE_STRING
	gtkAlignStart     = 1
	gtkPhaseCapture   = 1
	gtkOverflowHidden = 1
	gtkBackdrop       = 1 << 6
	gdkActionMove     = 1 << 1
	gdkButtonPress    = 2
	gdkButtonRelease  = 3
	gdkTouchBegin     = 17
	gdkCancelNoTarget = 0
	gtkPriorityApp    = 600 // GTK_STYLE_PROVIDER_PRIORITY_APPLICATION: over the theme
)

// noWebView is why there's no WebKitGTK to show a page in, if there's none.
// It finds the functions of gtk.
var noWebView = sync.OnceValue(func() error {
	if _, err := purego.Dlopen("libwebkitgtk-6.0.so.4", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
		return errors.New("no WebKitGTK 6.0")
	}
	lib, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
	if err != nil {
		return errors.New("no GTK 4")
	}
	// A library's symbols include those of the ones it needs: GObject's.
	v := reflect.ValueOf(&gtk).Elem()
	for i := range v.NumField() {
		field := v.Type().Field(i)
		name, ok := field.Tag.Lookup("c")
		if !ok {
			continue // libadwaita's
		}
		symbol, err := purego.Dlsym(lib, name)
		if err != nil {
			return err
		}
		// NewAt, as reflect gives no pointer to a field that isn't exported.
		purego.RegisterFunc(reflect.NewAt(field.Type, v.Field(i).Addr().UnsafePointer()).Interface(), symbol)
	}
	if adw, err := purego.Dlopen("libadwaita-1.so.0", purego.RTLD_LAZY|purego.RTLD_GLOBAL); err == nil {
		purego.RegisterLibFunc(&gtk.adwInit, adw, "adw_init")
		purego.RegisterLibFunc(&gtk.adwStyle, adw, "adw_style_manager_get_default")
		purego.RegisterLibFunc(&gtk.adwHighContrast, adw, "adw_style_manager_get_high_contrast")
		purego.RegisterLibFunc(&gtk.adwSetColorScheme, adw, "adw_style_manager_set_color_scheme")
	}
	return nil
})
