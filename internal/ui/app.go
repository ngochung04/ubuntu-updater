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
	busy         bool
	pulseActive  bool
	logOpen      bool
	logLines     int

	// Widgets
	spinner      *C.GtkWidget
	progressBar  *C.GtkWidget
	refreshBtn   *C.GtkWidget
	aptRefBtn    *C.GtkWidget
	updateBtn    *C.GtkWidget
	searchEntry  *C.GtkWidget
	sidebarViews *C.GtkWidget
	sidebarSrcs  *C.GtkWidget
	aptModeLbl   *C.GtkWidget
	aptCacheLbl   *C.GtkWidget
	listBox       *C.GtkWidget
	summarySubLbl *C.GtkWidget
	logToggleBtn  *C.GtkWidget
	logClearBtn  *C.GtkWidget
	logCopyBtn   *C.GtkWidget
	logDrawer    *C.GtkWidget
	logView      *C.GtkWidget
	statusLbl    *C.GtkWidget
}

func Run(mgr *sources.Manager, version string) int {
	a := &App{
		mgr:          mgr,
		version:      version,
		selected:     make(map[string]bool),
		filter:       filterOutdated,
		sourceFilter: "",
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
		a.win = C.ui_app_window_new(a.gtkApp, cs, 1080, 740)
	})

	// Keyboard shortcuts: Ctrl+F search, Ctrl+R/F5 rescan, Esc clear search
	C.ui_window_connect_shortcuts(a.win, regShortcut(func(action int) bool {
		switch action {
		case shortcutSearch:
			C.ui_widget_grab_focus(a.searchEntry)
			return true
		case shortcutRefresh:
			if !a.busy {
				a.startScan()
			}
			return true
		case shortcutEscape:
			if a.searchText != "" {
				withCStr("", func(cs *C.char) { C.ui_editable_set_text(a.searchEntry, cs) })
				return true
			}
		}
		return false
	}))

	// HeaderBar: Left (Quét lại + spinner), Center (SearchEntry), Right (Primary CTA)
	hb := C.ui_header_bar_new()

	a.refreshBtn = newIconLabelButton("view-refresh-symbolic", "Quét lại")
	setTooltip(a.refreshBtn, "Quét lại toàn bộ nguồn ứng dụng (Ctrl+R)")
	connectPerm(a.refreshBtn, "clicked", func() { a.startScan() })
	C.ui_header_bar_pack_start(hb, a.refreshBtn)

	a.spinner = C.ui_spinner_new()
	C.ui_spinner_set_running(a.spinner, 0)
	C.ui_header_bar_pack_start(hb, a.spinner)

	withCStr("Tìm ứng dụng, CLI, gói… (Ctrl+F)", func(cs *C.char) {
		a.searchEntry = C.ui_search_entry_new(cs)
	})
	addCSSClass(a.searchEntry, "search-bar")
	connectPerm(a.searchEntry, "search-changed", func() {
		a.searchText = strings.ToLower(strings.TrimSpace(C.GoString(C.ui_editable_get_text(a.searchEntry))))
		a.renderList()
	})
	C.ui_header_bar_set_title_widget(hb, a.searchEntry)

	a.updateBtn = newButton("Cập nhật đã chọn (0)")
	addCSSClass(a.updateBtn, "suggested-action")
	addCSSClass(a.updateBtn, "primary-cta")
	C.ui_widget_set_sensitive(a.updateBtn, 0)
	connectPerm(a.updateBtn, "clicked", func() { a.startUpdateSelected() })
	C.ui_header_bar_pack_end(hb, a.updateBtn)

	C.ui_window_set_titlebar(a.win, hb)

	// Root vertical layout
	root := C.ui_box_new(1, 0)

	// Slim animated progress bar right below headerbar
	a.progressBar = C.ui_progress_bar_new()
	addCSSClass(a.progressBar, "slim-progress")
	C.ui_widget_set_visible(a.progressBar, 0)
	C.ui_box_append(root, a.progressBar)

	// Main horizontal 2-pane split (Sidebar + Content)
	body := C.ui_box_new(0, 0)
	C.ui_widget_set_vexpand(body, 1)

	// Left Sidebar (232px fixed width)
	sidebar := C.ui_box_new(1, 0)
	addCSSClass(sidebar, "sidebar")
	C.ui_widget_set_size_request(sidebar, 232, -1)

	sidebarScroll := C.ui_scrolled_window_new(1, 0)
	C.ui_scrolled_window_set_no_hscroll(sidebarScroll)
	sideInner := C.ui_box_new(1, 2)

	secViews := newLabel("CHẾ ĐỘ XEM")
	C.ui_widget_set_halign(secViews, C.int(alignStart))
	addCSSClass(secViews, "sidebar-section")
	addCSSClass(secViews, "sidebar-section-first")
	C.ui_box_append(sideInner, secViews)

	a.sidebarViews = C.ui_box_new(1, 2)
	C.ui_box_append(sideInner, a.sidebarViews)

	secSrcs := newLabel("NGUỒN ỨNG DỤNG")
	C.ui_widget_set_halign(secSrcs, C.int(alignStart))
	addCSSClass(secSrcs, "sidebar-section")
	C.ui_box_append(sideInner, secSrcs)

	a.sidebarSrcs = C.ui_box_new(1, 2)
	C.ui_box_append(sideInner, a.sidebarSrcs)

	C.ui_scrolled_window_set_child(sidebarScroll, sideInner)
	C.ui_box_append(sidebar, sidebarScroll)

	// Bottom APT Status Card in Sidebar
	aptCard := C.ui_box_new(1, 3)
	addCSSClass(aptCard, "apt-card")
	a.aptModeLbl = newLabel("APT: đang kiểm tra...")
	C.ui_widget_set_halign(a.aptModeLbl, C.int(alignStart))
	addCSSClass(a.aptModeLbl, "apt-card-title")
	a.aptCacheLbl = newLabel("Cache: ...")
	C.ui_widget_set_halign(a.aptCacheLbl, C.int(alignStart))
	addCSSClass(a.aptCacheLbl, "apt-card-meta")
	a.aptRefBtn = newIconLabelButton("system-software-install-symbolic", "Làm mới kho APT")
	addCSSClass(a.aptRefBtn, "apt-refresh-btn")
	setTooltip(a.aptRefBtn, "Chạy safe-apt update / apt-get update để kéo index mới nhất")
	connectPerm(a.aptRefBtn, "clicked", func() { a.startRefreshAPT() })
	C.ui_box_append(aptCard, a.aptModeLbl)
	C.ui_box_append(aptCard, a.aptCacheLbl)
	C.ui_box_append(aptCard, a.aptRefBtn)
	C.ui_box_append(sidebar, aptCard)

	C.ui_box_append(body, sidebar)

	// Right Content Pane (Scrollable list + collapsible dark log drawer)
	rightPane := C.ui_box_new(1, 0)
	C.ui_widget_set_hexpand(rightPane, 1)
	C.ui_widget_set_vexpand(rightPane, 1)

	scroll := C.ui_scrolled_window_new(1, 0)
	C.ui_scrolled_window_set_no_hscroll(scroll)
	addCSSClass(scroll, "content-scroll")
	a.listBox = C.ui_box_new(1, 2)
	C.ui_widget_set_margins(a.listBox, 18, 18, 14, 18)
	C.ui_scrolled_window_set_child(scroll, a.listBox)
	C.ui_box_append(rightPane, scroll)

	// Collapsible log control bar
	logBar := C.ui_box_new(0, 8)
	addCSSClass(logBar, "log-bar")

	a.logToggleBtn = newButton("▸ Nhật ký hoạt động")
	addCSSClass(a.logToggleBtn, "group-action-btn")
	connectPerm(a.logToggleBtn, "clicked", func() {
		a.setLogOpen(!a.logOpen)
	})
	C.ui_box_append(logBar, a.logToggleBtn)

	spacer := C.ui_box_new(0, 0)
	C.ui_widget_set_hexpand(spacer, 1)
	C.ui_box_append(logBar, spacer)

	a.logCopyBtn = newButton("Sao chép")
	addCSSClass(a.logCopyBtn, "group-action-btn")
	C.ui_widget_set_visible(a.logCopyBtn, 0)
	connectPerm(a.logCopyBtn, "clicked", func() {
		C.ui_text_view_copy_all(a.logView)
		setLabelText(a.statusLbl, "Đã sao chép toàn bộ nhật ký vào clipboard.")
	})
	C.ui_box_append(logBar, a.logCopyBtn)

	a.logClearBtn = newButton("Xóa log")
	addCSSClass(a.logClearBtn, "group-action-btn")
	C.ui_widget_set_visible(a.logClearBtn, 0)
	connectPerm(a.logClearBtn, "clicked", func() {
		a.clearLog()
	})
	C.ui_box_append(logBar, a.logClearBtn)

	C.ui_box_append(rightPane, logBar)

	// Dark terminal log drawer
	a.logDrawer = C.ui_box_new(1, 0)
	addCSSClass(a.logDrawer, "log-drawer")
	C.ui_widget_set_visible(a.logDrawer, 0)
	logScroll := C.ui_scrolled_window_new(0, 175)
	a.logView = C.ui_text_view_new_log()
	addCSSClass(a.logView, "log-view")
	C.ui_scrolled_window_set_child(logScroll, a.logView)
	C.ui_box_append(a.logDrawer, logScroll)
	C.ui_box_append(rightPane, a.logDrawer)

	C.ui_box_append(body, rightPane)
	C.ui_box_append(root, body)

	// Status bar
	statusBox := C.ui_box_new(0, 8)
	addCSSClass(statusBox, "status-bar")
	a.statusLbl = newLabel("Đang khởi tạo...")
	C.ui_widget_set_halign(a.statusLbl, C.int(alignStart))
	C.ui_widget_set_hexpand(a.statusLbl, 1)
	C.ui_box_append(statusBox, a.statusLbl)

	hintLbl := newLabel("Ctrl+F Tìm kiếm · Ctrl+R Quét lại")
	C.ui_widget_set_halign(hintLbl, C.int(alignEnd))
	C.ui_box_append(statusBox, hintLbl)
	C.ui_box_append(root, statusBox)

	C.ui_window_set_child(a.win, root)
	a.renderSidebar()
}

func (a *App) setLogOpen(open bool) {
	a.logOpen = open
	C.ui_widget_set_visible(a.logDrawer, b2i(open))
	C.ui_widget_set_visible(a.logCopyBtn, b2i(open && a.logLines > 0))
	C.ui_widget_set_visible(a.logClearBtn, b2i(open && a.logLines > 0))
	a.refreshLogToggleLabel()
}

func (a *App) refreshLogToggleLabel() {
	arrow := "▸"
	if a.logOpen {
		arrow = "▾"
	}
	if a.logLines > 0 {
		setButtonLabel(a.logToggleBtn, fmt.Sprintf("%s Nhật ký hoạt động (%d dòng)", arrow, a.logLines))
	} else {
		setButtonLabel(a.logToggleBtn, fmt.Sprintf("%s Nhật ký hoạt động", arrow))
	}
}

func (a *App) setBusy(busy bool, msg string) {
	a.busy = busy
	C.ui_widget_set_sensitive(a.refreshBtn, b2i(!busy))
	C.ui_widget_set_sensitive(a.aptRefBtn, b2i(!busy))
	C.ui_spinner_set_running(a.spinner, b2i(busy))
	C.ui_widget_set_visible(a.progressBar, b2i(busy))
	if busy {
		C.ui_widget_set_sensitive(a.updateBtn, 0)
		if !a.pulseActive {
			a.pulseActive = true
			timeoutAdd(90, func() bool {
				if !a.busy {
					a.pulseActive = false
					return false
				}
				C.ui_progress_bar_pulse(a.progressBar)
				return true
			})
		}
	} else {
		a.refreshUpdateButton()
	}
	if msg != "" {
		setLabelText(a.statusLbl, msg)
	}
}

func (a *App) appendLog(line string) {
	idleAdd(func() {
		a.logLines++
		withCStr(line, func(cs *C.char) {
			C.ui_text_view_append_line(a.logView, cs)
		})
		a.refreshLogToggleLabel()
		if a.logOpen {
			C.ui_widget_set_visible(a.logCopyBtn, 1)
			C.ui_widget_set_visible(a.logClearBtn, 1)
		}
	})
}

func (a *App) clearLog() {
	a.logLines = 0
	C.ui_text_view_clear(a.logView)
	C.ui_widget_set_visible(a.logCopyBtn, 0)
	C.ui_widget_set_visible(a.logClearBtn, 0)
	a.refreshLogToggleLabel()
}

func (a *App) startScan() {
	if a.busy {
		return
	}
	a.setBusy(true, "Đang quét song song tất cả các nguồn ứng dụng trên máy...")
	if len(a.report.Items) == 0 {
		a.renderScanningPlaceholder()
	}

	go func() {
		report := a.mgr.ScanAll(context.Background())
		idleAdd(func() {
			a.report = report
			a.selected = make(map[string]bool)
			a.updateStatusAndAPT()
			a.renderSidebar()
			a.renderList()
			a.setBusy(false, "")
		})
	}()
}

func (a *App) renderScanningPlaceholder() {
	a.summarySubLbl = nil
	C.ui_box_clear(a.listBox)
	resetRowHandlers()
	box := C.ui_box_new(1, 6)
	addCSSClass(box, "empty-box")
	C.ui_widget_set_halign(box, C.int(alignCenter))
	ic := newIcon("system-search-symbolic", 42)
	title := newLabel("Đang kiểm tra các ứng dụng trên máy...")
	addCSSClass(title, "empty-title")
	sub := newLabel("Quét song song APT, Snap, Antigravity, JetBrains, .deb rời, CLI và global packages")
	addCSSClass(sub, "empty-sub")
	C.ui_box_append(box, ic)
	C.ui_box_append(box, title)
	C.ui_box_append(box, sub)
	C.ui_box_append(a.listBox, box)
}

func (a *App) startRefreshAPT() {
	if a.busy {
		return
	}
	a.clearLog()
	a.setLogOpen(true)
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
	a.setLogOpen(true)
	a.setBusy(true, fmt.Sprintf("Đang cập nhật %d ứng dụng...", len(items)))
	a.renderList() // disables per-row buttons while busy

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
			dlg = C.ui_modal_window_new(a.win, cs, 400, 150)
		})

		box := C.ui_box_new(1, 10)
		C.ui_widget_set_margins(box, 18, 18, 16, 16)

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

func (a *App) updateStatusAndAPT() {
	aptMode := "apt"
	if a.report.HasSafeApt {
		aptMode = "safe-apt"
	}
	cacheStr := "không rõ"
	if a.report.APTCacheTime != nil {
		cacheStr = a.report.APTCacheTime.Format("15:04 · 02/01")
	}
	setLabelText(a.aptModeLbl, "Kho APT: "+aptMode)
	setLabelText(a.aptCacheLbl, "Cache: "+cacheStr)

	outdated := a.countByFilter(filterOutdated)
	status := fmt.Sprintf("Đã quét %d ứng dụng trong %.1fs · %d bản cập nhật sẵn sàng",
		len(a.report.Items), a.report.DurationSec, outdated)
	if len(a.report.Errors) > 0 {
		status += fmt.Sprintf(" · %d nguồn cảnh báo", len(a.report.Errors))
	}
	setLabelText(a.statusLbl, status)
	a.refreshUpdateButton()
}

func (a *App) countByFilter(mode filterMode) int {
	n := 0
	for _, it := range a.report.Items {
		if matchesMode(it, mode) {
			n++
		}
	}
	return n
}

func matchesMode(it model.AppItem, mode filterMode) bool {
	switch mode {
	case filterOutdated:
		return it.Status == model.StatusOutdated
	case filterManualLocal:
		return it.Status == model.StatusManual || it.Status == model.StatusLocal || it.Status == model.StatusUnknown
	default:
		return true
	}
}

func (a *App) renderSidebar() {
	C.ui_box_clear(a.sidebarViews)
	C.ui_box_clear(a.sidebarSrcs)
	resetSidebarHandlers()

	views := []struct {
		mode  filterMode
		icon  string
		label string
		count int
	}{
		{filterOutdated, "software-update-available-symbolic", "Cần cập nhật", a.countByFilter(filterOutdated)},
		{filterAll, "view-grid-symbolic", "Tất cả ứng dụng", len(a.report.Items)},
		{filterManualLocal, "applications-utilities-symbolic", "Thủ công & Local", a.countByFilter(filterManualLocal)},
	}
	for _, v := range views {
		v := v
		btn := makeSidebarNavButton(v.icon, v.label, v.count, a.filter == v.mode)
		connectSidebar(btn, "clicked", func() {
			if a.filter != v.mode {
				a.filter = v.mode
				a.sourceFilter = ""
				a.renderSidebar()
				a.renderList()
			}
		})
		C.ui_box_append(a.sidebarViews, btn)
	}

	// Source counts within the currently selected view mode
	srcCounts := make(map[string]int)
	modeTotal := 0
	for _, it := range a.report.Items {
		if !matchesMode(it, a.filter) {
			continue
		}
		modeTotal++
		srcCounts[it.Source]++
	}
	var srcs []string
	for s := range srcCounts {
		srcs = append(srcs, s)
	}
	sort.Strings(srcs)

	allBtn := makeSidebarNavButton("folder-symbolic", "Tất cả nguồn", modeTotal, a.sourceFilter == "")
	connectSidebar(allBtn, "clicked", func() {
		if a.sourceFilter != "" {
			a.sourceFilter = ""
			a.renderSidebar()
			a.renderList()
		}
	})
	C.ui_box_append(a.sidebarSrcs, allBtn)

	for _, s := range srcs {
		s := s
		btn := makeSidebarNavButton(sourceIconName(s), sourceDisplayName(s), srcCounts[s], a.sourceFilter == s)
		connectSidebar(btn, "clicked", func() {
			if a.sourceFilter != s {
				a.sourceFilter = s
				a.renderSidebar()
				a.renderList()
			}
		})
		C.ui_box_append(a.sidebarSrcs, btn)
	}
}

func makeSidebarNavButton(iconName, label string, count int, active bool) *C.GtkWidget {
	btn := C.ui_button_new_empty()
	addCSSClass(btn, "sidebar-btn")
	if active {
		addCSSClass(btn, "sidebar-btn-active")
	}
	row := C.ui_box_new(0, 8)
	ic := newIcon(iconName, 15)
	lbl := newLabel(label)
	C.ui_widget_set_halign(lbl, C.int(alignStart))
	C.ui_widget_set_hexpand(lbl, 1)
	C.ui_label_set_ellipsize_end(lbl)
	cnt := newLabel(fmt.Sprintf("%d", count))
	addCSSClass(cnt, "sidebar-count")
	C.ui_box_append(row, ic)
	C.ui_box_append(row, lbl)
	C.ui_box_append(row, cnt)
	C.ui_button_set_child(btn, row)
	return btn
}

func sourceIconName(src string) string {
	switch src {
	case "antigravity", "jetbrains", "local-deb":
		return "application-x-executable-symbolic"
	case "cli":
		return "utilities-terminal-symbolic"
	case "bun -g", "npm -g", "pipx", "uv tool":
		return "package-x-generic-symbolic"
	case "apt", "snap", "fwupd":
		return "computer-symbolic"
	default:
		return "emblem-system-symbolic"
	}
}

func sourceDisplayName(src string) string {
	switch src {
	case "antigravity":
		return "Antigravity"
	case "local-deb":
		return "Gói .deb rời"
	case "jetbrains":
		return "JetBrains"
	case "cli":
		return "CLI rời"
	case "apt":
		return "APT"
	case "snap":
		return "Snap"
	case "fwupd":
		return "Firmware"
	default:
		return src
	}
}

func groupIconName(g model.Group) string {
	switch g {
	case model.GroupManualDeb:
		return "application-x-executable-symbolic"
	case model.GroupCLI:
		return "utilities-terminal-symbolic"
	case model.GroupDevPkg:
		return "package-x-generic-symbolic"
	default:
		return "computer-symbolic"
	}
}

func sourceChipClass(src string) string {
	switch src {
	case "antigravity":
		return "src-antigravity"
	case "local-deb":
		return "src-local-deb"
	case "jetbrains":
		return "src-jetbrains"
	case "cli":
		return "src-cli"
	case "bun -g":
		return "src-bun"
	case "npm -g":
		return "src-npm"
	case "pipx", "uv tool":
		return "src-python"
	case "snap":
		return "src-snap"
	case "apt":
		return "src-apt"
	default:
		return ""
	}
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
	if a.summarySubLbl != nil {
		visible := a.visibleItems()
		setLabelText(a.summarySubLbl, a.summarySubtitleText(visible))
	}
}

func (a *App) visibleItems() []model.AppItem {
	var out []model.AppItem
	for _, it := range a.report.Items {
		if !matchesMode(it, a.filter) {
			continue
		}
		if a.sourceFilter != "" && it.Source != a.sourceFilter {
			continue
		}
		if a.searchText != "" {
			hay := strings.ToLower(it.Name + " " + it.Source + " " + it.Detail + " " + it.InstalledVersion + " " + it.LatestVersion)
			if !strings.Contains(hay, a.searchText) {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

func (a *App) selectItems(items []model.AppItem, sel bool) {
	for _, it := range items {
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
	a.summarySubLbl = nil
	C.ui_box_clear(a.listBox)
	resetRowHandlers()

	items := a.visibleItems()

	// Top summary banner (when scan has completed)
	if len(a.report.Items) > 0 {
		a.appendSummaryBanner(items)
	}

	if len(items) == 0 {
		box := C.ui_box_new(1, 6)
		addCSSClass(box, "empty-box")
		C.ui_widget_set_halign(box, C.int(alignCenter))
		iconName := "emblem-ok-symbolic"
		titleTxt := "Mọi ứng dụng đều đã mới nhất!"
		subTxt := "Chuyển sang 'Tất cả ứng dụng' bên trái để xem toàn bộ danh sách đã quét."
		if a.searchText != "" || a.sourceFilter != "" || a.filter != filterOutdated {
			iconName = "edit-find-symbolic"
			titleTxt = "Không tìm thấy ứng dụng phù hợp"
			subTxt = "Thử xóa từ khóa tìm kiếm hoặc chọn 'Tất cả nguồn' ở thanh bên."
		}
		ic := newIcon(iconName, 44)
		tl := newLabel(titleTxt)
		addCSSClass(tl, "empty-title")
		sl := newLabel(subTxt)
		addCSSClass(sl, "empty-sub")
		C.ui_box_append(box, ic)
		C.ui_box_append(box, tl)
		C.ui_box_append(box, sl)
		C.ui_box_append(a.listBox, box)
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
		hdrRow := C.ui_box_new(0, 8)
		addCSSClass(hdrRow, "group-header")
		hdr := newLabel(strings.ToUpper(fmt.Sprintf("%s (%d)", g.Label(), len(gItems))))
		C.ui_widget_set_halign(hdr, C.int(alignStart))
		C.ui_widget_set_hexpand(hdr, 1)
		addCSSClass(hdr, "group-title")
		C.ui_box_append(hdrRow, hdr)

		// Per-group quick select/deselect toggle if group has updatable items
		updatable, selectedInGroup := 0, 0
		for _, it := range gItems {
			if it.CanUpdate && !it.BlockedBySafeApt {
				updatable++
				if a.selected[it.ID] {
					selectedInGroup++
				}
			}
		}
		if updatable > 0 {
			groupCopy := gItems
			allSel := selectedInGroup == updatable
			lbl := "Chọn cả nhóm"
			if allSel {
				lbl = "Bỏ chọn nhóm"
			}
			gBtn := newButton(lbl)
			addCSSClass(gBtn, "group-action-btn")
			C.ui_widget_set_sensitive(gBtn, b2i(!a.busy))
			connectRow(gBtn, "clicked", func() {
				a.selectItems(groupCopy, !allSel)
			})
			C.ui_box_append(hdrRow, gBtn)
		}
		C.ui_box_append(a.listBox, hdrRow)

		card := C.ui_box_new(1, 0)
		addCSSClass(card, "group-card")
		for idx, it := range gItems {
			C.ui_box_append(card, a.buildRow(it, idx == len(gItems)-1))
		}
		C.ui_box_append(a.listBox, card)
	}
}

func (a *App) summarySubtitleText(visible []model.AppItem) string {
	updatableVis, selVis := 0, 0
	for _, it := range visible {
		if it.CanUpdate && !it.BlockedBySafeApt {
			updatableVis++
			if a.selected[it.ID] {
				selVis++
			}
		}
	}
	switch a.filter {
	case filterOutdated:
		if len(visible) == 0 {
			return fmt.Sprintf("Đã kiểm tra %d ứng dụng trên máy — không phát hiện bản mới.", len(a.report.Items))
		}
		return fmt.Sprintf("Đang chọn %d/%d mục hỗ trợ cập nhật tự động · Chỉ hỏi quyền sudo/pkexec một lần.", selVis, updatableVis)
	case filterManualLocal:
		return "Các CLI không có API check công khai (vẫn bấm Chạy update được) và gói .deb tự build cục bộ."
	default:
		return fmt.Sprintf("Trong đó có %d mục hỗ trợ cập nhật (đang chọn %d).", updatableVis, selVis)
	}
}

func (a *App) appendSummaryBanner(visible []model.AppItem) {
	updatableVis := 0
	for _, it := range visible {
		if it.CanUpdate && !it.BlockedBySafeApt {
			updatableVis++
		}
	}

	banner := C.ui_box_new(0, 12)
	addCSSClass(banner, "summary-banner")
	if a.filter == filterOutdated && len(visible) == 0 {
		addCSSClass(banner, "summary-banner-ok")
	}

	textCol := C.ui_box_new(1, 2)
	C.ui_widget_set_hexpand(textCol, 1)

	var titleText string
	switch a.filter {
	case filterOutdated:
		if len(visible) == 0 {
			titleText = "Hệ thống đã cập nhật mới nhất"
		} else {
			titleText = fmt.Sprintf("%d bản cập nhật sẵn sàng", len(visible))
		}
	case filterManualLocal:
		titleText = fmt.Sprintf("%d mục thủ công / cục bộ", len(visible))
	default:
		titleText = fmt.Sprintf("Đang hiển thị %d ứng dụng", len(visible))
	}

	tl := newLabel(titleText)
	C.ui_widget_set_halign(tl, C.int(alignStart))
	addCSSClass(tl, "summary-title")
	sl := newLabel(a.summarySubtitleText(visible))
	a.summarySubLbl = sl
	C.ui_widget_set_halign(sl, C.int(alignStart))
	addCSSClass(sl, "summary-sub")
	C.ui_box_append(textCol, tl)
	C.ui_box_append(textCol, sl)
	C.ui_box_append(banner, textCol)

	if updatableVis > 0 {
		visCopy := visible
		selAllBtn := newButton("Chọn hết")
		addCSSClass(selAllBtn, "subtle-btn")
		C.ui_widget_set_valign(selAllBtn, C.int(alignCenter))
		C.ui_widget_set_sensitive(selAllBtn, b2i(!a.busy))
		connectRow(selAllBtn, "clicked", func() { a.selectItems(visCopy, true) })

		clearBtn := newButton("Bỏ chọn")
		addCSSClass(clearBtn, "subtle-btn")
		C.ui_widget_set_valign(clearBtn, C.int(alignCenter))
		C.ui_widget_set_sensitive(clearBtn, b2i(!a.busy))
		connectRow(clearBtn, "clicked", func() { a.selectItems(visCopy, false) })

		C.ui_box_append(banner, selAllBtn)
		C.ui_box_append(banner, clearBtn)
	}

	C.ui_box_append(a.listBox, banner)
}

func (a *App) buildRow(it model.AppItem, isLast bool) *C.GtkWidget {
	row := C.ui_box_new(0, 12)
	addCSSClass(row, "app-row")
	if isLast {
		addCSSClass(row, "app-row-last")
	}

	// Checkbox
	cb := C.ui_check_button_new()
	C.ui_widget_set_valign(cb, C.int(alignCenter))
	canSelect := it.CanUpdate && !it.BlockedBySafeApt && !a.busy
	C.ui_widget_set_sensitive(cb, b2i(canSelect))
	C.ui_check_button_set_active(cb, b2i(it.CanUpdate && !it.BlockedBySafeApt && a.selected[it.ID]))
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

	// Symbolic category icon badge (strict fixed 34x34 square, never expands horizontally)
	ic := newIcon(groupIconName(it.Group), 16)
	C.ui_widget_set_size_request(ic, 34, 34)
	C.ui_widget_set_hexpand(ic, 0)
	C.ui_widget_set_halign(ic, C.int(alignCenter))
	C.ui_widget_set_valign(ic, C.int(alignCenter))
	addCSSClass(ic, "row-icon-wrap")
	addCSSClass(ic, "row-icon-"+string(it.Group))
	C.ui_box_append(row, ic)

	// Name + source chip + detail
	info := C.ui_box_new(1, 2)
	C.ui_widget_set_hexpand(info, 1)
	C.ui_widget_set_valign(info, C.int(alignCenter))

	topLine := C.ui_box_new(0, 7)
	nameLbl := newLabel(it.Name)
	C.ui_label_set_xalign(nameLbl, 0.0)
	C.ui_widget_set_halign(nameLbl, C.int(alignStart))
	addCSSClass(nameLbl, "app-name")
	C.ui_box_append(topLine, nameLbl)

	srcLbl := newLabel(it.Source)
	addCSSClass(srcLbl, "source-chip")
	if sc := sourceChipClass(it.Source); sc != "" {
		addCSSClass(srcLbl, sc)
	}
	C.ui_box_append(topLine, srcLbl)
	C.ui_box_append(info, topLine)

	if it.Detail != "" {
		detLbl := newLabel(it.Detail)
		C.ui_label_set_xalign(detLbl, 0.0)
		C.ui_widget_set_hexpand(detLbl, 1)
		C.ui_label_set_ellipsize_end(detLbl)
		addCSSClass(detLbl, "app-detail")
		C.ui_box_append(info, detLbl)
	}
	C.ui_box_append(row, info)

	// Version diff widget (shortened cleanly + full version tooltip)
	C.ui_box_append(row, buildVersionWidget(it))

	// Quick action button (consistent 92px width so columns align vertically)
	itemCopy := it
	if it.CanUpdate && !it.BlockedBySafeApt {
		btnLabel := "Cập nhật"
		if it.Status == model.StatusManual {
			btnLabel = "Chạy update"
		}
		btn := newButton(btnLabel)
		addCSSClass(btn, "row-action-btn")
		C.ui_widget_set_size_request(btn, 92, -1)
		C.ui_widget_set_valign(btn, C.int(alignCenter))
		C.ui_widget_set_sensitive(btn, b2i(!a.busy))
		connectRow(btn, "clicked", func() { a.runUpdates([]model.AppItem{itemCopy}) })
		C.ui_box_append(row, btn)
	} else if it.ActionURL != "" && it.Status == model.StatusOutdated {
		btn := newButton("Tải về ↗")
		addCSSClass(btn, "row-action-btn")
		C.ui_widget_set_size_request(btn, 92, -1)
		C.ui_widget_set_valign(btn, C.int(alignCenter))
		setTooltip(btn, it.ActionURL)
		url := it.ActionURL
		connectRow(btn, "clicked", func() {
			_ = exec.Command("xdg-open", url).Start()
		})
		C.ui_box_append(row, btn)
	}

	return row
}

func buildVersionWidget(it model.AppItem) *C.GtkWidget {
	box := C.ui_box_new(0, 6)
	C.ui_widget_set_valign(box, C.int(alignCenter))

	curFull := it.InstalledVersion
	if curFull == "" {
		curFull = "không rõ"
	}
	curShort := model.DisplayVersion(it.InstalledVersion)

	if it.Status == model.StatusOutdated {
		latFull := it.LatestVersion
		latShort := model.DisplayVersion(it.LatestVersion)

		curLbl := newLabel(curShort)
		addCSSClass(curLbl, "ver-current")
		arrow := newLabel("→")
		addCSSClass(arrow, "ver-arrow")
		latLbl := newLabel(latShort)
		addCSSClass(latLbl, "ver-pill")
		if it.BlockedBySafeApt {
			addCSSClass(latLbl, "ver-blocked")
			setTooltip(box, fmt.Sprintf("%s → %s (bị safe-apt chặn cài lẻ — dùng Gói hệ thống Ubuntu)", curFull, latFull))
		} else {
			addCSSClass(latLbl, "ver-outdated")
			setTooltip(box, fmt.Sprintf("Hiện tại: %s\nBản mới: %s", curFull, latFull))
		}
		C.ui_box_append(box, curLbl)
		C.ui_box_append(box, arrow)
		C.ui_box_append(box, latLbl)
		return box
	}

	var text, cls string
	switch it.Status {
	case model.StatusUpToDate:
		text = curShort + " · mới nhất"
		cls = "ver-uptodate"
	case model.StatusManual:
		text = curShort + " · thủ công"
		cls = "ver-manual"
	case model.StatusLocal:
		text = curShort + " · local"
	default:
		text = curShort
	}
	pill := newLabel(text)
	addCSSClass(pill, "ver-pill")
	if cls != "" {
		addCSSClass(pill, cls)
	}
	setTooltip(pill, curFull)
	C.ui_box_append(box, pill)
	return box
}
