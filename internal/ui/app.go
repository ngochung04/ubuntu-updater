package ui

/*
#cgo pkg-config: gtk4
#cgo CFLAGS: -Wno-deprecated-declarations
#include "gtk_bridge.h"
*/
import "C"

import (
	"context"
	_ "embed"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"sync"

	"ubuntu-updater/internal/model"
	"ubuntu-updater/internal/sources"
)

//go:embed style.css
var styleCSS string

type filterMode int

const (
	filterOutdated filterMode = iota
	filterAll
	filterManualLocal
)

type App struct {
	mgr     *sources.Manager
	version string
	gtkApp  *C.GtkApplication
	win     *C.GtkWidget

	// State (owned by GTK main loop)
	report       model.ScanReport
	selected     map[string]bool
	filter       filterMode
	searchText   string
	sourceFilter string
	sourceList   []string
	busy         bool
	updatingTabs bool

	// Widgets
	spinner     *C.GtkWidget
	subtitleLbl *C.GtkWidget
	refreshBtn  *C.GtkWidget
	aptRefBtn   *C.GtkWidget
	updateBtn   *C.GtkWidget
	tabOutdated *C.GtkWidget
	tabAll      *C.GtkWidget
	tabManual   *C.GtkWidget
	searchEntry *C.GtkWidget
	sourceDrop  *C.GtkWidget
	listBox     *C.GtkWidget
	logExpander *C.GtkWidget
	logView     *C.GtkWidget
	statusLbl   *C.GtkWidget
}

func Run(mgr *sources.Manager, version string) int {
	a := &App{
		mgr:          mgr,
		version:      version,
		selected:     make(map[string]bool),
		filter:       filterOutdated,
		sourceFilter: "Tất cả nguồn",
	}

	withCStr("dev.hungdn.UbuntuUpdater", func(cs *C.char) {
		a.gtkApp = C.ui_app_new(cs)
	})
	C.ui_app_connect_activate(a.gtkApp, regPerm(func() {
		if a.win != nil {
			C.ui_window_present(a.win)
			return
		}
		a.buildUI()
		C.ui_window_present(a.win)
		a.startScan()
	}))
	return int(C.ui_app_run(a.gtkApp))
}

func (a *App) buildUI() {
	withCStr(styleCSS, func(cs *C.char) {
		C.ui_load_css(cs)
	})

	withCStr("Ubuntu Updater", func(cs *C.char) {
		a.win = C.ui_app_window_new(a.gtkApp, cs, 980, 700)
	})

	// HeaderBar
	hb := C.ui_header_bar_new()
	titleBox := C.ui_box_new(1, 0)
	titleLbl := newLabel("Ubuntu Updater")
	addCSSClass(titleLbl, "title")
	a.subtitleLbl = newLabel("Đang chuẩn bị quét...")
	addCSSClass(a.subtitleLbl, "subtitle")
	addCSSClass(a.subtitleLbl, "app-detail")
	C.ui_box_append(titleBox, titleLbl)
	C.ui_box_append(titleBox, a.subtitleLbl)
	C.ui_header_bar_set_title_widget(hb, titleBox)

	a.refreshBtn = newButton("Quét lại")
	connectPerm(a.refreshBtn, "clicked", func() { a.startScan() })
	C.ui_header_bar_pack_start(hb, a.refreshBtn)

	a.aptRefBtn = newButton("Làm mới APT")
	withCStr("Chạy safe-apt update / apt-get update để kéo danh sách gói APT mới nhất", func(cs *C.char) {
		C.ui_widget_set_tooltip(a.aptRefBtn, cs)
	})
	connectPerm(a.aptRefBtn, "clicked", func() { a.startRefreshAPT() })
	C.ui_header_bar_pack_start(hb, a.aptRefBtn)

	a.spinner = C.ui_spinner_new()
	C.ui_spinner_set_running(a.spinner, 0)
	C.ui_header_bar_pack_start(hb, a.spinner)

	a.updateBtn = newButton("Cập nhật đã chọn (0)")
	addCSSClass(a.updateBtn, "suggested-action")
	C.ui_widget_set_sensitive(a.updateBtn, 0)
	connectPerm(a.updateBtn, "clicked", func() { a.startUpdateSelected() })
	C.ui_header_bar_pack_end(hb, a.updateBtn)

	C.ui_window_set_titlebar(a.win, hb)

	// Root vertical box
	root := C.ui_box_new(1, 0)

	// Filter + Search bar
	bar := C.ui_box_new(0, 8)
	addCSSClass(bar, "toolbar-row")

	tabs := C.ui_box_new(0, 0)
	addCSSClass(tabs, "linked")
	a.tabOutdated = newToggleButton("Có bản mới (0)")
	a.tabAll = newToggleButton("Tất cả (0)")
	a.tabManual = newToggleButton("Thủ công / Local (0)")
	C.ui_toggle_button_set_active(a.tabOutdated, 1)

	connectPerm(a.tabOutdated, "toggled", func() { a.onTabToggle(filterOutdated, a.tabOutdated) })
	connectPerm(a.tabAll, "toggled", func() { a.onTabToggle(filterAll, a.tabAll) })
	connectPerm(a.tabManual, "toggled", func() { a.onTabToggle(filterManualLocal, a.tabManual) })

	C.ui_box_append(tabs, a.tabOutdated)
	C.ui_box_append(tabs, a.tabAll)
	C.ui_box_append(tabs, a.tabManual)
	C.ui_box_append(bar, tabs)

	withCStr("Tìm ứng dụng...", func(cs *C.char) {
		a.searchEntry = C.ui_search_entry_new(cs)
	})
	C.ui_widget_set_hexpand(a.searchEntry, 1)
	connectPerm(a.searchEntry, "search-changed", func() {
		a.searchText = strings.ToLower(strings.TrimSpace(C.GoString(C.ui_editable_get_text(a.searchEntry))))
		a.renderList()
	})
	C.ui_box_append(bar, a.searchEntry)

	a.sourceList = []string{"Tất cả nguồn"}
	a.sourceDrop = C.ui_drop_down_new(newStringList(a.sourceList))
	C.ui_connect_notify_selected(a.sourceDrop, regPerm(func() {
		idx := int(C.ui_drop_down_get_selected(a.sourceDrop))
		if idx >= 0 && idx < len(a.sourceList) {
			a.sourceFilter = a.sourceList[idx]
			a.renderList()
		}
	}))
	C.ui_box_append(bar, a.sourceDrop)

	selAllBtn := newButton("Chọn hết")
	connectPerm(selAllBtn, "clicked", func() { a.selectAllVisible(true) })
	clearBtn := newButton("Bỏ chọn")
	connectPerm(clearBtn, "clicked", func() { a.selectAllVisible(false) })
	C.ui_box_append(bar, selAllBtn)
	C.ui_box_append(bar, clearBtn)

	C.ui_box_append(root, bar)

	// Scrollable app list
	scroll := C.ui_scrolled_window_new(1, 0)
	a.listBox = C.ui_box_new(1, 4)
	C.ui_widget_set_margins(a.listBox, 14, 14, 6, 14)
	C.ui_scrolled_window_set_child(scroll, a.listBox)
	C.ui_box_append(root, scroll)

	// Collapsible live log panel
	logWrap := C.ui_box_new(1, 0)
	addCSSClass(logWrap, "log-box")
	withCStr("Nhật ký cập nhật", func(cs *C.char) {
		a.logExpander = C.ui_expander_new(cs)
	})
	logScroll := C.ui_scrolled_window_new(0, 160)
	a.logView = C.ui_text_view_new_log()
	addCSSClass(a.logView, "log-view")
	C.ui_scrolled_window_set_child(logScroll, a.logView)
	C.ui_expander_set_child(a.logExpander, logScroll)
	C.ui_box_append(logWrap, a.logExpander)
	C.ui_box_append(root, logWrap)

	// Status bar
	statusBox := C.ui_box_new(0, 8)
	addCSSClass(statusBox, "status-bar")
	a.statusLbl = newLabel("Sẵn sàng.")
	C.ui_widget_set_halign(a.statusLbl, C.int(alignStart))
	C.ui_widget_set_hexpand(a.statusLbl, 1)
	C.ui_box_append(statusBox, a.statusLbl)
	C.ui_box_append(root, statusBox)

	C.ui_window_set_child(a.win, root)
}

func (a *App) onTabToggle(mode filterMode, btn *C.GtkWidget) {
	if a.updatingTabs {
		return
	}
	if C.ui_toggle_button_get_active(btn) == 0 {
		if a.filter == mode {
			a.updatingTabs = true
			C.ui_toggle_button_set_active(btn, 1)
			a.updatingTabs = false
		}
		return
	}
	a.updatingTabs = true
	a.filter = mode
	C.ui_toggle_button_set_active(a.tabOutdated, b2i(mode == filterOutdated))
	C.ui_toggle_button_set_active(a.tabAll, b2i(mode == filterAll))
	C.ui_toggle_button_set_active(a.tabManual, b2i(mode == filterManualLocal))
	a.updatingTabs = false
	a.renderList()
}

func (a *App) setBusy(busy bool, msg string) {
	a.busy = busy
	C.ui_widget_set_sensitive(a.refreshBtn, b2i(!busy))
	C.ui_widget_set_sensitive(a.aptRefBtn, b2i(!busy))
	C.ui_spinner_set_running(a.spinner, b2i(busy))
	if busy {
		C.ui_widget_set_sensitive(a.updateBtn, 0)
	} else {
		a.refreshUpdateButton()
	}
	if msg != "" {
		setLabelText(a.statusLbl, msg)
	}
}

func (a *App) appendLog(line string) {
	idleAdd(func() {
		withCStr(line, func(cs *C.char) {
			C.ui_text_view_append_line(a.logView, cs)
		})
	})
}

func (a *App) clearLog() {
	C.ui_text_view_clear(a.logView)
}

func (a *App) startScan() {
	if a.busy {
		return
	}
	a.setBusy(true, "Đang quét song song tất cả các nguồn ứng dụng trên máy...")
	setLabelText(a.subtitleLbl, "Đang quét...")

	go func() {
		report := a.mgr.ScanAll(context.Background())
		idleAdd(func() {
			a.report = report
			a.selected = make(map[string]bool)
			for _, it := range report.Items {
				if it.Status == model.StatusOutdated && it.CanUpdate && !it.BlockedBySafeApt {
					a.selected[it.ID] = true
				}
			}
			a.rebuildSourceFilter()
			a.updateCountsAndStatus()
			a.renderList()
			a.setBusy(false, "")
		})
	}()
}

func (a *App) startRefreshAPT() {
	if a.busy {
		return
	}
	a.clearLog()
	C.ui_expander_set_expanded(a.logExpander, 1)
	a.setBusy(true, "Đang làm mới danh sách gói APT...")

	go func() {
		err := a.mgr.RefreshAPT(context.Background(), a.promptSudoPassword, a.appendLog)
		idleAdd(func() {
			if err != nil {
				a.appendLog(fmt.Sprintf("[LỖI] Làm mới APT thất bại: %v", err))
				a.setBusy(false, fmt.Sprintf("Làm mới APT lỗi: %v", err))
				return
			}
			a.appendLog("[XONG] Đã làm mới kho APT — đang quét lại...")
			a.busy = false
			a.startScan()
		})
	}()
}

func (a *App) startUpdateSelected() {
	if a.busy {
		return
	}
	var chosen []model.AppItem
	for _, it := range a.report.Items {
		if a.selected[it.ID] && it.CanUpdate {
			chosen = append(chosen, it)
		}
	}
	if len(chosen) == 0 {
		return
	}
	a.runUpdates(chosen)
}

func (a *App) runUpdates(items []model.AppItem) {
	if a.busy || len(items) == 0 {
		return
	}
	a.clearLog()
	C.ui_expander_set_expanded(a.logExpander, 1)
	a.setBusy(true, fmt.Sprintf("Đang cập nhật %d ứng dụng...", len(items)))

	go func() {
		err := a.mgr.UpdateItems(context.Background(), items, a.promptSudoPassword, a.appendLog)
		idleAdd(func() {
			if err != nil {
				a.appendLog(fmt.Sprintf("[KẾT THÚC CÓ LỖI] %v", err))
			} else {
				a.appendLog("[HOÀN TẤT] Đang quét lại để cập nhật phiên bản mới...")
			}
			a.busy = false
			a.startScan()
		})
	}()
}

func (a *App) promptSudoPassword() (string, bool) {
	type res struct {
		pass string
		ok   bool
	}
	ch := make(chan res, 1)
	var once sync.Once
	finish := func(pass string, ok bool) {
		once.Do(func() { ch <- res{pass: pass, ok: ok} })
	}

	idleAdd(func() {
		var dlg *C.GtkWidget
		withCStr("Xác thực sudo safe-apt", func(cs *C.char) {
			dlg = C.ui_modal_window_new(a.win, cs, 390, 145)
		})

		box := C.ui_box_new(1, 10)
		C.ui_widget_set_margins(box, 16, 16, 14, 14)

		lbl := newLabel("Nhập mật khẩu sudo để chạy /usr/local/sbin/safe-apt:")
		C.ui_widget_set_halign(lbl, C.int(alignStart))
		C.ui_box_append(box, lbl)

		entry := C.ui_password_entry_new()
		C.ui_box_append(box, entry)

		btnRow := C.ui_box_new(0, 8)
		C.ui_widget_set_halign(btnRow, C.int(alignEnd))
		cancelBtn := newButton("Hủy")
		okBtn := newButton("Xác nhận")
		addCSSClass(okBtn, "suggested-action")
		C.ui_box_append(btnRow, cancelBtn)
		C.ui_box_append(btnRow, okBtn)
		C.ui_box_append(box, btnRow)

		submit := func() {
			p := C.GoString(C.ui_editable_get_text(entry))
			C.ui_window_close(dlg)
			finish(p, p != "")
		}
		connectPerm(entry, "activate", submit)
		connectPerm(okBtn, "clicked", submit)
		connectPerm(cancelBtn, "clicked", func() {
			C.ui_window_close(dlg)
			finish("", false)
		})
		C.ui_window_connect_close_request(dlg, regClose(func() {
			finish("", false)
		}))

		C.ui_window_set_child(dlg, box)
		C.ui_window_present(dlg)
	})

	r := <-ch
	return r.pass, r.ok
}

func (a *App) rebuildSourceFilter() {
	seen := make(map[string]bool)
	var list []string
	for _, it := range a.report.Items {
		if !seen[it.Source] {
			seen[it.Source] = true
			list = append(list, it.Source)
		}
	}
	sort.Strings(list)
	a.sourceList = append([]string{"Tất cả nguồn"}, list...)
	a.sourceFilter = "Tất cả nguồn"
	C.ui_drop_down_set_string_list(a.sourceDrop, newStringList(a.sourceList))
	C.ui_drop_down_set_selected(a.sourceDrop, 0)
}

func (a *App) updateCountsAndStatus() {
	var outdated, manualLocal int
	for _, it := range a.report.Items {
		switch it.Status {
		case model.StatusOutdated:
			outdated++
		case model.StatusManual, model.StatusLocal, model.StatusUnknown:
			manualLocal++
		}
	}
	setButtonLabel(a.tabOutdated, fmt.Sprintf("Có bản mới (%d)", outdated))
	setButtonLabel(a.tabAll, fmt.Sprintf("Tất cả (%d)", len(a.report.Items)))
	setButtonLabel(a.tabManual, fmt.Sprintf("Thủ công / Local (%d)", manualLocal))

	aptMode := "apt"
	if a.report.HasSafeApt {
		aptMode = "safe-apt"
	}
	cacheStr := "không rõ"
	if a.report.APTCacheTime != nil {
		cacheStr = a.report.APTCacheTime.Format("15:04 02/01")
	}
	setLabelText(a.subtitleLbl, fmt.Sprintf("%d bản mới · %d app · APT: %s", outdated, len(a.report.Items), aptMode))
	status := fmt.Sprintf("Đã quét %d app trong %.1fs · Cache APT: %s (%s)",
		len(a.report.Items), a.report.DurationSec, cacheStr, aptMode)
	if len(a.report.Errors) > 0 {
		status += fmt.Sprintf(" · %d nguồn lỗi", len(a.report.Errors))
	}
	setLabelText(a.statusLbl, status)
	a.refreshUpdateButton()
}

func (a *App) refreshUpdateButton() {
	count := 0
	for _, it := range a.report.Items {
		if a.selected[it.ID] && it.CanUpdate {
			count++
		}
	}
	setButtonLabel(a.updateBtn, fmt.Sprintf("Cập nhật đã chọn (%d)", count))
	C.ui_widget_set_sensitive(a.updateBtn, b2i(!a.busy && count > 0))
}

func (a *App) visibleItems() []model.AppItem {
	var out []model.AppItem
	for _, it := range a.report.Items {
		switch a.filter {
		case filterOutdated:
			if it.Status != model.StatusOutdated {
				continue
			}
		case filterManualLocal:
			if it.Status != model.StatusManual && it.Status != model.StatusLocal && it.Status != model.StatusUnknown {
				continue
			}
		}
		if a.sourceFilter != "" && a.sourceFilter != "Tất cả nguồn" && it.Source != a.sourceFilter {
			continue
		}
		if a.searchText != "" {
			hay := strings.ToLower(it.Name + " " + it.Source + " " + it.Detail)
			if !strings.Contains(hay, a.searchText) {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

func (a *App) selectAllVisible(sel bool) {
	for _, it := range a.visibleItems() {
		if !it.CanUpdate || it.BlockedBySafeApt {
			continue
		}
		if sel {
			a.selected[it.ID] = true
		} else {
			delete(a.selected, it.ID)
		}
	}
	a.renderList()
	a.refreshUpdateButton()
}

func (a *App) renderList() {
	C.ui_box_clear(a.listBox)
	resetRowHandlers()

	items := a.visibleItems()
	if len(items) == 0 {
		msg := "Không có ứng dụng nào khớp bộ lọc."
		if a.filter == filterOutdated && len(a.report.Items) > 0 && a.searchText == "" {
			msg = "Tất cả ứng dụng kiểm tra được đều đã ở bản mới nhất!"
		}
		empty := newLabel(msg)
		addCSSClass(empty, "empty-state")
		C.ui_box_append(a.listBox, empty)
		return
	}

	var groups []model.Group
	byGroup := make(map[model.Group][]model.AppItem)
	for _, it := range items {
		if _, ok := byGroup[it.Group]; !ok {
			groups = append(groups, it.Group)
		}
		byGroup[it.Group] = append(byGroup[it.Group], it)
	}

	for _, g := range groups {
		gItems := byGroup[g]
		hdr := newLabel(fmt.Sprintf("%s (%d)", g.Label(), len(gItems)))
		C.ui_widget_set_halign(hdr, C.int(alignStart))
		addCSSClass(hdr, "group-title")
		C.ui_box_append(a.listBox, hdr)

		card := C.ui_box_new(1, 0)
		addCSSClass(card, "group-card")
		for idx, it := range gItems {
			C.ui_box_append(card, a.buildRow(it, idx == len(gItems)-1))
		}
		C.ui_box_append(a.listBox, card)
	}
}

func (a *App) buildRow(it model.AppItem, isLast bool) *C.GtkWidget {
	row := C.ui_box_new(0, 10)
	addCSSClass(row, "app-row")
	if isLast {
		addCSSClass(row, "app-row-last")
	}

	cb := C.ui_check_button_new()
	C.ui_widget_set_valign(cb, C.int(alignCenter))
	canSelect := it.CanUpdate && !it.BlockedBySafeApt
	C.ui_widget_set_sensitive(cb, b2i(canSelect))
	C.ui_check_button_set_active(cb, b2i(canSelect && a.selected[it.ID]))
	itemID := it.ID
	connectRow(cb, "toggled", func() {
		if C.ui_check_button_get_active(cb) != 0 {
			a.selected[itemID] = true
		} else {
			delete(a.selected, itemID)
		}
		a.refreshUpdateButton()
	})
	C.ui_box_append(row, cb)

	info := C.ui_box_new(1, 2)
	C.ui_widget_set_hexpand(info, 1)

	topLine := C.ui_box_new(0, 8)
	nameLbl := newLabel(it.Name)
	C.ui_widget_set_halign(nameLbl, C.int(alignStart))
	addCSSClass(nameLbl, "app-name")
	C.ui_box_append(topLine, nameLbl)

	srcLbl := newLabel(it.Source)
	addCSSClass(srcLbl, "source-badge")
	C.ui_box_append(topLine, srcLbl)
	C.ui_box_append(info, topLine)

	if it.Detail != "" {
		detLbl := newLabel(it.Detail)
		C.ui_widget_set_halign(detLbl, C.int(alignStart))
		C.ui_label_set_ellipsize_end(detLbl)
		addCSSClass(detLbl, "app-detail")
		C.ui_box_append(info, detLbl)
	}
	C.ui_box_append(row, info)

	verText, verClass := formatVersionPill(it)
	verLbl := newLabel(verText)
	C.ui_widget_set_valign(verLbl, C.int(alignCenter))
	addCSSClass(verLbl, "ver-pill")
	if verClass != "" {
		addCSSClass(verLbl, verClass)
	}
	C.ui_box_append(row, verLbl)

	itemCopy := it
	if it.CanUpdate && !it.BlockedBySafeApt {
		btnLabel := "Cập nhật"
		if it.Status == model.StatusManual {
			btnLabel = "Chạy update"
		}
		btn := newButton(btnLabel)
		C.ui_widget_set_valign(btn, C.int(alignCenter))
		connectRow(btn, "clicked", func() { a.runUpdates([]model.AppItem{itemCopy}) })
		C.ui_box_append(row, btn)
	} else if it.ActionURL != "" && it.Status == model.StatusOutdated {
		btn := newButton("Mở link tải")
		C.ui_widget_set_valign(btn, C.int(alignCenter))
		url := it.ActionURL
		connectRow(btn, "clicked", func() {
			_ = exec.Command("xdg-open", url).Start()
		})
		C.ui_box_append(row, btn)
	}

	return row
}

func formatVersionPill(it model.AppItem) (string, string) {
	cur := it.InstalledVersion
	if cur == "" {
		cur = "không rõ"
	}
	if it.BlockedBySafeApt {
		return fmt.Sprintf("%s → %s (chặn cài lẻ)", cur, it.LatestVersion), "ver-blocked"
	}
	switch it.Status {
	case model.StatusOutdated:
		return fmt.Sprintf("%s → %s", cur, it.LatestVersion), "ver-outdated"
	case model.StatusUpToDate:
		return fmt.Sprintf("%s (mới nhất)", cur), "ver-uptodate"
	case model.StatusManual:
		return fmt.Sprintf("%s (thủ công)", cur), "ver-manual"
	case model.StatusLocal:
		return fmt.Sprintf("%s (local)", cur), ""
	default:
		return fmt.Sprintf("%s (?)", cur), ""
	}
}
