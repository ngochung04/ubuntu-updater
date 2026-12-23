package ui

/*
#cgo pkg-config: gtk4
#cgo CFLAGS: -Os -Wno-deprecated-declarations
#cgo LDFLAGS: -Wl,--as-needed
#include "gtk_bridge.h"
*/
import "C"

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"

	"updeck/internal/config"
	"updeck/internal/model"
	"updeck/internal/sources"
)

//go:embed style.css
var styleCSS string

type filterMode int

const (
	filterOutdated filterMode = iota
	filterFavorites
	filterAll
	filterManualLocal
	filterScripts
)

type App struct {
	mgr     *sources.Manager
	version string
	gtkApp  *C.GtkApplication
	win     *C.GtkWidget

	// State (owned by GTK main loop)
	report           model.ScanReport
	selfItem         *model.AppItem
	selfUpdatedTo    string
	selfExePath      string
	restartAfterExit bool
	selected         map[string]bool
	favorites     map[string]bool
	favoritesPath string
	filter        filterMode
	searchText    string
	searchGen     uint64
	busy          bool
	pulseActive     bool
	determinateProg bool
	logOpen         bool
	logLines        int

	// Widgets
	spinner      *C.GtkWidget
	progressBar  *C.GtkWidget
	dlProgBox    *C.GtkWidget
	dlProgBar    *C.GtkWidget
	dlProgText   *C.GtkWidget
	dlProgPct    *C.GtkWidget
	refreshBtn   *C.GtkWidget
	selectAllBtn *C.GtkWidget
	updateBtn    *C.GtkWidget
	searchEntry  *C.GtkWidget
	navOutdated  *C.GtkWidget
	navFavorites *C.GtkWidget
	navAll       *C.GtkWidget
	navManual    *C.GtkWidget
	navScripts   *C.GtkWidget
	cntOutdated  *C.GtkWidget
	cntFavorites *C.GtkWidget
	cntAll       *C.GtkWidget
	cntManual    *C.GtkWidget
	cntScripts    *C.GtkWidget
	selfCard      *C.GtkWidget
	selfVerLbl    *C.GtkWidget
	selfStatusLbl *C.GtkWidget
	selfBtn       *C.GtkWidget
	listBox       *C.GtkWidget
	logToggleBtn *C.GtkWidget
	logClearBtn  *C.GtkWidget
	logCopyBtn   *C.GtkWidget
	logDrawer    *C.GtkWidget
	logView      *C.GtkWidget
	statusLbl    *C.GtkWidget
}

func Run(mgr *sources.Manager, version string) int {
	favPath := config.FavoritesPath("")
	favs, _ := config.LoadFavorites(favPath)
	a := &App{
		mgr:           mgr,
		version:       version,
		selected:      make(map[string]bool),
		favorites:     favs,
		favoritesPath: favPath,
		filter:        filterOutdated,
	}

	withCStr("dev.hungdn.Updeck", func(cs *C.char) {
		a.gtkApp = C.ui_app_new(cs)
	})
	C.ui_app_connect_activate(a.gtkApp, regPerm(func() {
		if a.win != nil {
			C.ui_window_present(a.win)
			return
		}
		a.buildUI()
		C.ui_window_present(a.win)
		a.startFullScan()
	}))
	code := int(C.ui_app_run(a.gtkApp))
	if a.restartAfterExit {
		exe := a.selfExePath
		if exe == "" {
			if p, err := os.Executable(); err == nil {
				if real, rerr := filepath.EvalSymlinks(p); rerr == nil {
					p = real
				}
				exe = p
			}
		}
		if exe != "" {
			_ = syscall.Exec(exe, []string{exe}, os.Environ())
		}
	}
	return code
}

func (a *App) buildUI() {
	withCStr(styleCSS, func(cs *C.char) {
		C.ui_load_css(cs)
	})

	withCStr("Updeck", func(cs *C.char) {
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
				a.startFullScan()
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

	// HeaderBar: Left (Quét lại + spinner), Center (SearchEntry), Right (Chọn hết + Cập nhật)
	hb := C.ui_header_bar_new()

	a.refreshBtn = newIconLabelButton("view-refresh-symbolic", "Kiểm tra cập nhật")
	setTooltip(a.refreshBtn, "Làm mới kho APT và quét đầy đủ toàn bộ ứng dụng (Ctrl+R)")
	connectPerm(a.refreshBtn, "clicked", func() { a.startFullScan() })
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
		a.searchGen++
		gen := a.searchGen
		timeoutAdd(110, func() bool {
			if a.searchGen == gen {
				a.renderList()
			}
			return false
		})
	})
	C.ui_header_bar_set_title_widget(hb, a.searchEntry)

	a.updateBtn = newButton("Cập nhật đã chọn (0)")
	addCSSClass(a.updateBtn, "suggested-action")
	addCSSClass(a.updateBtn, "primary-cta")
	C.ui_widget_set_sensitive(a.updateBtn, 0)
	connectPerm(a.updateBtn, "clicked", func() { a.startUpdateSelected() })
	C.ui_header_bar_pack_end(hb, a.updateBtn)

	a.selectAllBtn = newButton("Chọn tất cả")
	C.ui_widget_set_sensitive(a.selectAllBtn, 0)
	connectPerm(a.selectAllBtn, "clicked", func() { a.toggleSelectAllVisible() })
	C.ui_header_bar_pack_end(hb, a.selectAllBtn)

	C.ui_window_set_titlebar(a.win, hb)

	// Root vertical layout
	root := C.ui_box_new(1, 0)

	// Slim animated progress bar right below headerbar
	a.progressBar = C.ui_progress_bar_new()
	addCSSClass(a.progressBar, "slim-progress")
	C.ui_widget_set_visible(a.progressBar, 0)
	C.ui_box_append(root, a.progressBar)

	// Main horizontal 2-pane split (Fixed Sidebar + Content)
	body := C.ui_box_new(0, 0)
	C.ui_widget_set_vexpand(body, 1)

	// Fixed Left Sidebar (236px strictly locked — explicit hexpand=FALSE blocks child expansion in fullscreen)
	sidebar := C.ui_box_new(1, 2)
	addCSSClass(sidebar, "sidebar")
	C.ui_widget_set_size_request(sidebar, 236, -1)
	C.ui_widget_set_hexpand(sidebar, 0)

	secViews := newLabel("CHẾ ĐỘ XEM")
	C.ui_widget_set_halign(secViews, C.int(alignStart))
	addCSSClass(secViews, "sidebar-section")
	addCSSClass(secViews, "sidebar-section-first")
	C.ui_box_append(sidebar, secViews)

	a.navOutdated, a.cntOutdated = makeFixedSidebarButton("software-update-available-symbolic", "Cần cập nhật", true)
	a.navFavorites, a.cntFavorites = makeFixedSidebarButton("starred-symbolic", "Yêu thích", false)
	a.navAll, a.cntAll = makeFixedSidebarButton("view-grid-symbolic", "Tất cả ứng dụng", false)
	a.navManual, a.cntManual = makeFixedSidebarButton("applications-utilities-symbolic", "Thủ công & Local", false)

	connectPerm(a.navOutdated, "clicked", func() { a.setFilter(filterOutdated) })
	connectPerm(a.navFavorites, "clicked", func() { a.setFilter(filterFavorites) })
	connectPerm(a.navAll, "clicked", func() { a.setFilter(filterAll) })
	connectPerm(a.navManual, "clicked", func() { a.setFilter(filterManualLocal) })

	C.ui_box_append(sidebar, a.navOutdated)
	C.ui_box_append(sidebar, a.navFavorites)
	C.ui_box_append(sidebar, a.navAll)
	C.ui_box_append(sidebar, a.navManual)

	secCustom := newLabel("TÙY CHỈNH")
	C.ui_widget_set_halign(secCustom, C.int(alignStart))
	addCSSClass(secCustom, "sidebar-section")
	C.ui_box_append(sidebar, secCustom)

	a.navScripts, a.cntScripts = makeFixedSidebarButton("document-edit-symbolic", "Quản lý Script", false)
	connectPerm(a.navScripts, "clicked", func() { a.setFilter(filterScripts) })
	C.ui_box_append(sidebar, a.navScripts)

	sideSpacer := C.ui_box_new(1, 0)
	C.ui_widget_set_vexpand(sideSpacer, 1)
	C.ui_box_append(sidebar, sideSpacer)

	// Bottom Self-Version & Self-Update Card pinned at bottom of fixed sidebar
	a.selfCard = C.ui_box_new(1, 4)
	C.ui_widget_set_hexpand(a.selfCard, 0)
	addCSSClass(a.selfCard, "self-card")

	selfTop := C.ui_box_new(0, 6)
	C.ui_widget_set_hexpand(selfTop, 0)
	selfTitle := newLabel("Updeck")
	C.ui_widget_set_halign(selfTitle, C.int(alignStart))
	C.ui_widget_set_hexpand(selfTitle, 1)
	addCSSClass(selfTitle, "self-card-title")
	curVer := strings.TrimPrefix(strings.TrimSpace(a.version), "v")
	if curVer == "" {
		curVer = "dev"
	}
	a.selfVerLbl = newLabel("v" + curVer)
	addCSSClass(a.selfVerLbl, "self-ver-pill")
	C.ui_box_append(selfTop, selfTitle)
	C.ui_box_append(selfTop, a.selfVerLbl)

	a.selfStatusLbl = newLabel("Đang kiểm tra bản mới...")
	C.ui_widget_set_halign(a.selfStatusLbl, C.int(alignStart))
	addCSSClass(a.selfStatusLbl, "self-card-meta")

	a.selfBtn = newButton("Cập nhật")
	addCSSClass(a.selfBtn, "suggested-action")
	addCSSClass(a.selfBtn, "self-update-btn")
	C.ui_widget_set_visible(a.selfBtn, 0)
	connectPerm(a.selfBtn, "clicked", func() { a.onSelfButtonClick() })

	C.ui_box_append(a.selfCard, selfTop)
	C.ui_box_append(a.selfCard, a.selfStatusLbl)
	C.ui_box_append(a.selfCard, a.selfBtn)
	C.ui_box_append(sidebar, a.selfCard)

	C.ui_box_append(body, sidebar)

	// Right Content Pane (Single flat list + collapsible dark log drawer)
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

	// Live download/update % progress strip (shown only when PROGRESS:<pct> arrives)
	a.dlProgBox = C.ui_box_new(1, 5)
	addCSSClass(a.dlProgBox, "dl-progress-strip")
	C.ui_widget_set_visible(a.dlProgBox, 0)

	dlTop := C.ui_box_new(0, 8)
	a.dlProgText = newLabel("")
	C.ui_widget_set_halign(a.dlProgText, C.int(alignStart))
	C.ui_widget_set_hexpand(a.dlProgText, 1)
	C.ui_label_set_ellipsize_end(a.dlProgText)
	addCSSClass(a.dlProgText, "dl-progress-text")
	a.dlProgPct = newLabel("0%")
	C.ui_widget_set_halign(a.dlProgPct, C.int(alignEnd))
	addCSSClass(a.dlProgPct, "dl-progress-pct")
	C.ui_box_append(dlTop, a.dlProgText)
	C.ui_box_append(dlTop, a.dlProgPct)
	C.ui_box_append(a.dlProgBox, dlTop)

	a.dlProgBar = C.ui_progress_bar_new()
	addCSSClass(a.dlProgBar, "dl-progress-bar")
	C.ui_box_append(a.dlProgBox, a.dlProgBar)
	C.ui_box_append(rightPane, a.dlProgBox)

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

	hintLbl := newLabel("Ctrl+F Tìm kiếm · Ctrl+R Kiểm tra cập nhật")
	C.ui_widget_set_halign(hintLbl, C.int(alignEnd))
	C.ui_box_append(statusBox, hintLbl)
	C.ui_box_append(root, statusBox)

	C.ui_window_set_child(a.win, root)
}

func makeFixedSidebarButton(iconName, label string, active bool) (*C.GtkWidget, *C.GtkWidget) {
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
	cnt := newLabel("0")
	addCSSClass(cnt, "sidebar-count")
	C.ui_box_append(row, ic)
	C.ui_box_append(row, lbl)
	C.ui_box_append(row, cnt)
	C.ui_button_set_child(btn, row)
	return btn, cnt
}

func (a *App) setFilter(mode filterMode) {
	if a.filter == mode {
		return
	}
	a.filter = mode
	toggleActive := func(btn *C.GtkWidget, on bool) {
		if on {
			addCSSClass(btn, "sidebar-btn-active")
		} else {
			removeCSSClass(btn, "sidebar-btn-active")
		}
	}
	toggleActive(a.navOutdated, mode == filterOutdated)
	toggleActive(a.navFavorites, mode == filterFavorites)
	toggleActive(a.navAll, mode == filterAll)
	toggleActive(a.navManual, mode == filterManualLocal)
	toggleActive(a.navScripts, mode == filterScripts)
	a.renderList()
	a.refreshUpdateButton()
}

func (a *App) updateSidebarCounts() {
	setLabelText(a.cntOutdated, fmt.Sprintf("%d", a.countByFilter(filterOutdated)))
	favTotal, favOutdated := a.countFavorites()
	if favOutdated > 0 {
		setLabelText(a.cntFavorites, fmt.Sprintf("%d/%d", favOutdated, favTotal))
	} else {
		setLabelText(a.cntFavorites, fmt.Sprintf("%d", favTotal))
	}
	setLabelText(a.cntAll, fmt.Sprintf("%d", len(a.report.Items)))
	setLabelText(a.cntManual, fmt.Sprintf("%d", a.countByFilter(filterManualLocal)))
	scripts, _ := sources.ListScripts(a.mgr.ScriptsDir())
	setLabelText(a.cntScripts, fmt.Sprintf("%d", len(scripts)))
}

func (a *App) countFavorites() (total, outdated int) {
	for _, it := range a.report.Items {
		if a.favorites[it.ID] {
			total++
			if it.Status == model.StatusOutdated {
				outdated++
			}
		}
	}
	return total, outdated
}

func (a *App) toggleFavorite(id string) {
	if a.favorites[id] {
		delete(a.favorites, id)
	} else {
		a.favorites[id] = true
	}
	if err := config.SaveFavorites(a.favoritesPath, a.favorites); err != nil {
		setLabelText(a.statusLbl, fmt.Sprintf("Lỗi lưu yêu thích: %v", err))
	}
	a.updateSidebarCounts()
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
	C.ui_widget_set_sensitive(a.selfBtn, b2i(!busy))
	C.ui_spinner_set_running(a.spinner, b2i(busy))
	C.ui_widget_set_visible(a.progressBar, b2i(busy))
	if busy {
		a.determinateProg = false
		C.ui_widget_set_visible(a.dlProgBox, 0)
		C.ui_widget_set_sensitive(a.updateBtn, 0)
		C.ui_widget_set_sensitive(a.selectAllBtn, 0)
		if !a.pulseActive {
			a.pulseActive = true
			timeoutAdd(90, func() bool {
				if !a.busy {
					a.pulseActive = false
					return false
				}
				if !a.determinateProg {
					C.ui_progress_bar_pulse(a.progressBar)
				}
				return true
			})
		}
	} else {
		a.determinateProg = false
		C.ui_widget_set_visible(a.dlProgBox, 0)
		a.refreshUpdateButton()
	}
	if msg != "" {
		setLabelText(a.statusLbl, msg)
	}
}

func (a *App) appendLog(line string) {
	if pct, msg, ok := model.ParseProgressLine(line); ok {
		idleAdd(func() {
			a.determinateProg = true
			frac := C.double(float64(pct) / 100.0)
			C.ui_widget_set_visible(a.dlProgBox, 1)
			C.ui_progress_bar_set_fraction(a.dlProgBar, frac)
			C.ui_progress_bar_set_fraction(a.progressBar, frac)
			setLabelText(a.dlProgPct, fmt.Sprintf("%d%%", pct))
			if msg != "" {
				setLabelText(a.dlProgText, msg)
				setLabelText(a.statusLbl, fmt.Sprintf("%s (%d%%)", msg, pct))
			}
			if pct >= 100 {
				a.determinateProg = false
			}
		})
		return
	}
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

func (a *App) finishScan(report model.ScanReport) {
	filtered := make([]model.AppItem, 0, len(report.Items))
	var selfFound *model.AppItem
	for _, it := range report.Items {
		if it.Source == "self" {
			cp := it
			selfFound = &cp
			continue
		}
		filtered = append(filtered, it)
	}
	report.Items = filtered
	a.selfItem = selfFound
	a.report = report
	a.selected = make(map[string]bool)
	a.setBusy(false, "")
	a.updateStatus()
	a.updateSidebarCounts()
	a.updateSelfCard()
	a.renderList()
	trimMemory()
}

func (a *App) updateSelfCard() {
	curVer := strings.TrimPrefix(strings.TrimSpace(a.version), "v")
	if a.selfItem != nil && a.selfItem.InstalledVersion != "" {
		curVer = strings.TrimPrefix(a.selfItem.InstalledVersion, "v")
	}
	if curVer == "" {
		curVer = "dev"
	}
	setLabelText(a.selfVerLbl, "v"+curVer)

	removeCSSClass(a.selfCard, "self-card-has-update")
	removeCSSClass(a.selfStatusLbl, "self-card-notice")

	if a.selfUpdatedTo != "" {
		addCSSClass(a.selfCard, "self-card-has-update")
		addCSSClass(a.selfStatusLbl, "self-card-notice")
		setLabelText(a.selfStatusLbl, "Đã cài bản v"+a.selfUpdatedTo)
		setButtonLabel(a.selfBtn, "Khởi động lại")
		setTooltip(a.selfBtn, "Đóng và mở lại Updeck phiên bản v"+a.selfUpdatedTo)
		C.ui_widget_set_visible(a.selfBtn, 1)
		C.ui_widget_set_sensitive(a.selfBtn, b2i(!a.busy))
		return
	}

	if a.selfItem != nil && a.selfItem.Status == model.StatusOutdated {
		latest := strings.TrimPrefix(a.selfItem.LatestVersion, "v")
		addCSSClass(a.selfCard, "self-card-has-update")
		addCSSClass(a.selfStatusLbl, "self-card-notice")
		setLabelText(a.selfStatusLbl, "Có phiên bản mới v"+latest)
		if a.selfItem.CanUpdate {
			setButtonLabel(a.selfBtn, "Cập nhật v"+latest)
			setTooltip(a.selfBtn, "Tải và cập nhật Updeck lên v"+latest)
		} else {
			setButtonLabel(a.selfBtn, "Tải v"+latest)
			setTooltip(a.selfBtn, "Mở trang phát hành GitHub cho v"+latest)
		}
		C.ui_widget_set_visible(a.selfBtn, 1)
		C.ui_widget_set_sensitive(a.selfBtn, b2i(!a.busy))
		return
	}

	setLabelText(a.selfStatusLbl, "Đang ở bản mới nhất")
	C.ui_widget_set_visible(a.selfBtn, 0)
}

func (a *App) onSelfButtonClick() {
	if a.busy {
		return
	}
	if a.selfUpdatedTo != "" {
		a.restartAfterExit = true
		C.ui_window_close(a.win)
		return
	}
	if a.selfItem == nil || a.selfItem.Status != model.StatusOutdated {
		return
	}
	if !a.selfItem.CanUpdate {
		if a.selfItem.ActionURL != "" {
			_ = exec.Command("xdg-open", a.selfItem.ActionURL).Start()
		}
		return
	}
	a.startSelfUpdate(*a.selfItem)
}

func (a *App) startSelfUpdate(item model.AppItem) {
	if a.busy {
		return
	}
	latest := strings.TrimPrefix(item.LatestVersion, "v")
	a.clearLog()
	a.setLogOpen(true)
	a.setBusy(true, fmt.Sprintf("Đang cập nhật Updeck lên v%s...", latest))
	a.renderList()

	go func() {
		err := a.mgr.UpdateItems(context.Background(), []model.AppItem{item}, a.promptSudoPassword, a.appendLog)
		idleAdd(func() {
			if err != nil {
				a.appendLog(fmt.Sprintf("[LỖI] Cập nhật Updeck thất bại: %v", err))
				a.setBusy(false, fmt.Sprintf("Cập nhật Updeck lỗi: %v", err))
			} else {
				a.selfUpdatedTo = latest
				if p := item.Meta["exe_path"]; p != "" {
					a.selfExePath = p
				}
				a.setBusy(false, fmt.Sprintf("Đã cập nhật Updeck lên v%s — bấm Khởi động lại để dùng bản mới", latest))
			}
			a.updateSelfCard()
			a.renderList()
		})
	}()
}

func (a *App) startScan() {
	if a.busy {
		return
	}
	a.setBusy(true, "Đang quét nhanh các ứng dụng trên máy...")
	if len(a.report.Items) == 0 {
		a.renderScanningPlaceholder()
	}

	go func() {
		report := a.mgr.ScanAll(context.Background())
		runtime.GC()
		debug.FreeOSMemory()
		idleAdd(func() { a.finishScan(report) })
	}()
}

func (a *App) renderScanningPlaceholder() {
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

func (a *App) startFullScan() {
	if a.busy {
		return
	}
	a.clearLog()
	a.setBusy(true, "Đang làm mới kho APT...")
	if len(a.report.Items) == 0 {
		a.renderScanningPlaceholder()
	}

	go func() {
		if err := a.mgr.RefreshAPT(context.Background(), a.promptSudoPassword, a.appendLog); err != nil {
			a.appendLog(fmt.Sprintf("[CẢNH BÁO] Bỏ qua làm mới APT (%v), tiếp tục quét các nguồn còn lại...", err))
		} else {
			a.appendLog("[XONG] Đã làm mới kho APT — đang quét toàn bộ ứng dụng...")
		}
		idleAdd(func() {
			setLabelText(a.statusLbl, "Đang quét đầy đủ toàn bộ ứng dụng trên máy...")
		})
		report := a.mgr.ScanAll(context.Background())
		runtime.GC()
		debug.FreeOSMemory()
		idleAdd(func() { a.finishScan(report) })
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
	a.renderList()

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

		var modalIDs []C.uint
		submit := func() {
			p := C.GoString(C.ui_editable_get_text(entry))
			finish(p, p != "")
			C.ui_window_close(dlg)
		}
		modalIDs = append(modalIDs,
			connectPerm(entry, "activate", submit),
			connectPerm(okBtn, "clicked", submit),
			connectPerm(cancelBtn, "clicked", func() {
				finish("", false)
				C.ui_window_close(dlg)
			}),
		)
		C.ui_window_connect_close_request(dlg, regClose(func() {
			unregPerm(modalIDs)
			finish("", false)
			trimMemory()
		}))

		C.ui_window_set_child(dlg, box)
		C.ui_window_present(dlg)
		C.ui_widget_grab_focus(entry)
	})

	r := <-ch
	return r.pass, r.ok
}

func (a *App) updateStatus() {
	aptMode := "apt"
	if a.report.HasSafeApt {
		aptMode = "safe-apt"
	}

	outdated := a.countByFilter(filterOutdated)
	status := fmt.Sprintf("Đã quét %d ứng dụng trong %.1fs · %d bản cập nhật sẵn sàng",
		len(a.report.Items), a.report.DurationSec, outdated)
	if a.report.APTCacheTime != nil {
		status += fmt.Sprintf(" · APT (%s): %s", aptMode, a.report.APTCacheTime.Format("15:04"))
	}
	if len(a.report.Errors) > 0 {
		status += fmt.Sprintf(" · %d nguồn cảnh báo", len(a.report.Errors))
	}
	setLabelText(a.statusLbl, status)
	a.refreshUpdateButton()
}

func (a *App) countByFilter(mode filterMode) int {
	n := 0
	for _, it := range a.report.Items {
		if a.matchesMode(it, mode) {
			n++
		}
	}
	return n
}

func (a *App) matchesMode(it model.AppItem, mode filterMode) bool {
	switch mode {
	case filterOutdated:
		return it.Status == model.StatusOutdated
	case filterFavorites:
		return a.favorites[it.ID]
	case filterManualLocal:
		return it.Status == model.StatusManual || it.Status == model.StatusLocal || it.Status == model.StatusUnknown
	default:
		return true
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
	case "self":
		return "src-self"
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

	visUpdatable, visSelected := 0, 0
	for _, it := range a.visibleItems() {
		if it.CanUpdate && !it.BlockedBySafeApt {
			visUpdatable++
			if a.selected[it.ID] {
				visSelected++
			}
		}
	}
	if visUpdatable > 0 && visSelected == visUpdatable {
		setButtonLabel(a.selectAllBtn, "Bỏ chọn")
	} else {
		setButtonLabel(a.selectAllBtn, "Chọn tất cả")
	}
	C.ui_widget_set_sensitive(a.selectAllBtn, b2i(!a.busy && visUpdatable > 0))
}

func (a *App) visibleItems() []model.AppItem {
	if a.filter == filterScripts {
		return nil
	}
	var out []model.AppItem
	for _, it := range a.report.Items {
		if !a.matchesMode(it, a.filter) {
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

func (a *App) toggleSelectAllVisible() {
	visible := a.visibleItems()
	visUpdatable, visSelected := 0, 0
	for _, it := range visible {
		if it.CanUpdate && !it.BlockedBySafeApt {
			visUpdatable++
			if a.selected[it.ID] {
				visSelected++
			}
		}
	}
	selectAll := visSelected < visUpdatable
	for _, it := range visible {
		if !it.CanUpdate || it.BlockedBySafeApt {
			continue
		}
		if selectAll {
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

	if a.filter == filterScripts {
		a.renderScriptsManager()
		return
	}

	items := a.visibleItems()
	if len(items) == 0 {
		box := C.ui_box_new(1, 6)
		addCSSClass(box, "empty-box")
		C.ui_widget_set_halign(box, C.int(alignCenter))
		iconName := "emblem-ok-symbolic"
		titleTxt := "Mọi ứng dụng đều đã mới nhất!"
		subTxt := "Chọn 'Tất cả ứng dụng' bên trái để xem toàn bộ danh sách đã quét."
		if a.filter == filterFavorites && a.searchText == "" {
			iconName = "starred-symbolic"
			titleTxt = "Chưa có ứng dụng yêu thích nào"
			subTxt = "Bấm biểu tượng ☆ ở bất kỳ ứng dụng nào để thêm vào nhóm Yêu thích, sau đó dùng 'Chọn tất cả' để cập nhật nhanh."
		} else if a.searchText != "" || a.filter != filterOutdated {
			iconName = "edit-find-symbolic"
			titleTxt = "Không tìm thấy ứng dụng phù hợp"
			subTxt = "Thử xóa từ khóa tìm kiếm hoặc chuyển chế độ xem bên trái."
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
		a.refreshUpdateButton()
		return
	}

	// Single unified flat card list (no source/group splitting)
	card := C.ui_box_new(1, 0)
	addCSSClass(card, "group-card")
	for idx, it := range items {
		C.ui_box_append(card, a.buildRow(it, idx == len(items)-1))
	}
	C.ui_box_append(a.listBox, card)
	a.refreshUpdateButton()
	trimMemory()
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

	// Favorite star toggle (fixed 28x28 aligned column)
	isFav := a.favorites[it.ID]
	starTxt := "☆"
	if isFav {
		starTxt = "★"
	}
	favBtn := newButton(starTxt)
	C.ui_widget_set_size_request(favBtn, 28, 28)
	C.ui_widget_set_valign(favBtn, C.int(alignCenter))
	addCSSClass(favBtn, "fav-btn")
	if isFav {
		addCSSClass(favBtn, "fav-btn-active")
		setTooltip(favBtn, "Bỏ khỏi Yêu thích")
	} else {
		setTooltip(favBtn, "Thêm vào Yêu thích")
	}
	connectRow(favBtn, "clicked", func() {
		a.toggleFavorite(itemID)
		if a.filter == filterFavorites {
			a.renderList()
			a.refreshUpdateButton()
			return
		}
		if a.favorites[itemID] {
			setButtonLabel(favBtn, "★")
			addCSSClass(favBtn, "fav-btn-active")
			setTooltip(favBtn, "Bỏ khỏi Yêu thích")
		} else {
			setButtonLabel(favBtn, "☆")
			removeCSSClass(favBtn, "fav-btn-active")
			setTooltip(favBtn, "Thêm vào Yêu thích")
		}
	})
	C.ui_box_append(row, favBtn)

	// Fixed 34x34 square icon badge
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

	// Quick action button (consistent 92px width)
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

	C.ui_box_append(row, a.buildRemoveButton(it))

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

func (a *App) renderScriptsManager() {
	// Compact Custom CLI Discovery & clis.json section at top
	cliCfgPath := a.mgr.CLIConfigPath()
	userCLIs, _ := sources.LoadUserCLIs(cliCfgPath)

	cliCard := C.ui_box_new(1, 0)
	addCSSClass(cliCard, "group-card")
	cliRow := C.ui_box_new(0, 12)
	addCSSClass(cliRow, "app-row")
	addCSSClass(cliRow, "app-row-last")

	cliIcon := newIcon("utilities-terminal-symbolic", 16)
	C.ui_widget_set_size_request(cliIcon, 34, 34)
	C.ui_widget_set_hexpand(cliIcon, 0)
	C.ui_widget_set_halign(cliIcon, C.int(alignCenter))
	C.ui_widget_set_valign(cliIcon, C.int(alignCenter))
	addCSSClass(cliIcon, "row-icon-wrap")
	addCSSClass(cliIcon, "row-icon-cli")
	C.ui_box_append(cliRow, cliIcon)

	cliInfo := C.ui_box_new(1, 2)
	C.ui_widget_set_hexpand(cliInfo, 1)
	C.ui_widget_set_valign(cliInfo, C.int(alignCenter))
	cliTop := C.ui_box_new(0, 7)
	cliTitle := newLabel("CLI rời trên máy (clis.json)")
	C.ui_label_set_xalign(cliTitle, 0.0)
	addCSSClass(cliTitle, "app-name")
	cliCnt := newLabel(fmt.Sprintf("%d tùy chỉnh", len(userCLIs)))
	addCSSClass(cliCnt, "source-chip")
	addCSSClass(cliCnt, "src-cli")
	C.ui_box_append(cliTop, cliTitle)
	C.ui_box_append(cliTop, cliCnt)
	cliDet := newLabel(cliCfgPath + " · Tự quét binary ELF trong ~/.local/bin, ~/bin, ~/.cargo/bin, /usr/local/bin")
	C.ui_label_set_xalign(cliDet, 0.0)
	C.ui_widget_set_hexpand(cliDet, 1)
	C.ui_label_set_ellipsize_end(cliDet)
	addCSSClass(cliDet, "app-detail")
	C.ui_box_append(cliInfo, cliTop)
	C.ui_box_append(cliInfo, cliDet)
	C.ui_box_append(cliRow, cliInfo)

	discoverBtn := newButton("Quét CLI trên máy")
	addCSSClass(discoverBtn, "row-action-btn")
	C.ui_widget_set_valign(discoverBtn, C.int(alignCenter))
	C.ui_widget_set_sensitive(discoverBtn, b2i(!a.busy))
	setTooltip(discoverBtn, "Tự dò các CLI binary ELF trên máy có hỗ trợ update/check-update và thêm vào clis.json")
	connectRow(discoverBtn, "clicked", func() { a.runDiscoverCLIs() })
	C.ui_box_append(cliRow, discoverBtn)

	editCLIBtn := newButton("Sửa clis.json")
	addCSSClass(editCLIBtn, "row-action-btn")
	C.ui_widget_set_valign(editCLIBtn, C.int(alignCenter))
	connectRow(editCLIBtn, "clicked", func() { a.openCLIConfigEditor() })
	C.ui_box_append(cliRow, editCLIBtn)

	C.ui_box_append(cliCard, cliRow)
	C.ui_widget_set_margins(cliCard, 0, 0, 0, 12)
	C.ui_box_append(a.listBox, cliCard)

	scriptsDir := a.mgr.ScriptsDir()
	scripts, err := sources.ListScripts(scriptsDir)
	setLabelText(a.cntScripts, fmt.Sprintf("%d", len(scripts)))

	// Top bar: title + path + Mở thư mục + Thêm script
	hdr := C.ui_box_new(0, 10)
	addCSSClass(hdr, "scripts-toolbar")

	titleCol := C.ui_box_new(1, 2)
	C.ui_widget_set_hexpand(titleCol, 1)
	tl := newLabel("Script cập nhật tùy chỉnh")
	C.ui_widget_set_halign(tl, C.int(alignStart))
	addCSSClass(tl, "scripts-title")
	pl := newLabel(scriptsDir)
	C.ui_widget_set_halign(pl, C.int(alignStart))
	C.ui_label_set_ellipsize_end(pl)
	addCSSClass(pl, "app-detail")
	C.ui_box_append(titleCol, tl)
	C.ui_box_append(titleCol, pl)
	C.ui_box_append(hdr, titleCol)

	openBtn := newButton("Mở thư mục")
	C.ui_widget_set_valign(openBtn, C.int(alignCenter))
	connectRow(openBtn, "clicked", func() {
		_ = os.MkdirAll(scriptsDir, 0o755)
		_ = exec.Command("xdg-open", scriptsDir).Start()
	})
	C.ui_box_append(hdr, openBtn)

	restoreBtn := newButton("Khôi phục mặc định")
	setTooltip(restoreBtn, "Tạo lại các script mặc định còn thiếu (antigravity.sh, antigravity-ide.sh, jetbrains.sh, local-deb.sh), không ghi đè file đang có")
	C.ui_widget_set_valign(restoreBtn, C.int(alignCenter))
	connectRow(restoreBtn, "clicked", func() {
		if err := sources.InstallDefaultScripts(scriptsDir, false); err != nil {
			setLabelText(a.statusLbl, fmt.Sprintf("Lỗi khôi phục script mặc định: %v", err))
			return
		}
		setLabelText(a.statusLbl, "Đã kiểm tra và khôi phục các script mặc định còn thiếu.")
		a.updateSidebarCounts()
		a.renderList()
		a.startScan()
	})
	C.ui_box_append(hdr, restoreBtn)

	addBtn := newButton("+ Thêm script")
	addCSSClass(addBtn, "suggested-action")
	addCSSClass(addBtn, "primary-cta")
	C.ui_widget_set_valign(addBtn, C.int(alignCenter))
	connectRow(addBtn, "clicked", func() {
		a.openScriptEditor("", sources.DefaultScriptTemplate, true)
	})
	C.ui_box_append(hdr, addBtn)
	C.ui_box_append(a.listBox, hdr)

	if err != nil {
		errLbl := newLabel(fmt.Sprintf("Lỗi đọc thư mục script: %v", err))
		addCSSClass(errLbl, "editor-feedback")
		addCSSClass(errLbl, "editor-feedback-err")
		C.ui_box_append(a.listBox, errLbl)
		return
	}

	// Filter by searchText if user typed in search bar
	var filtered []sources.ScriptInfo
	for _, sc := range scripts {
		if a.searchText != "" {
			hay := strings.ToLower(sc.Name + " " + sc.Description)
			if !strings.Contains(hay, a.searchText) {
				continue
			}
		}
		filtered = append(filtered, sc)
	}

	if len(filtered) == 0 {
		box := C.ui_box_new(1, 6)
		addCSSClass(box, "empty-box")
		C.ui_widget_set_halign(box, C.int(alignCenter))
		ic := newIcon("document-edit-symbolic", 42)
		et := newLabel("Chưa có script nào")
		addCSSClass(et, "empty-title")
		es := newLabel("Bấm '+ Thêm script' ở góc phải để tự tạo script check & update cho app bất kỳ.")
		addCSSClass(es, "empty-sub")
		C.ui_box_append(box, ic)
		C.ui_box_append(box, et)
		C.ui_box_append(box, es)
		C.ui_box_append(a.listBox, box)
		a.refreshUpdateButton()
		return
	}

	card := C.ui_box_new(1, 0)
	addCSSClass(card, "group-card")
	for idx, sc := range filtered {
		sc := sc
		row := C.ui_box_new(0, 12)
		addCSSClass(row, "app-row")
		if idx == len(filtered)-1 {
			addCSSClass(row, "app-row-last")
		}

		ic := newIcon("utilities-terminal-symbolic", 16)
		C.ui_widget_set_size_request(ic, 34, 34)
		C.ui_widget_set_hexpand(ic, 0)
		C.ui_widget_set_halign(ic, C.int(alignCenter))
		C.ui_widget_set_valign(ic, C.int(alignCenter))
		addCSSClass(ic, "row-icon-wrap")
		addCSSClass(ic, "row-icon-cli")
		C.ui_box_append(row, ic)

		info := C.ui_box_new(1, 2)
		C.ui_widget_set_hexpand(info, 1)
		C.ui_widget_set_valign(info, C.int(alignCenter))

		topLine := C.ui_box_new(0, 7)
		nameLbl := newLabel(sc.Name)
		C.ui_label_set_xalign(nameLbl, 0.0)
		addCSSClass(nameLbl, "app-name")
		C.ui_box_append(topLine, nameLbl)

		stText := "Đang bật"
		stCls := "ver-uptodate"
		if !sc.Enabled {
			stText = "Đang tắt"
			stCls = ""
		}
		stChip := newLabel(stText)
		addCSSClass(stChip, "source-chip")
		if stCls != "" {
			addCSSClass(stChip, stCls)
		}
		C.ui_box_append(topLine, stChip)
		C.ui_box_append(info, topLine)

		desc := sc.Description
		if desc == "" {
			desc = sc.Path
		}
		detLbl := newLabel(desc)
		C.ui_label_set_xalign(detLbl, 0.0)
		C.ui_widget_set_hexpand(detLbl, 1)
		C.ui_label_set_ellipsize_end(detLbl)
		addCSSClass(detLbl, "app-detail")
		C.ui_box_append(info, detLbl)
		C.ui_box_append(row, info)

		// Action buttons: Chạy thử, Sửa, Tắt/Bật, Xóa
		testBtn := newButton("Chạy thử")
		addCSSClass(testBtn, "row-action-btn")
		C.ui_widget_set_valign(testBtn, C.int(alignCenter))
		C.ui_widget_set_sensitive(testBtn, b2i(sc.Enabled && !a.busy))
		connectRow(testBtn, "clicked", func() { a.runScriptCheckTest(sc) })
		C.ui_box_append(row, testBtn)

		editBtn := newButton("Sửa")
		addCSSClass(editBtn, "row-action-btn")
		C.ui_widget_set_valign(editBtn, C.int(alignCenter))
		connectRow(editBtn, "clicked", func() {
			raw, _ := os.ReadFile(sc.Path)
			a.openScriptEditor(sc.Name, string(raw), false)
		})
		C.ui_box_append(row, editBtn)

		toggleLbl := "Tắt"
		if !sc.Enabled {
			toggleLbl = "Bật"
		}
		toggleBtn := newButton(toggleLbl)
		addCSSClass(toggleBtn, "row-action-btn")
		C.ui_widget_set_valign(toggleBtn, C.int(alignCenter))
		connectRow(toggleBtn, "clicked", func() {
			if err := sources.SetScriptEnabled(sc.Path, !sc.Enabled); err != nil {
				setLabelText(a.statusLbl, fmt.Sprintf("Lỗi đổi trạng thái %s: %v", sc.Name, err))
				return
			}
			a.renderList()
			a.startScan()
		})
		C.ui_box_append(row, toggleBtn)

		delBtn := newButton("Xóa")
		addCSSClass(delBtn, "row-action-btn")
		addCSSClass(delBtn, "danger-btn")
		C.ui_widget_set_valign(delBtn, C.int(alignCenter))
		connectRow(delBtn, "clicked", func() {
			if err := sources.DeleteScript(scriptsDir, sc.Path); err != nil {
				setLabelText(a.statusLbl, fmt.Sprintf("Lỗi xóa %s: %v", sc.Name, err))
				return
			}
			setLabelText(a.statusLbl, fmt.Sprintf("Đã xóa script %s", sc.Name))
			a.updateSidebarCounts()
			a.renderList()
			a.startScan()
		})
		C.ui_box_append(row, delBtn)

		C.ui_box_append(card, row)
	}
	C.ui_box_append(a.listBox, card)
	a.refreshUpdateButton()
	trimMemory()
}

func (a *App) runScriptCheckTest(sc sources.ScriptInfo) {
	a.clearLog()
	a.setLogOpen(true)
	a.appendLog(fmt.Sprintf("=== Chạy thử %s check ===", sc.Name))
	go func() {
		items, raw, err := sources.TestScriptFile(context.Background(), sc.Path)
		if raw != "" {
			a.appendLog(raw)
		}
		if err != nil {
			a.appendLog(fmt.Sprintf("[LỖI] %v", err))
			return
		}
		a.appendLog(fmt.Sprintf("[OK] Đọc được %d ứng dụng từ %s.", len(items), sc.Name))
		for _, it := range items {
			a.appendLog(fmt.Sprintf("  - %s: %s -> %s (%s)", it.Name, it.InstalledVersion, it.LatestVersion, it.Status))
		}
	}()
}

func (a *App) openScriptEditor(existingName, initialContent string, isNew bool) {
	title := "Sửa script: " + existingName
	if isNew {
		title = "Thêm script cập nhật mới"
	}
	var dlg *C.GtkWidget
	withCStr(title, func(cs *C.char) {
		dlg = C.ui_modal_window_new_resizable(a.win, cs, 800, 660)
	})

	box := C.ui_box_new(1, 10)
	C.ui_widget_set_margins(box, 16, 16, 14, 14)

	// Filename row + quick templates (when creating new)
	nameRow := C.ui_box_new(0, 8)
	nameLbl := newLabel("Tên file:")
	C.ui_widget_set_valign(nameLbl, C.int(alignCenter))
	var nameEntry *C.GtkWidget
	withCStr("vd: myapp.sh", func(cs *C.char) {
		nameEntry = C.ui_entry_new(cs)
	})
	C.ui_widget_set_hexpand(nameEntry, 1)
	if existingName != "" {
		withCStr(existingName, func(cs *C.char) { C.ui_editable_set_text(nameEntry, cs) })
	}
	if !isNew {
		C.ui_widget_set_sensitive(nameEntry, 0)
	}
	C.ui_box_append(nameRow, nameLbl)
	C.ui_box_append(nameRow, nameEntry)

	var tplGitHubBtn, tplCLIBtn *C.GtkWidget
	if isNew {
		tplGitHubBtn = newButton("Mẫu GitHub")
		tplCLIBtn = newButton("Mẫu CLI")
		C.ui_box_append(nameRow, tplGitHubBtn)
		C.ui_box_append(nameRow, tplCLIBtn)
	}
	C.ui_box_append(box, nameRow)

	// Collapsible mandatory contract guide (expanded by default when adding new script)
	guideOpen := isNew
	guideToggle := newButton("▾ Chuẩn bắt buộc để script hoạt động với Updeck")
	if !guideOpen {
		setButtonLabel(guideToggle, "▸ Chuẩn bắt buộc để script hoạt động với Updeck")
	}
	C.ui_widget_set_halign(guideToggle, C.int(alignStart))
	addCSSClass(guideToggle, "group-action-btn")
	C.ui_box_append(box, guideToggle)

	guideCard := C.ui_box_new(1, 0)
	addCSSClass(guideCard, "contract-card")
	guideLbl := newLabel(sources.ScriptContractGuide)
	C.ui_label_set_xalign(guideLbl, 0.0)
	C.ui_widget_set_halign(guideLbl, C.int(alignStart))
	C.ui_box_append(guideCard, guideLbl)
	C.ui_widget_set_visible(guideCard, b2i(guideOpen))
	C.ui_box_append(box, guideCard)

	var modalIDs []C.uint
	modalIDs = append(modalIDs, connectPerm(guideToggle, "clicked", func() {
		guideOpen = !guideOpen
		C.ui_widget_set_visible(guideCard, b2i(guideOpen))
		if guideOpen {
			setButtonLabel(guideToggle, "▾ Chuẩn bắt buộc để script hoạt động với Updeck")
		} else {
			setButtonLabel(guideToggle, "▸ Chuẩn bắt buộc để script hoạt động với Updeck")
		}
	}))

	// Code editor
	edScroll := C.ui_scrolled_window_new(1, 290)
	addCSSClass(edScroll, "editor-scroll")
	var editor *C.GtkWidget
	withCStr(initialContent, func(cs *C.char) {
		editor = C.ui_text_view_new_editor(cs)
	})
	addCSSClass(editor, "editor-view")
	C.ui_scrolled_window_set_child(edScroll, editor)
	C.ui_box_append(box, edScroll)

	if isNew {
		modalIDs = append(modalIDs,
			connectPerm(tplGitHubBtn, "clicked", func() {
				withCStr(sources.TemplateGitHubRelease, func(cs *C.char) { C.ui_text_view_set_text(editor, cs) })
			}),
			connectPerm(tplCLIBtn, "clicked", func() {
				withCStr(sources.TemplateCLISelfUpdate, func(cs *C.char) { C.ui_text_view_set_text(editor, cs) })
			}),
		)
	}

	// Inline feedback banner (hidden until test or error)
	feedbackLbl := newLabel("")
	C.ui_widget_set_halign(feedbackLbl, C.int(alignStart))
	C.ui_label_set_ellipsize_end(feedbackLbl)
	addCSSClass(feedbackLbl, "editor-feedback")
	C.ui_widget_set_visible(feedbackLbl, 0)
	C.ui_box_append(box, feedbackLbl)

	setFeedback := func(msg string, isErr bool) {
		setLabelText(feedbackLbl, msg)
		removeCSSClass(feedbackLbl, "editor-feedback-ok")
		removeCSSClass(feedbackLbl, "editor-feedback-err")
		if isErr {
			addCSSClass(feedbackLbl, "editor-feedback-err")
		} else {
			addCSSClass(feedbackLbl, "editor-feedback-ok")
		}
		C.ui_widget_set_visible(feedbackLbl, 1)
	}

	// Bottom buttons
	btnRow := C.ui_box_new(0, 8)
	testBtn := newButton("Kiểm tra chuẩn & chạy thử")
	C.ui_box_append(btnRow, testBtn)

	sp := C.ui_box_new(0, 0)
	C.ui_widget_set_hexpand(sp, 1)
	C.ui_box_append(btnRow, sp)

	cancelBtn := newButton("Hủy")
	saveBtn := newButton("Lưu & Quét lại")
	addCSSClass(saveBtn, "suggested-action")
	addCSSClass(saveBtn, "primary-cta")
	C.ui_box_append(btnRow, cancelBtn)
	C.ui_box_append(btnRow, saveBtn)
	C.ui_box_append(box, btnRow)

	modalIDs = append(modalIDs,
		connectPerm(testBtn, "clicked", func() {
			rawName := C.GoString(C.ui_editable_get_text(nameEntry))
			if strings.TrimSpace(rawName) == "" {
				rawName = "test.sh"
			}
			code := getTextViewText(editor)
			C.ui_widget_set_sensitive(testBtn, 0)
			setFeedback("Đang kiểm tra chuẩn & chạy thử check...", false)
			go func() {
				res := sources.ValidateScriptContent(context.Background(), rawName, code)
				idleAdd(func() {
					C.ui_widget_set_sensitive(testBtn, 1)
					if res.Err != nil {
						setFeedback("Chưa đạt chuẩn: "+res.Err.Error(), true)
						return
					}
					names := make([]string, 0, len(res.Items))
					for _, it := range res.Items {
						names = append(names, fmt.Sprintf("%s (%s→%s)", it.Name, model.DisplayVersion(it.InstalledVersion), model.DisplayVersion(it.LatestVersion)))
					}
					msg := fmt.Sprintf("Đạt chuẩn (%d app): %s", len(res.Items), strings.Join(names, ", "))
					if len(names) == 0 {
						msg = "Đạt chuẩn: trả về 0 ứng dụng (app chưa cài hoặc danh sách rỗng)."
					}
					if len(res.Warnings) > 0 {
						msg += " · Lưu ý: " + strings.Join(res.Warnings, "; ")
					}
					setFeedback(msg, false)
				})
			}()
		}),
		connectPerm(cancelBtn, "clicked", func() {
			C.ui_window_close(dlg)
		}),
		connectPerm(saveBtn, "clicked", func() {
			rawName := C.GoString(C.ui_editable_get_text(nameEntry))
			code := getTextViewText(editor)
			if _, err := sources.ValidateScriptSyntax(rawName, code); err != nil {
				setFeedback("Chưa đạt chuẩn: "+err.Error(), true)
				return
			}
			savedPath, err := sources.SaveScript(a.mgr.ScriptsDir(), rawName, code)
			if err != nil {
				setFeedback("Không thể lưu: "+err.Error(), true)
				return
			}
			C.ui_window_close(dlg)
			setLabelText(a.statusLbl, "Đã lưu script: "+savedPath)
			a.updateSidebarCounts()
			a.renderList()
			a.startScan()
		}),
	)

	C.ui_window_connect_close_request(dlg, regClose(func() {
		unregPerm(modalIDs)
		trimMemory()
	}))

	C.ui_window_set_child(dlg, box)
	C.ui_window_present(dlg)
}

func (a *App) runDiscoverCLIs() {
	if a.busy {
		return
	}
	a.clearLog()
	a.setLogOpen(true)
	a.setBusy(true, "Đang quét các CLI rời trên máy...")
	a.appendLog("=== Quét & tự phát hiện CLI trong ~/.local/bin, ~/bin, ~/.cargo/bin, /usr/local/bin ===")

	go func() {
		added, cfgPath, err := sources.DiscoverAndSaveCLIs(context.Background(), a.mgr.Home())
		idleAdd(func() {
			if err != nil {
				a.appendLog(fmt.Sprintf("[LỖI] Quét CLI thất bại: %v", err))
				a.setBusy(false, fmt.Sprintf("Lỗi quét CLI: %v", err))
				a.renderList()
				return
			}
			if len(added) == 0 {
				a.appendLog(fmt.Sprintf("[XONG] Không phát hiện thêm CLI mới nào (%s).", cfgPath))
				a.setBusy(false, "Không phát hiện thêm CLI mới.")
				a.renderList()
				return
			}
			a.appendLog(fmt.Sprintf("[OK] Đã thêm %d CLI vào %s:", len(added), cfgPath))
			for _, c := range added {
				chk := c.CheckCmd
				if chk == "" && c.GitHub != "" {
					chk = "github:" + c.GitHub
				}
				if chk == "" {
					chk = "thủ công"
				}
				a.appendLog(fmt.Sprintf("  + %s (check: %s · update: %s)", c.Bin, chk, c.UpdateCmd))
			}
			a.busy = false
			a.startScan()
		})
	}()
}

func (a *App) openCLIConfigEditor() {
	cfgPath := a.mgr.CLIConfigPath()
	initial := sources.CLIConfigTemplate
	if raw, err := os.ReadFile(cfgPath); err == nil && len(strings.TrimSpace(string(raw))) > 0 {
		initial = string(raw)
	}

	var dlg *C.GtkWidget
	withCStr("Chỉnh sửa CLI tùy chỉnh (clis.json)", func(cs *C.char) {
		dlg = C.ui_modal_window_new_resizable(a.win, cs, 760, 580)
	})

	box := C.ui_box_new(1, 10)
	C.ui_widget_set_margins(box, 16, 16, 14, 14)

	guideCard := C.ui_box_new(1, 0)
	addCSSClass(guideCard, "contract-card")
	guideLbl := newLabel(sources.CLIConfigGuide)
	C.ui_label_set_xalign(guideLbl, 0.0)
	C.ui_widget_set_halign(guideLbl, C.int(alignStart))
	C.ui_box_append(guideCard, guideLbl)
	C.ui_box_append(box, guideCard)

	edScroll := C.ui_scrolled_window_new(1, 280)
	addCSSClass(edScroll, "editor-scroll")
	var editor *C.GtkWidget
	withCStr(initial, func(cs *C.char) {
		editor = C.ui_text_view_new_editor(cs)
	})
	addCSSClass(editor, "editor-view")
	C.ui_scrolled_window_set_child(edScroll, editor)
	C.ui_box_append(box, edScroll)

	feedbackLbl := newLabel("")
	C.ui_widget_set_halign(feedbackLbl, C.int(alignStart))
	C.ui_label_set_ellipsize_end(feedbackLbl)
	addCSSClass(feedbackLbl, "editor-feedback")
	C.ui_widget_set_visible(feedbackLbl, 0)
	C.ui_box_append(box, feedbackLbl)

	setFeedback := func(msg string, isErr bool) {
		setLabelText(feedbackLbl, msg)
		removeCSSClass(feedbackLbl, "editor-feedback-ok")
		removeCSSClass(feedbackLbl, "editor-feedback-err")
		if isErr {
			addCSSClass(feedbackLbl, "editor-feedback-err")
		} else {
			addCSSClass(feedbackLbl, "editor-feedback-ok")
		}
		C.ui_widget_set_visible(feedbackLbl, 1)
	}

	btnRow := C.ui_box_new(0, 8)
	sp := C.ui_box_new(0, 0)
	C.ui_widget_set_hexpand(sp, 1)
	C.ui_box_append(btnRow, sp)
	cancelBtn := newButton("Hủy")
	saveBtn := newButton("Lưu & Quét lại")
	addCSSClass(saveBtn, "suggested-action")
	addCSSClass(saveBtn, "primary-cta")
	C.ui_box_append(btnRow, cancelBtn)
	C.ui_box_append(btnRow, saveBtn)
	C.ui_box_append(box, btnRow)

	var modalIDs []C.uint
	modalIDs = append(modalIDs,
		connectPerm(cancelBtn, "clicked", func() { C.ui_window_close(dlg) }),
		connectPerm(saveBtn, "clicked", func() {
			raw := getTextViewText(editor)
			parsed, err := sources.ParseCLIConfigJSON([]byte(raw))
			if err != nil {
				setFeedback(err.Error(), true)
				return
			}
			if err := sources.SaveUserCLIs(cfgPath, parsed); err != nil {
				setFeedback("Không thể lưu clis.json: "+err.Error(), true)
				return
			}
			C.ui_window_close(dlg)
			setLabelText(a.statusLbl, fmt.Sprintf("Đã lưu %d CLI tùy chỉnh vào %s", len(parsed), cfgPath))
			a.renderList()
			a.startScan()
		}),
	)

	C.ui_window_connect_close_request(dlg, regClose(func() {
		unregPerm(modalIDs)
		trimMemory()
	}))

	C.ui_window_set_child(dlg, box)
	C.ui_window_present(dlg)
}
