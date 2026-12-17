package ui

/*
#cgo pkg-config: gtk4
#cgo CFLAGS: -Os -Wno-deprecated-declarations
#cgo LDFLAGS: -Wl,--as-needed
#include <stdlib.h>
#include "gtk_bridge.h"
*/
import "C"

import (
	"sync"
	"unsafe"
)

const (
	alignStart  = int(C.GTK_ALIGN_START)
	alignEnd    = int(C.GTK_ALIGN_END)
	alignCenter = int(C.GTK_ALIGN_CENTER)

	shortcutSearch  = 1
	shortcutRefresh = 2
	shortcutEscape  = 3

	rowCallbackBase     uint32 = 1_000_000
	sidebarCallbackBase uint32 = 500_000
)

var (
	cbMu             sync.Mutex
	nextPermID       uint32 = 1
	nextSidebarID    uint32 = sidebarCallbackBase
	nextRowID        uint32 = rowCallbackBase
	nextIdleID       uint32 = 1
	nextTimeoutID    uint32 = 1
	permHandlers            = make(map[uint32]func())
	sidebarHandlers         = make(map[uint32]func())
	rowHandlers             = make(map[uint32]func())
	closeHandlers           = make(map[uint32]func())
	idleHandlers            = make(map[uint32]func())
	timeoutHandlers         = make(map[uint32]func() bool)
	shortcutHandlers        = make(map[uint32]func(int) bool)
)

func regPerm(fn func()) C.uint {
	cbMu.Lock()
	id := nextPermID
	nextPermID++
	permHandlers[id] = fn
	cbMu.Unlock()
	return C.uint(id)
}

func unregPerm(ids []C.uint) {
	if len(ids) == 0 {
		return
	}
	cbMu.Lock()
	for _, id := range ids {
		delete(permHandlers, uint32(id))
	}
	cbMu.Unlock()
}

func regSidebar(fn func()) C.uint {
	cbMu.Lock()
	id := nextSidebarID
	nextSidebarID++
	sidebarHandlers[id] = fn
	cbMu.Unlock()
	return C.uint(id)
}

func resetSidebarHandlers() {
	cbMu.Lock()
	sidebarHandlers = make(map[uint32]func())
	nextSidebarID = sidebarCallbackBase
	cbMu.Unlock()
}

func regRow(fn func()) C.uint {
	cbMu.Lock()
	id := nextRowID
	nextRowID++
	rowHandlers[id] = fn
	cbMu.Unlock()
	return C.uint(id)
}

func resetRowHandlers() {
	cbMu.Lock()
	rowHandlers = make(map[uint32]func())
	nextRowID = rowCallbackBase
	cbMu.Unlock()
}

func regClose(fn func()) C.uint {
	cbMu.Lock()
	id := nextPermID
	nextPermID++
	closeHandlers[id] = fn
	cbMu.Unlock()
	return C.uint(id)
}

func regShortcut(fn func(int) bool) C.uint {
	cbMu.Lock()
	id := nextPermID
	nextPermID++
	shortcutHandlers[id] = fn
	cbMu.Unlock()
	return C.uint(id)
}

func idleAdd(fn func()) {
	cbMu.Lock()
	id := nextIdleID
	nextIdleID++
	idleHandlers[id] = fn
	cbMu.Unlock()
	C.ui_idle_add(C.uint(id))
}

func timeoutAdd(ms uint32, fn func() bool) {
	cbMu.Lock()
	id := nextTimeoutID
	nextTimeoutID++
	timeoutHandlers[id] = fn
	cbMu.Unlock()
	C.ui_timeout_add(C.uint(ms), C.uint(id))
}

//export goSignalCallback
func goSignalCallback(id C.uint) {
	uid := uint32(id)
	cbMu.Lock()
	var fn func()
	switch {
	case uid >= rowCallbackBase:
		fn = rowHandlers[uid]
	case uid >= sidebarCallbackBase:
		fn = sidebarHandlers[uid]
	default:
		fn = permHandlers[uid]
	}
	cbMu.Unlock()
	if fn != nil {
		fn()
	}
}

//export goCloseRequestCallback
func goCloseRequestCallback(id C.uint) C.gboolean {
	uid := uint32(id)
	cbMu.Lock()
	fn := closeHandlers[uid]
	delete(closeHandlers, uid)
	cbMu.Unlock()
	if fn != nil {
		fn()
	}
	return C.FALSE
}

//export goIdleCallback
func goIdleCallback(id C.uint) C.gboolean {
	uid := uint32(id)
	cbMu.Lock()
	fn := idleHandlers[uid]
	delete(idleHandlers, uid)
	cbMu.Unlock()
	if fn != nil {
		fn()
	}
	return C.G_SOURCE_REMOVE
}

//export goTimeoutCallback
func goTimeoutCallback(id C.uint) C.gboolean {
	uid := uint32(id)
	cbMu.Lock()
	fn := timeoutHandlers[uid]
	cbMu.Unlock()
	if fn != nil && fn() {
		return C.G_SOURCE_CONTINUE
	}
	cbMu.Lock()
	delete(timeoutHandlers, uid)
	cbMu.Unlock()
	return C.G_SOURCE_REMOVE
}

//export goShortcutCallback
func goShortcutCallback(id C.uint, action C.int) C.gboolean {
	uid := uint32(id)
	cbMu.Lock()
	fn := shortcutHandlers[uid]
	cbMu.Unlock()
	if fn != nil && fn(int(action)) {
		return C.TRUE
	}
	return C.FALSE
}

func withCStr(s string, fn func(*C.char)) {
	cs := C.CString(s)
	defer C.free(unsafe.Pointer(cs))
	fn(cs)
}

func b2i(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

func addCSSClass(w *C.GtkWidget, cls string) {
	withCStr(cls, func(cs *C.char) { C.ui_widget_add_css_class(w, cs) })
}

func removeCSSClass(w *C.GtkWidget, cls string) {
	withCStr(cls, func(cs *C.char) { C.ui_widget_remove_css_class(w, cs) })
}

func setTooltip(w *C.GtkWidget, tip string) {
	withCStr(tip, func(cs *C.char) { C.ui_widget_set_tooltip(w, cs) })
}

func setLabelText(lbl *C.GtkWidget, text string) {
	withCStr(text, func(cs *C.char) { C.ui_label_set_text(lbl, cs) })
}

func setButtonLabel(btn *C.GtkWidget, text string) {
	withCStr(text, func(cs *C.char) { C.ui_button_set_label(btn, cs) })
}

func newLabel(text string) *C.GtkWidget {
	var w *C.GtkWidget
	withCStr(text, func(cs *C.char) { w = C.ui_label_new(cs) })
	return w
}

func newIcon(name string, px int) *C.GtkWidget {
	var w *C.GtkWidget
	withCStr(name, func(cs *C.char) { w = C.ui_icon_new(cs, C.int(px)) })
	return w
}

func newButton(label string) *C.GtkWidget {
	var w *C.GtkWidget
	withCStr(label, func(cs *C.char) { w = C.ui_button_new(cs) })
	return w
}

func newIconLabelButton(icon, label string) *C.GtkWidget {
	var w *C.GtkWidget
	withCStr(icon, func(ci *C.char) {
		withCStr(label, func(cl *C.char) {
			w = C.ui_button_new_icon_label(ci, cl)
		})
	})
	return w
}

func connectPerm(w *C.GtkWidget, sig string, fn func()) C.uint {
	id := regPerm(fn)
	withCStr(sig, func(cs *C.char) { C.ui_connect_signal(w, cs, id) })
	return id
}

func trimMemory() {
	C.ui_malloc_trim()
}

func connectSidebar(w *C.GtkWidget, sig string, fn func()) {
	withCStr(sig, func(cs *C.char) { C.ui_connect_signal(w, cs, regSidebar(fn)) })
}

func connectRow(w *C.GtkWidget, sig string, fn func()) {
	withCStr(sig, func(cs *C.char) { C.ui_connect_signal(w, cs, regRow(fn)) })
}

func getTextViewText(tv *C.GtkWidget) string {
	cs := C.ui_text_view_get_text(tv)
	if cs == nil {
		return ""
	}
	defer C.ui_free_str(cs)
	return C.GoString(cs)
}
