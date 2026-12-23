package ui

/*
#include <stdlib.h>
#include "gtk_bridge.h"
*/
import "C"

import (
	"context"
	"fmt"

	"updeck/internal/model"
	"updeck/internal/sources"
)

const removeBtnWidth = 56

// buildRemoveButton returns the row's "Xóa" button, or a spacer that keeps columns aligned.
func (a *App) buildRemoveButton(it model.AppItem) *C.GtkWidget {
	plan, ok := sources.PlanRemove(it)
	if !ok {
		spacer := C.ui_box_new(0, 0)
		C.ui_widget_set_size_request(spacer, removeBtnWidth, -1)
		return spacer
	}
	btn := newButton("Xóa")
	addCSSClass(btn, "row-action-btn")
	addCSSClass(btn, "danger-btn")
	C.ui_widget_set_size_request(btn, removeBtnWidth, -1)
	C.ui_widget_set_valign(btn, C.int(alignCenter))
	C.ui_widget_set_sensitive(btn, b2i(!a.busy))
	setTooltip(btn, "Gỡ cài đặt "+it.Name)
	connectRow(btn, "clicked", func() { a.startRemove(it, plan) })
	return btn
}

func (a *App) startRemove(it model.AppItem, plan sources.RemovePlan) {
	if a.busy {
		return
	}
	a.setBusy(true, fmt.Sprintf("Đang kiểm tra trước khi gỡ %s...", it.Name))
	a.renderList()

	go func() {
		detail, err := sources.PrepareRemove(context.Background(), plan)
		idleAdd(func() {
			if err != nil {
				a.setBusy(false, fmt.Sprintf("Không gỡ được %s: %v", it.Name, err))
				a.setLogOpen(true)
				a.appendLog(fmt.Sprintf("[LỖI] Không gỡ được %s: %v", it.Name, err))
				a.renderList()
				return
			}
			a.confirmRemove(it, plan, detail)
		})
	}()
}

func (a *App) confirmRemove(it model.AppItem, plan sources.RemovePlan, detail string) {
	var dlg *C.GtkWidget
	withCStr("Xác nhận gỡ cài đặt", func(cs *C.char) {
		dlg = C.ui_modal_window_new(a.win, cs, 480, 300)
	})

	box := C.ui_box_new(1, 10)
	C.ui_widget_set_margins(box, 18, 18, 16, 16)

	text := fmt.Sprintf("Gỡ cài đặt %s?\n\nLệnh sẽ chạy: %s", it.Name, plan.Command())
	for _, extra := range []string{plan.Warning, detail} {
		if extra != "" {
			text += "\n\n" + extra
		}
	}
	lbl := newLabel(text)
	C.ui_label_set_xalign(lbl, 0.0)
	C.ui_label_set_wrap(lbl)
	sw := C.ui_scrolled_window_new(1, 180)
	C.ui_scrolled_window_set_no_hscroll(sw)
	C.ui_scrolled_window_set_child(sw, lbl)
	C.ui_box_append(box, sw)

	btnRow := C.ui_box_new(0, 8)
	C.ui_widget_set_halign(btnRow, C.int(alignEnd))
	cancelBtn := newButton("Hủy")
	okBtn := newButton("Gỡ cài đặt")
	addCSSClass(okBtn, "danger-btn")
	C.ui_box_append(btnRow, cancelBtn)
	C.ui_box_append(btnRow, okBtn)
	C.ui_box_append(box, btnRow)

	confirmed := false
	var modalIDs []C.uint
	modalIDs = append(modalIDs,
		connectPerm(cancelBtn, "clicked", func() { C.ui_window_close(dlg) }),
		connectPerm(okBtn, "clicked", func() {
			confirmed = true
			C.ui_window_close(dlg)
		}),
	)
	C.ui_window_connect_close_request(dlg, regClose(func() {
		unregPerm(modalIDs)
		if confirmed {
			a.runRemove(it, plan)
			return
		}
		a.setBusy(false, "Đã hủy gỡ "+it.Name)
		a.renderList()
		trimMemory()
	}))

	C.ui_window_set_child(dlg, box)
	C.ui_window_present(dlg)
	C.ui_widget_grab_focus(cancelBtn)
}

func (a *App) runRemove(it model.AppItem, plan sources.RemovePlan) {
	a.clearLog()
	a.setLogOpen(true)
	a.setBusy(true, fmt.Sprintf("Đang gỡ %s...", it.Name))
	a.appendLog(fmt.Sprintf("=== Gỡ cài đặt %s ===", it.Name))

	go func() {
		err := sources.RunRemove(context.Background(), plan, a.promptSudoPassword, a.appendLog)
		idleAdd(func() {
			if err != nil {
				a.appendLog(fmt.Sprintf("[LỖI] Gỡ %s: %v", it.Name, err))
			} else {
				a.appendLog(fmt.Sprintf("[XONG] Đã gỡ %s. Đang quét lại...", it.Name))
			}
			a.busy = false
			a.startScan()
		})
	}()
}
