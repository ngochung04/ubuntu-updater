package ui

/*
#cgo pkg-config: gtk4
#cgo CFLAGS: -Wno-deprecated-declarations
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

	rowCallbackBase uint32 = 1_000_000
)

var (
	cbMu          sync.Mutex
	nextPermID    uint32 = 1
	nextRowID     uint32 = rowCallbackBase
	nextIdleID    uint32 = 1
	permHandlers         = make(map[uint32]func())
	rowHandlers          = make(map[uint32]func())
	closeHandlers        = make(map[uint32]func())
	idleHandlers         = make(map[uint32]func())
)

func regPerm(fn func()) C.uint {
	cbMu.Lock()
	id := nextPermID
	nextPermID++
	permHandlers[id] = fn
	cbMu.Unlock()
	return C.uint(id)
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

func idleAdd(fn func()) {
	cbMu.Lock()
	id := nextIdleID
	nextIdleID++
	idleHandlers[id] = fn
	cbMu.Unlock()
	C.ui_idle_add(C.uint(id))
}

//export goSignalCallback
func goSignalCallback(id C.uint) {
	uid := uint32(id)
	cbMu.Lock()
	var fn func()
	if uid >= rowCallbackBase {
		fn = rowHandlers[uid]
	} else {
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

func newStringList(items []string) *C.GtkStringList {
	list := C.ui_string_list_new()
	for _, s := range items {
		withCStr(s, func(cs *C.char) {
			C.ui_string_list_append(list, cs)
		})
	}
	return list
}

func addCSSClass(w *C.GtkWidget, cls string) {
	withCStr(cls, func(cs *C.char) { C.ui_widget_add_css_class(w, cs) })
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

func newButton(label string) *C.GtkWidget {
	var w *C.GtkWidget
	withCStr(label, func(cs *C.char) { w = C.ui_button_new(cs) })
	return w
}

func newToggleButton(label string) *C.GtkWidget {
	var w *C.GtkWidget
	withCStr(label, func(cs *C.char) { w = C.ui_toggle_button_new(cs) })
	return w
}

func connectPerm(w *C.GtkWidget, sig string, fn func()) {
	withCStr(sig, func(cs *C.char) { C.ui_connect_signal(w, cs, regPerm(fn)) })
}

func connectRow(w *C.GtkWidget, sig string, fn func()) {
	withCStr(sig, func(cs *C.char) { C.ui_connect_signal(w, cs, regRow(fn)) })
}
