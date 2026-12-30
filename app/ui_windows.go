//go:build windows

package main

import (
	"bytes"
	"context"
	"embed"
	"fmt"
	"image"
	"image/color"
	_ "image/png"
	"os"
	"strconv"
	"strings"
	"unsafe"
	"sync"
	"time"

	"github.com/lxn/walk"
	d "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

//go:embed logo.png icon.png
var uiFS embed.FS

var (
	logoImg image.Image // the wide logo, for the header and the splash
	iconImg image.Image // the square icon, for the window and the taskbar
	appIcon *walk.Icon
	headBmp *walk.Bitmap
	splashBmp *walk.Bitmap
)

// ---------------------------------------------------------------- models

// listModel is the download list behind the native table view.
type listModel struct {
	walk.TableModelBase
	rows []Row
}

func (m *listModel) RowCount() int { return len(m.rows) }

func (m *listModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.rows) {
		return ""
	}
	r := m.rows[row]
	switch col {
	case 0:
		return r.Name
	case 1:
		return r.Size
	case 2:
		return r.Progress
	case 3:
		return r.Speed
	case 4:
		return r.ETA
	case 5:
		return r.Status
	}
	return ""
}

// connRow is one connection line in the download window.
type connRow struct {
	N    int
	Done string
	Info string
}

type connModel struct {
	walk.TableModelBase
	rows []connRow
}

func (m *connModel) RowCount() int { return len(m.rows) }

func (m *connModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.rows) {
		return ""
	}
	r := m.rows[row]
	switch col {
	case 0:
		return r.N
	case 1:
		return r.Done
	case 2:
		return r.Info
	}
	return ""
}

// ---------------------------------------------------------------- ui

type ui struct {
	m    *Manager
	lang string

	mw    *walk.Dialog
	tv    *walk.TableView
	model *listModel

	rows  []Row
	items []View
	selID string

	empty *walk.Label
	dName *walk.Label
	dInfo *walk.Label
	bar   *walk.ProgressBar
	parts *walk.CustomWidget

	partsSegs  []Seg
	partsSize  int64
	partsState string

	status *walk.Label

	btnAdd, btnPauseAll, btnResumeAll, btnClear, btnSettings, btnLang, btnAbout *walk.PushButton
	btnPause, btnResume, btnOpen, btnFolder, btnWin, btnEdit, btnRemove, btnDel *walk.PushButton
	group                                                                    *walk.GroupBox

	stretched bool
	mu    sync.Mutex
	wins  map[string]*dlWin
	quit  chan struct{}
	ended bool
}

type menuRef struct {
	menu *walk.Menu
	key  string
}

func (u *ui) t(key string) string { return T(u.lang, key) }

// runUI shows the splash and the main window and blocks until the window closes.
func runUI(m *Manager) {
	if b, err := uiFS.ReadFile("icon.png"); err == nil {
		if im, _, err := image.Decode(bytes.NewReader(b)); err == nil {
			iconImg = im
			if ic, err := walk.NewIconFromImage(im); err == nil {
				appIcon = ic
			}
		}
	}
	if b, err := uiFS.ReadFile("logo.png"); err == nil {
		if im, _, err := image.Decode(bytes.NewReader(b)); err == nil {
			logoImg = im
		}
	}
	if logoImg != nil {
		headBmp, _ = walk.NewBitmapFromImage(fitImage(iconImg, 44, 44))
	if headBmp == nil {
		logWarn("header logo could not be loaded")
	}
		splashBmp, _ = walk.NewBitmapFromImage(fitImage(logoImg, 384, 128))
	}

	u := &ui{m: m, lang: NormLang(m.Settings().Lang), model: &listModel{}, wins: map[string]*dlWin{}, quit: make(chan struct{})}

	splash := u.showSplash()

	if err := u.create(); err != nil {
		logWarn("main window: %v", err)
		if splash != nil {
			splash.Close(walk.DlgCmdCancel)
		}
		return
	}

	delay := 2200 * time.Millisecond
	if v := os.Getenv("ADHAMGET_SPLASH_MS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			delay = time.Duration(n) * time.Millisecond
		}
	}
	// The splash owns the message loop until its time is up, then the main
	// window takes over. walk shows a window from Run(), so the main window
	// must not be the one running the loop while the splash is up.
	if splash != nil {
		go func() {
			time.Sleep(delay)
			splash.Synchronize(func() { splash.Close(walk.DlgCmdCancel) })
		}()
		splash.Run()
	}

	showDownloadWindowHook = func(id string) {
		u.mw.Synchronize(func() { u.openDownloadWindow(id) })
	}
	raiseMainHook = func() {
		u.mw.Synchronize(func() {
			u.mw.Show()
			u.mw.SetFocus()
			u.refresh()
		})
	}

	u.mw.Run()

	u.mu.Lock()
	u.ended = true
	u.mu.Unlock()
	close(u.quit)
}

// showSplash puts the logo and a moving bar on screen while the app starts.
func (u *ui) showSplash() *walk.Dialog {
	var dlg *walk.Dialog
	var pb *walk.ProgressBar
	build := d.Dialog{
		AssignTo:  &dlg,
		Title:     "AdhamGet " + Version,
		FixedSize: true,
		MinSize:   d.Size{Width: 440, Height: 240},
		Layout:    d.VBox{Margins: d.Margins{Left: 24, Top: 18, Right: 24, Bottom: 18}},
		Children: []d.Widget{
			d.ImageView{Image: splashBmp, Mode: d.ImageViewModeShrink, MinSize: d.Size{Width: 384, Height: 120}, MaxSize: d.Size{Width: 384, Height: 120}, Alignment: d.AlignHCenterVNear},
			d.Label{Text: "AdhamGet " + Version, Alignment: d.AlignHCenterVCenter, Font: d.Font{Family: "Segoe UI", PointSize: 12, Bold: true}},
			d.Label{Text: T(u.lang, "starting"), Alignment: d.AlignHCenterVCenter},
			d.ProgressBar{AssignTo: &pb, MarqueeMode: true, MaxValue: 100, MinSize: d.Size{Height: 14}},
		},
	}
	if err := build.Create(nil); err != nil {
		logWarn("splash: %v", err)
		return nil
	}
	if appIcon != nil {
		dlg.SetIcon(appIcon)
	}
	dlg.Show()
	return dlg
}

// ---------------------------------------------------------------- main window

func (u *ui) window() d.Dialog {
	return d.Dialog{
		AssignTo:           &u.mw,
		FixedSize:          false,
		Title: "AdhamGet " + Version,
		Icon:               appIcon,
		Size:               d.Size{Width: 1040, Height: 720},
		MinSize:            d.Size{Width: 860, Height: 580},
		Layout:             d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}},
		OnMouseDown:        u.windowClick,
		RightToLeftLayout:  false,
		RightToLeftReading: false,
		Children: []d.Widget{
			d.Composite{
				Layout: d.HBox{MarginsZero: true, Spacing: 8},
				Children: []d.Widget{
					d.CustomWidget{
						MinSize: d.Size{Width: 40, Height: 40},
						MaxSize: d.Size{Width: 40, Height: 40},
						Paint: func(canvas *walk.Canvas, update walk.Rectangle) error {
							if logoImg == nil {
								return nil
							}
							b := canvas.BoundsPixels()
							side := b.Width
							if b.Height < side {
								side = b.Height
							}
							if side <= 0 {
								return nil
							}
							bmp, err := walk.NewBitmapFromImage(scaleImage(logoImg, side, side))
							if err != nil {
								return nil
							}
							defer bmp.Dispose()
							return canvas.DrawImageStretchedPixels(bmp, walk.Rectangle{
								X: b.X + (b.Width-side)/2, Y: b.Y + (b.Height-side)/2, Width: side, Height: side})
						},
					},
					d.CustomWidget{
						MinSize: d.Size{Width: 44, Height: 44},
						MaxSize: d.Size{Width: 44, Height: 44},
						Paint: func(canvas *walk.Canvas, update walk.Rectangle) error {
							if headBmp == nil {
								return nil
							}
							b := canvas.BoundsPixels()
							return canvas.DrawImageStretchedPixels(headBmp, walk.Rectangle{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height})
						},
					},
					d.Composite{
						Layout: d.VBox{MarginsZero: true, Spacing: 0},
						Children: []d.Widget{
							d.Label{Text: "AdhamGet", Font: d.Font{Family: "Segoe UI", PointSize: 15, Bold: true}},
							d.Label{Text: u.t("owner"), TextColor: walk.RGB(110, 118, 128), Font: d.Font{Family: "Segoe UI", PointSize: 8}},
						},
					},
					d.HSpacer{},
					d.PushButton{AssignTo: &u.btnAdd, Text: u.t("add"), MinSize: d.Size{Width: 120}, OnClicked: func() { u.addDialog() }},
					d.PushButton{AssignTo: &u.btnPauseAll, Text: u.t("pauseAll"), MinSize: d.Size{Width: 100}, OnClicked: func() { u.forAll(true) }},
					d.PushButton{AssignTo: &u.btnResumeAll, Text: u.t("resumeAll"), MinSize: d.Size{Width: 100}, OnClicked: func() { u.forAll(false) }},
					d.PushButton{AssignTo: &u.btnClear, Text: u.t("clearDone"), MinSize: d.Size{Width: 100}, OnClicked: u.clearDone},
					d.PushButton{AssignTo: &u.btnSettings, Text: u.t("settings"), MinSize: d.Size{Width: 100}, OnClicked: u.settingsDialog},
					d.PushButton{AssignTo: &u.btnLang, Text: u.t("langName"), MinSize: d.Size{Width: 66}, OnClicked: u.toggleLang},
					d.PushButton{AssignTo: &u.btnAbout, Text: "?", MinSize: d.Size{Width: 30}, OnClicked: u.aboutDialog},
				},
			},

			d.Label{AssignTo: &u.empty, Text: u.t("empty"), TextColor: walk.RGB(110, 118, 128)},

			d.TableView{
				AssignTo:              &u.tv,
				Model:                 u.model,
				AlternatingRowBG:      true,
				ColumnsOrderable:      false,
				ColumnsSizable:        true,
				StretchFactor:         1,
				OnCurrentIndexChanged:    u.onSelect,
				OnSelectedIndexesChanged: u.onSelect,
				OnMouseDown:              u.clickRow,
				OnItemActivated: func() {
					if u.selID != "" {
						u.openDownloadWindow(u.selID)
					}
				},
				Columns: u.columns(),
			},

			d.GroupBox{
				AssignTo: &u.group,
				Title:    u.t("details"),
				Layout:   d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					d.Label{AssignTo: &u.dName, Text: u.t("noSel"), Font: d.Font{Family: "Segoe UI", PointSize: 10, Bold: true}},
					d.ProgressBar{AssignTo: &u.bar, MaxValue: 1000, MinSize: d.Size{Height: 16}},
					d.Label{AssignTo: &u.dInfo, Text: ""},
					d.CustomWidget{
						AssignTo: &u.parts,
						MinSize:  d.Size{Height: 20},
						MaxSize:  d.Size{Height: 20},
						Paint: func(canvas *walk.Canvas, update walk.Rectangle) error {
							return paintParts(canvas, canvas.BoundsPixels(), u.partsSegs, u.partsSize, u.partsState)
						},
					},
					d.Composite{
						Layout: d.HBox{MarginsZero: true, Spacing: 6},
						Children: []d.Widget{
							d.PushButton{AssignTo: &u.btnPause, MinSize: d.Size{Width: 96}, Text: u.t("pause"), OnClicked: func() { u.itemAction("pause") }},
							d.PushButton{AssignTo: &u.btnResume, MinSize: d.Size{Width: 96}, Text: u.t("resume"), OnClicked: func() { u.itemAction("resume") }},
							d.PushButton{AssignTo: &u.btnOpen, MinSize: d.Size{Width: 96}, Text: u.t("open"), OnClicked: func() { u.itemAction("open") }},
							d.PushButton{AssignTo: &u.btnFolder, MinSize: d.Size{Width: 96}, Text: u.t("folderBtn"), OnClicked: func() { u.itemAction("folder") }},
							d.PushButton{AssignTo: &u.btnWin, MinSize: d.Size{Width: 96}, Text: u.t("win"), OnClicked: func() { u.itemAction("window") }},
							d.PushButton{AssignTo: &u.btnEdit, MinSize: d.Size{Width: 96}, Text: u.t("edit"), OnClicked: func() { u.editDialog() }},
							d.PushButton{AssignTo: &u.btnRemove, MinSize: d.Size{Width: 96}, Text: u.t("remove"), OnClicked: func() { u.itemAction("remove") }},
							d.PushButton{AssignTo: &u.btnDel, MinSize: d.Size{Width: 96}, Text: u.t("del"), OnClicked: func() { u.itemAction("delete") }},
							d.HSpacer{},
						},
					},
				},
			},
		},
	}
}

// columns builds the list columns; in Arabic the name column sits on the right.
func (u *ui) columns() []d.TableViewColumn {
	cols := []d.TableViewColumn{
		{Title: u.t("name"), Width: 250},
		{Title: u.t("size"), Width: 80},
		{Title: u.t("progress"), Width: 75},
		{Title: u.t("speed"), Width: 95},
		{Title: u.t("eta"), Width: 85},
		{Title: u.t("status"), Width: 190},
	}
	if u.lang == "ar" {
		for i, j := 0, len(cols)-1; i < j; i, j = i+1, j-1 {
			cols[i], cols[j] = cols[j], cols[i]
		}
	}
	return cols
}

func (u *ui) create() error {
	w := u.window()
	if err := w.Create(nil); err != nil {
		return err
	}
	if u.mw == nil {
		return fmt.Errorf("no window")
	}
	if appIcon != nil {
		u.mw.SetIcon(appIcon)
	}
	u.stretched = false
	u.mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if ActiveCount(u.items) > 0 {
			if walk.MsgBox(u.mw, "AdhamGet", u.t("confirmQuit"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
				*canceled = true
				return
			}
		}
		u.mu.Lock()
		for id, dw := range u.wins {
			dw.dlg.Close(walk.DlgCmdCancel)
			delete(u.wins, id)
		}
		u.mu.Unlock()
	})
	go u.ticker()
	return nil
}

// ticker refreshes the window twice a second while the app runs.
func (u *ui) ticker() {
	t := time.NewTicker(500 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-u.quit:
			return
		case <-t.C:
			u.mu.Lock()
			ended := u.ended
			u.mu.Unlock()
			if ended {
				return
			}
			u.mw.Synchronize(u.refresh)
		}
	}
}

// refresh reads the engine and updates the list, the details panel and the
// status bar. It also refreshes every open download window.
func (u *ui) refresh() {
	items := make([]View, 0, 8)
	for _, dl := range u.m.List() {
		items = append(items, dl.View())
	}
	u.items = items
	rows := BuildRows(items, u.lang)
	u.rows = rows

	// Keep the selection on the same download across refreshes.
	selIdx := -1
	for i, r := range rows {
		if r.ID == u.selID {
			selIdx = i
			break
		}
	}
	sameIDs := len(rows) == len(u.model.rows)
	if sameIDs {
		for i := range rows {
			if rows[i].ID != u.model.rows[i].ID {
				sameIDs = false
				break
			}
		}
	}
	changed := !sameIDs || !sameValues(u.model.rows, rows)
	if changed {
		cur := u.tv.CurrentIndex()
		u.model.rows = rows
		if sameIDs {
			u.model.PublishRowsChanged(0, len(rows)-1)
		} else {
			u.model.PublishRowsReset()
		}
		// keep the same row selected across a refresh
		switch {
		case selIdx >= 0 && selIdx < len(rows):
			u.tv.SetCurrentIndex(selIdx)
		case cur >= 0 && cur < len(rows):
			u.tv.SetCurrentIndex(cur)
		}
	}
	if len(rows) == 0 {
		u.selID = ""
	} else if u.selID == "" {
		// nothing selected yet: put the cursor on the first download so the
		// panel and the buttons always have a target
		u.selID = rows[0].ID
		if u.tv.CurrentIndex() < 0 {
			u.tv.SetCurrentIndex(0)
		}
	}

	if !u.stretched && u.tv.Bounds().Width > 100 {
		if err := u.tv.SetLastColumnStretched(true); err == nil {
			u.stretched = true
		}
	}
	u.empty.SetVisible(len(items) == 0)
	if u.status != nil {
		u.status.SetText(StatusLine(u.lang, len(items), TotalSpeed(items), Version))
	}
	u.updateDetails()
	u.updateButtons()

	u.mu.Lock()
	wins := make([]*dlWin, 0, len(u.wins))
	for _, w := range u.wins {
		wins = append(wins, w)
	}
	u.mu.Unlock()
	for _, w := range wins {
		w.refresh()
	}
}

// sameValues reports whether two row lists show the same text.
func sameValues(a, b []Row) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// windowClick turns a click inside the list into a row selection. The list view
// does not report a current item on its own here, so the hit test is done here.
func (u *ui) windowClick(x, y int, button walk.MouseButton) {
	if button != walk.LeftButton || u.tv == nil {
		return
	}
	tb := u.tv.Bounds()
	if x < tb.X || x >= tb.X+tb.Width || y < tb.Y || y >= tb.Y+tb.Height {
		return
	}
	u.clickRow(x-tb.X, y-tb.Y, button)
}

// clickRow selects the row under the pointer. The list view does not always
// report a current item by itself, so the hit test is done here.
func (u *ui) clickRow(x, y int, button walk.MouseButton) {
	if button != walk.LeftButton || u.tv == nil {
		return
	}
	var hi win.LVHITTESTINFO
	hi.Pt = win.POINT{X: int32(x), Y: int32(y)}
	win.SendMessage(win.HWND(u.tv.Handle()), win.LVM_HITTEST, 0, uintptr(unsafe.Pointer(&hi)))
	i := int(hi.IItem)
	if i < 0 || i >= len(u.rows) {
		return
	}
	u.tv.SetFocus()
	u.tv.SetCurrentIndex(i)
	u.selID = u.rows[i].ID
	u.updateDetails()
	u.updateButtons()
}

// onSelect follows the table selection.
func (u *ui) onSelect() {
	i := u.tv.CurrentIndex()
	if idx := u.tv.SelectedIndexes(); len(idx) > 0 {
		i = idx[0]
	}
	// A list view can report no current item while one is selected; keep what
	// clickRow already picked instead of clearing the panel.
	if i < 0 || i >= len(u.rows) {
		return
	}
	u.selID = u.rows[i].ID
	u.updateDetails()
	u.updateButtons()
}

// selected returns the view of the selected download.
func (u *ui) selected() (View, bool) {
	for _, v := range u.items {
		if v.ID == u.selID {
			return v, true
		}
	}
	return View{}, false
}

func (u *ui) updateDetails() {
	v, ok := u.selected()
	if !ok {
		u.dName.SetText(u.t("noSel"))
		u.dInfo.SetText("")
		u.bar.SetValue(0)
		u.partsSegs, u.partsSize, u.partsState = nil, 0, ""
		if u.parts != nil {
			u.parts.Invalidate()
		}
		return
	}
	name := v.Name
	if name == "" {
		name = v.URL
	}
	u.dName.SetText(name)
	pct := v.Progress
	if v.Size <= 0 && v.State == "done" {
		pct = 100
	}
	info := fmt.Sprintf("%s / %s  ·  %.1f%%", FmtBytes(v.Received), FmtBytes(v.Size), pct)
	if v.Size <= 0 {
		info = fmt.Sprintf("%s  ·  %.1f%%", FmtBytes(v.Received), pct)
	}
	if v.State == "downloading" {
		info += fmt.Sprintf("  ·  %s/s  ·  %s %s", FmtBytes(int64(v.Speed)), u.t("eta"), FmtTime(v.ETA))
	}
	if v.Err != "" {
		info += "  ·  " + v.Err
	}
	if v.Note != "" {
		info += "  ·  " + v.Note
	}
	u.dInfo.SetText(info)
	val := int(pct * 10)
	if val < 0 {
		val = 0
	}
	if val > 1000 {
		val = 1000
	}
	u.bar.SetValue(val)
	u.partsSegs, u.partsSize, u.partsState = v.Segs, v.Size, v.State
	if u.parts != nil {
		u.parts.Invalidate()
	}
}

func (u *ui) updateButtons() {
	v, ok := u.selected()
	a := Actions{}
	if ok {
		a = ActionsFor(v.State)
	}
	set := func(b *walk.PushButton, on bool) {
		if b != nil {
			b.SetEnabled(on)
		}
	}
	set(u.btnPause, a.Pause)
	set(u.btnResume, a.Resume)
	set(u.btnOpen, a.Open)
	set(u.btnFolder, a.Folder)
	set(u.btnWin, a.Window)
	set(u.btnEdit, a.Edit)
	set(u.btnRemove, a.Remove)
	set(u.btnDel, a.Delete)
	if u.btnPause != nil && ok {
		u.btnPause.SetText(u.t("pause"))
	}
	if u.btnResume != nil && ok {
		if v.State == "error" {
			u.btnResume.SetText(u.t("retry"))
		} else {
			u.btnResume.SetText(u.t("resume"))
		}
	}
}

// itemAction runs a per-download action on the selected item.
func (u *ui) itemAction(kind string) {
	id := u.selID
	if id == "" {
		return
	}
	switch kind {
	case "pause":
		u.m.Pause(id)
	case "resume":
		u.m.Resume(id)
	case "remove":
		if walk.MsgBox(u.mw, "AdhamGet", u.t("confirmRemove"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
			return
		}
		u.m.Remove(id, false)
	case "delete":
		if walk.MsgBox(u.mw, "AdhamGet", u.t("confirmDel"), walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
			return
		}
		u.m.Remove(id, true)
	case "open":
		if v, ok := u.selected(); ok && v.State == "done" {
			openFile(v.Dir + string(os.PathSeparator) + v.Name)
		}
	case "folder":
		if v, ok := u.selected(); ok {
			openFolder(v.Dir, v.Dir+string(os.PathSeparator)+v.Name)
		}
	case "window":
		u.openDownloadWindow(id)
	}
	u.refresh()
}

func (u *ui) forAll(pause bool) {
	for _, v := range u.items {
		if pause {
			u.m.Pause(v.ID)
		} else {
			u.m.Resume(v.ID)
		}
	}
	u.refresh()
}

func (u *ui) clearDone() {
	for _, v := range u.items {
		if v.State == "done" {
			u.m.Remove(v.ID, false)
		}
	}
	u.refresh()
}

// ---------------------------------------------------------------- language

func (u *ui) toggleLang() {
	if u.lang == "ar" {
		u.lang = "en"
	} else {
		u.lang = "ar"
	}
	s := u.m.Settings()
	s.Lang = u.lang
	u.m.SetSettings(s)
	u.applyLang()
}

// applyLang re-labels the open window in the current language.
func (u *ui) applyLang() {
	rtl := u.lang == "ar"
	u.mw.SetRightToLeftLayout(rtl)
	set := func(b *walk.PushButton, key string) {
		if b != nil {
			b.SetText(u.t(key))
		}
	}
	set(u.btnAdd, "add")
	set(u.btnPauseAll, "pauseAll")
	set(u.btnResumeAll, "resumeAll")
	set(u.btnClear, "clearDone")
	set(u.btnSettings, "settings")
	set(u.btnLang, "langName")
	set(u.btnPause, "pause")
	set(u.btnResume, "resume")
	set(u.btnOpen, "open")
	set(u.btnFolder, "folderBtn")
	set(u.btnWin, "win")
	set(u.btnEdit, "edit")
	set(u.btnRemove, "remove")
	set(u.btnDel, "del")
	if u.empty != nil {
		u.empty.SetText(u.t("empty"))
	}
	if u.group != nil {
		u.group.SetTitle(u.t("details"))
	}
	keys := []string{"name", "size", "progress", "speed", "eta", "status"}
	if u.lang == "ar" {
		for i, j := 0, len(keys)-1; i < j; i, j = i+1, j-1 {
			keys[i], keys[j] = keys[j], keys[i]
		}
	}
	if cols := u.tv.Columns(); cols != nil {
		for i, k := range keys {
			if c := cols.At(i); c != nil {
				c.SetTitle(u.t(k))
			}
		}
	}
	u.refresh()
}

// ---------------------------------------------------------------- dialogs

func (u *ui) aboutDialog() {
	walk.MsgBox(u.mw, u.t("about"), fmt.Sprintf(u.t("aboutText"), Version), walk.MsgBoxIconInformation|walk.MsgBoxOK)
}

func (u *ui) addDialog() {
	var dlg *walk.Dialog
	var urls *walk.TextEdit
	var conns *walk.NumberEdit
	var vbox *walk.Composite
	var vtitle *walk.Label
	var vq *walk.ComboBox
	var vo *walk.ComboBox
	var vnote *walk.Label
	var btnStart, btnFind, btnGo, btnCancel *walk.PushButton

	var info *VideoInfo
	var others []*VideoInfo

	s := u.m.Settings()

	closeDlg := func() { dlg.Close(walk.DlgCmdOK) }

	fill := func() {
		if info == nil {
			return
		}
		labels := make([]string, 0, len(info.Options))
		for _, o := range info.Options {
			l := o.Label
			if o.Size > 0 {
				l += " · " + FmtBytes(o.Size)
			}
			labels = append(labels, l)
		}
		vq.SetModel(labels)
		if len(labels) > 0 {
			vq.SetCurrentIndex(0)
		}
		all := append([]*VideoInfo{info}, others...)
		titles := make([]string, 0, len(all))
		for _, o := range all {
			t := o.Title
			if o.Duration > 0 {
				t += " (" + FmtTime(int64(o.Duration)) + ")"
			}
			titles = append(titles, t)
		}
		vo.SetModel(titles)
		if len(titles) > 0 {
			vo.SetCurrentIndex(0)
		}
		note := ""
		if info.AdsSkipped > 0 {
			note = u.t("vAds") + strconv.Itoa(info.AdsSkipped)
		}
		if info.MaybeAd {
			if note != "" {
				note += " · "
			}
			note += u.t("vMaybeAd")
		}
		if !info.FFmpeg {
			if note != "" {
				note += " · "
			}
			note += u.t("vNoFF")
		}
		vnote.SetText(note)
		vtitle.SetText(info.Title)
		vbox.SetVisible(true)
		btnStart.SetVisible(false)
		btnGo.SetVisible(true)
		dlg.SetSize(walk.Size{Width: 560, Height: 430})
	}

	build := d.Dialog{
		AssignTo:      &dlg,
		Title:         u.t("add"),
		FixedSize:     true,
		DoubleBuffering: false,
		MinSize:       d.Size{Width: 560, Height: 300},
		Layout:        d.VBox{Margins: d.Margins{Left: 12, Top: 10, Right: 12, Bottom: 10}},
		DefaultButton: &btnStart,
		CancelButton:  &btnCancel,
		Children: []d.Widget{
			d.Label{Text: u.t("addHelp")},
			d.TextEdit{AssignTo: &urls, VScroll: true, MinSize: d.Size{Width: 520, Height: 110}},
			d.Composite{
				Layout: d.HBox{MarginsZero: true, Spacing: 8},
				Children: []d.Widget{
					d.Label{Text: u.t("conns")},
					d.NumberEdit{AssignTo: &conns, MinValue: 1, MaxValue: 32, Value: float64(s.Connections), Decimals: 0, MinSize: d.Size{Width: 70}},
					d.HSpacer{},
					d.PushButton{AssignTo: &btnFind, Text: u.t("vFind"), OnClicked: func() {
						list := strings.Fields(urls.Text())
						if len(list) == 0 {
							return
						}
						btnFind.SetEnabled(false)
						vnote.SetText(u.t("vWait"))
						vbox.SetVisible(true)
						vtitle.SetText("")
						go func(link string) {
							vi, err := u.m.Probe(context.Background(), link, "")
							u.mw.Synchronize(func() {
								btnFind.SetEnabled(true)
								if err != nil {
									vbox.SetVisible(false)
									vnote.SetText("")
									walk.MsgBox(dlg, u.t("errorTitle"), err.Error(), walk.MsgBoxIconError|walk.MsgBoxOK)
									return
								}
								info = vi
								others = vi.Others
								fill()
							})
						}(list[0])
					}},
					d.PushButton{AssignTo: &btnStart, Text: u.t("start"), OnClicked: func() {
						list := strings.Fields(urls.Text())
						if len(list) == 0 {
							return
						}
						n := int(conns.Value())
						for _, link := range list {
							if _, err := u.m.Add(link, "", n); err != nil {
								walk.MsgBox(dlg, u.t("errorTitle"), err.Error(), walk.MsgBoxIconError|walk.MsgBoxOK)
								continue
							}
						}
						dlg.Close(walk.DlgCmdOK)
						u.refresh()
					}},
					d.PushButton{AssignTo: &btnCancel, Text: u.t("cancel"), OnClicked: closeDlg},
				},
			},
			d.Composite{
				AssignTo: &vbox,
				Visible:  false,
				Layout:   d.VBox{Margins: d.Margins{Top: 4, Bottom: 4}, Spacing: 4},
				Children: []d.Widget{
					d.Label{AssignTo: &vtitle, Font: d.Font{Family: "Segoe UI", PointSize: 10, Bold: true}},
					d.Composite{
						Layout: d.HBox{MarginsZero: true, Spacing: 6},
						Children: []d.Widget{
							d.Label{Text: u.t("vQuality")},
							d.ComboBox{AssignTo: &vq, MinSize: d.Size{Width: 260}},
						},
					},
					d.Composite{
						Layout: d.HBox{MarginsZero: true, Spacing: 6},
						Children: []d.Widget{
							d.Label{Text: u.t("vOther")},
							d.ComboBox{AssignTo: &vo, MinSize: d.Size{Width: 260}},
						},
					},
					d.Label{AssignTo: &vnote, TextColor: walk.RGB(140, 100, 40)},
					d.PushButton{AssignTo: &btnGo, Text: u.t("vGo"), Visible: false, OnClicked: func() {
						if info == nil {
							return
						}
						all := append([]*VideoInfo{info}, others...)
						pick := vo.CurrentIndex()
						if pick < 0 || pick >= len(all) {
							pick = 0
						}
						cur := all[pick]
						q := vq.CurrentIndex()
						opt := ""
						var size int64
						if q >= 0 && q < len(cur.Options) {
							opt = cur.Options[q].ID
							size = cur.Options[q].Size
						}
						if _, err := u.m.AddVideo(cur.PageURL, "", opt, cur.Title, size, cur.Entry); err != nil {
							walk.MsgBox(dlg, u.t("errorTitle"), err.Error(), walk.MsgBoxIconError|walk.MsgBoxOK)
							return
						}
						dlg.Close(walk.DlgCmdOK)
						u.refresh()
					}},
				},
			},
		},
	}
	if err := build.Create(nil); err != nil {
		logWarn("add dialog: %v", err)
		return
	}
	if txt, err := walk.Clipboard().Text(); err == nil {
		if s := strings.TrimSpace(txt); strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
			urls.SetText(s)
		}
	}
	dlg.Show()
}

func (u *ui) settingsDialog() {
	var dlg *walk.Dialog
	var dir *walk.LineEdit
	var conns, maxc *walk.NumberEdit
	var popup *walk.CheckBox
	var cookies *walk.ComboBox
	var btnSave, btnBrowse, btnCancel *walk.PushButton

	s := u.m.Settings()
	cookieOpts := []string{u.t("cookiesNone"), "chrome", "edge", "firefox", "brave"}
	cur := 0
	for i, o := range cookieOpts[1:] {
		if o == s.CookiesBrowser {
			cur = i + 1
		}
	}

	build := d.Dialog{
		AssignTo:      &dlg,
		Title:         u.t("settings"),
		FixedSize:     true,
		DoubleBuffering: false,
		MinSize:       d.Size{Width: 560, Height: 260},
		Layout:        d.VBox{Margins: d.Margins{Left: 12, Top: 10, Right: 12, Bottom: 10}},
		DefaultButton: &btnSave,
		CancelButton:  &btnCancel,
		Children: []d.Widget{
			d.Composite{
				Layout: d.HBox{MarginsZero: true, Spacing: 6},
				Children: []d.Widget{
					d.Label{Text: u.t("folder"), MinSize: d.Size{Width: 110}},
					d.LineEdit{AssignTo: &dir, Text: s.Dir, MinSize: d.Size{Width: 320}},
					d.PushButton{AssignTo: &btnBrowse, Text: u.t("browse"), OnClicked: func() {
						fd := walk.FileDialog{Title: u.t("selectFolder"), FilePath: dir.Text()}
						if ok, err := fd.ShowBrowseFolder(dlg); err == nil && ok {
							dir.SetText(fd.FilePath)
						}
					}},
				},
			},
			d.Composite{
				Layout: d.HBox{MarginsZero: true, Spacing: 6},
				Children: []d.Widget{
					d.Label{Text: u.t("conns"), MinSize: d.Size{Width: 110}},
					d.NumberEdit{AssignTo: &conns, MinValue: 1, MaxValue: 32, Decimals: 0, Value: float64(s.Connections)},
					d.HSpacer{},
					d.Label{Text: u.t("maxc")},
					d.NumberEdit{AssignTo: &maxc, MinValue: 1, MaxValue: 10, Decimals: 0, Value: float64(s.MaxConcurrent)},
				},
			},
			d.Composite{
				Layout: d.HBox{MarginsZero: true, Spacing: 6},
				Children: []d.Widget{
					d.Label{Text: u.t("cookies"), MinSize: d.Size{Width: 110}},
					d.ComboBox{AssignTo: &cookies, Model: cookieOpts, CurrentIndex: cur, MinSize: d.Size{Width: 200}},
				},
			},
			d.CheckBox{AssignTo: &popup, Text: u.t("popup"), Checked: s.Popup != "off"},
			d.Composite{
				Layout: d.HBox{MarginsZero: true, Spacing: 6},
				Children: []d.Widget{
					d.HSpacer{},
					d.PushButton{AssignTo: &btnSave, Text: u.t("save"), OnClicked: func() {
						ns := u.m.Settings()
						ns.Dir = strings.TrimSpace(dir.Text())
						ns.Connections = int(conns.Value())
						ns.MaxConcurrent = int(maxc.Value())
						ns.Lang = u.lang
						if popup.Checked() {
							ns.Popup = "on"
						} else {
							ns.Popup = "off"
						}
						if i := cookies.CurrentIndex(); i > 0 {
							ns.CookiesBrowser = cookieOpts[i]
						} else {
							ns.CookiesBrowser = "none"
						}
						u.m.SetSettings(ns)
						dlg.Close(walk.DlgCmdOK)
						u.refresh()
					}},
					d.PushButton{AssignTo: &btnCancel, Text: u.t("cancel"), OnClicked: func() { dlg.Close(walk.DlgCmdOK) }},
				},
			},
		},
	}
	if err := build.Create(nil); err != nil {
		logWarn("settings dialog: %v", err)
		return
	}
	dlg.Show()
}

func (u *ui) editDialog() {
	v, ok := u.selected()
	if !ok {
		return
	}
	var dlg *walk.Dialog
	var txt *walk.TextEdit
	var btnSave, btnCancel *walk.PushButton
	build := d.Dialog{
		AssignTo:      &dlg,
		Title:         u.t("edit"),
		FixedSize:     true,
		DoubleBuffering: false,
		MinSize:       d.Size{Width: 560, Height: 220},
		Layout:        d.VBox{Margins: d.Margins{Left: 12, Top: 10, Right: 12, Bottom: 10}},
		DefaultButton: &btnSave,
		CancelButton:  &btnCancel,
		Children: []d.Widget{
			d.Label{Text: u.t("editHelp")},
			d.TextEdit{AssignTo: &txt, Text: v.URL, VScroll: true, MinSize: d.Size{Width: 520, Height: 90}},
			d.Composite{
				Layout: d.HBox{MarginsZero: true, Spacing: 6},
				Children: []d.Widget{
					d.HSpacer{},
					d.PushButton{AssignTo: &btnSave, Text: u.t("save"), OnClicked: func() {
						if err := u.m.UpdateURL(v.ID, strings.TrimSpace(txt.Text()), ""); err != nil {
							walk.MsgBox(dlg, u.t("errorTitle"), err.Error(), walk.MsgBoxIconError|walk.MsgBoxOK)
							return
						}
						dlg.Close(walk.DlgCmdOK)
						u.refresh()
					}},
					d.PushButton{AssignTo: &btnCancel, Text: u.t("cancel"), OnClicked: func() { dlg.Close(walk.DlgCmdOK) }},
				},
			},
		},
	}
	if err := build.Create(nil); err != nil {
		logWarn("edit dialog: %v", err)
		return
	}
	dlg.Show()
}

// ---------------------------------------------------------------- download window

// dlWin is the small window for one download (the old dl.html).
type dlWin struct {
	ui *ui
	id string

	dlg                                        *walk.Dialog
	name, status, size, rec, spd, eta, res     *walk.Label
	bar                                        *walk.ProgressBar
	pct                                        *walk.Label
	parts                                      *walk.CustomWidget
	conns                                      *walk.TableView
	cmodel                                     *connModel
	btnPause, btnOpen, btnFolder, btnHide      *walk.PushButton
	details                                    *walk.Composite
	segs                                       []Seg
	sizeB                                      int64
	state                                      string
	hidden                                     bool
}

func (u *ui) openDownloadWindow(id string) {
	u.mu.Lock()
	if w, ok := u.wins[id]; ok {
		u.mu.Unlock()
		w.dlg.Show()
		w.dlg.SetFocus()
		return
	}
	u.mu.Unlock()

	w := &dlWin{ui: u, id: id, cmodel: &connModel{}}
	build := d.Dialog{
		AssignTo:  &w.dlg,
		Title:     "AdhamGet",
		Icon:      appIcon,
		Size:      d.Size{Width: 560, Height: 600},
		MinSize:   d.Size{Width: 480, Height: 340},
		Layout:    d.VBox{Margins: d.Margins{Left: 12, Top: 10, Right: 12, Bottom: 10}},
		RightToLeftLayout:  u.lang == "ar",
		RightToLeftReading: u.lang == "ar",
		Children: []d.Widget{
			d.Label{AssignTo: &w.name, Font: d.Font{Family: "Segoe UI", PointSize: 12, Bold: true}, Text: "…"},
			d.Composite{
				Layout: d.Grid{Columns: 2},
				Children: []d.Widget{
					d.Label{Text: u.t("status")}, d.Label{AssignTo: &w.status},
					d.Label{Text: u.t("size")}, d.Label{AssignTo: &w.size},
					d.Label{Text: u.t("downloaded")}, d.Label{AssignTo: &w.rec},
					d.Label{Text: u.t("speed")}, d.Label{AssignTo: &w.spd},
					d.Label{Text: u.t("eta")}, d.Label{AssignTo: &w.eta},
					d.Label{Text: u.t("resumable")}, d.Label{AssignTo: &w.res},
				},
			},
			d.ProgressBar{AssignTo: &w.bar, MaxValue: 1000, MinSize: d.Size{Height: 18}},
			d.Label{AssignTo: &w.pct, Text: "", Alignment: d.AlignHCenterVCenter, Font: d.Font{Family: "Segoe UI", PointSize: 11, Bold: true}},
			d.Composite{
				AssignTo: &w.details,
				Layout:   d.VBox{Margins: d.Margins{Top: 2, Bottom: 2}, Spacing: 4},
				Children: []d.Widget{
					d.Label{Text: u.t("segmap")},
					d.CustomWidget{
						AssignTo: &w.parts,
						MinSize:  d.Size{Height: 22},
						Paint: func(canvas *walk.Canvas, update walk.Rectangle) error {
							return paintParts(canvas, canvas.BoundsPixels(), w.segs, w.sizeB, w.state)
						},
					},
					d.TableView{
						AssignTo:            &w.conns,
						Model:               w.cmodel,
						StretchFactor:       1,
						AlternatingRowBG:    true,
						ColumnsOrderable:    false,
						Columns: []d.TableViewColumn{
							{Title: "#", Width: 40},
							{Title: u.t("downloaded"), Width: 120},
							{Title: u.t("info"), Width: 220},
						},
					},
				},
			},
			d.Composite{
				Layout: d.HBox{MarginsZero: true, Spacing: 6},
				Children: []d.Widget{
					d.PushButton{AssignTo: &w.btnPause, Text: u.t("pause"), OnClicked: func() { w.togglePause() }},
					d.PushButton{AssignTo: &w.btnOpen, Text: u.t("open"), Visible: false, OnClicked: func() {
						if v, ok := w.view(); ok {
							openFile(v.Dir + string(os.PathSeparator) + v.Name)
						}
					}},
					d.PushButton{AssignTo: &w.btnFolder, Text: u.t("folderBtn"), OnClicked: func() {
						if v, ok := w.view(); ok {
							openFolder(v.Dir, v.Dir+string(os.PathSeparator)+v.Name)
						}
					}},
					d.HSpacer{},
					d.PushButton{AssignTo: &w.btnHide, Text: u.t("hide"), OnClicked: func() {
						w.hidden = !w.hidden
						w.details.SetVisible(!w.hidden)
						if w.hidden {
							w.btnHide.SetText(u.t("show"))
						} else {
							w.btnHide.SetText(u.t("hide"))
						}
					}},
					d.PushButton{Text: u.t("close"), OnClicked: func() {
						if v, ok := w.view(); ok && v.State != "done" {
							u.m.Pause(v.ID)
						}
						w.dlg.Close(walk.DlgCmdOK)
					}},
				},
			},
		},
	}
	if err := build.Create(nil); err != nil {
		logWarn("download window: %v", err)
		return
	}
	u.mu.Lock()
	u.wins[id] = w
	u.mu.Unlock()
	w.dlg.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		u.mu.Lock()
		delete(u.wins, id)
		u.mu.Unlock()
	})
	w.dlg.Show()
	w.dlg.SetSize(walk.Size{Width: 620, Height: 620})
	w.dlg.Invalidate()
	if h := w.dlg.Handle(); h != 0 {
		win.SetForegroundWindow(win.HWND(h))
	}
	w.dlg.SetFocus()
	w.refresh()
}

func (w *dlWin) view() (View, bool) {
	for _, v := range w.ui.items {
		if v.ID == w.id {
			return v, true
		}
	}
	if d := w.ui.m.Get(w.id); d != nil {
		return d.View(), true
	}
	return View{}, false
}

func (w *dlWin) togglePause() {
	v, ok := w.view()
	if !ok {
		return
	}
	if v.State == "paused" || v.State == "error" {
		w.ui.m.Resume(v.ID)
	} else {
		w.ui.m.Pause(v.ID)
	}
	w.refresh()
}

func (w *dlWin) refresh() {
	v, ok := w.view()
	if !ok {
		w.status.SetText(w.ui.t("notfound"))
		w.btnPause.SetVisible(false)
		return
	}
	name := v.Name
	if name == "" {
		name = v.URL
	}
	w.dlg.SetTitle(name)
	w.name.SetText(name)
	st := w.ui.t(v.State)
	if v.Err != "" {
		st += ": " + v.Err
	}
	if v.Note != "" {
		st += " — " + v.Note
	}
	w.status.SetText(st)
	w.size.SetText(FmtBytes(v.Size))
	if v.Size <= 0 {
		w.size.SetText(w.ui.t("unknown"))
	}
	pct := v.Progress
	if v.Size <= 0 && v.State == "done" {
		pct = 100
	}
	w.rec.SetText(fmt.Sprintf("%s (%.2f%%)", FmtBytes(v.Received), pct))
	if v.State == "downloading" {
		w.spd.SetText(FmtBytes(int64(v.Speed)) + "/s")
		w.eta.SetText(FmtTime(v.ETA))
	} else {
		w.spd.SetText("-")
		w.eta.SetText("-")
	}
	if v.Ranges {
		w.res.SetText(w.ui.t("yes"))
	} else {
		w.res.SetText(w.ui.t("no"))
	}
	val := int(pct * 10)
	if val < 0 {
		val = 0
	}
	if val > 1000 {
		val = 1000
	}
	w.bar.SetValue(val)
	w.pct.SetText(fmt.Sprintf("%.1f%%", pct))

	done := v.State == "done"
	w.btnPause.SetVisible(!done)
	w.btnOpen.SetVisible(done)
	if v.State == "paused" || v.State == "error" {
		w.btnPause.SetText(w.ui.t("resume"))
	} else {
		w.btnPause.SetText(w.ui.t("pause"))
	}

	w.segs, w.sizeB, w.state = v.Segs, v.Size, v.State
	if w.parts != nil {
		w.parts.Invalidate()
	}

	rows := make([]connRow, 0, len(v.Segs))
	for i, s := range v.Segs {
		rows = append(rows, connRow{N: i + 1, Done: FmtBytes(s.Done), Info: ConnInfo(s, v.State, w.ui.lang)})
	}
	w.cmodel.rows = rows
	w.cmodel.PublishRowsReset()
}

// fitImage scales an image to fit inside w x h, keeping its proportions.
func fitImage(src image.Image, w, h int) image.Image {
	if src == nil || w <= 0 || h <= 0 {
		return src
	}
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return src
	}
	nw, nh := w, w*sh/sw
	if nh > h {
		nh, nw = h, h*sw/sh
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	return scaleImage(src, nw, nh)
}

// scaleImage resizes an image with a box filter, so the logo stays smooth
// when it is drawn small.
func scaleImage(src image.Image, w, h int) image.Image {
	if w <= 0 || h <= 0 || src == nil {
		return src
	}
	sb := src.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		y0 := sb.Min.Y + y*sb.Dy()/h
		y1 := sb.Min.Y + (y+1)*sb.Dy()/h
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < w; x++ {
			x0 := sb.Min.X + x*sb.Dx()/w
			x1 := sb.Min.X + (x+1)*sb.Dx()/w
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, b, a, n uint32
			for sy := y0; sy < y1; sy++ {
				for sx := x0; sx < x1; sx++ {
					cr, cg, cb, ca := src.At(sx, sy).RGBA()
					r += cr
					g += cg
					b += cb
					a += ca
					n++
				}
			}
			if n == 0 {
				continue
			}
			dst.Set(x, y, color.RGBA64{R: uint16(r / n), G: uint16(g / n), B: uint16(b / n), A: uint16(a / n)})
		}
	}
	return dst
}

// ---------------------------------------------------------------- painting

// paintParts draws the file's parts: one block per connection, filled by progress.
func paintParts(canvas *walk.Canvas, b walk.Rectangle, segs []Seg, size int64, state string) error {
	if b.Width <= 0 || b.Height <= 0 {
		return nil
	}
	bg, err := walk.NewSolidColorBrush(walk.RGB(228, 232, 236))
	if err != nil {
		return err
	}
	defer bg.Dispose()
	if err := canvas.FillRectanglePixels(bg, b); err != nil {
		return err
	}
	if len(segs) == 0 {
		return nil
	}
	col := walk.RGB(47, 155, 255)
	switch state {
	case "done":
		col = walk.RGB(46, 160, 67)
	case "error":
		col = walk.RGB(200, 60, 60)
	case "paused":
		col = walk.RGB(150, 160, 170)
	}
	fg, err := walk.NewSolidColorBrush(col)
	if err != nil {
		return err
	}
	defer fg.Dispose()

	if size <= 0 {
		// Unknown total size: one equal block per connection, filled by its own share.
		w := b.Width / len(segs)
		if w < 1 {
			w = 1
		}
		for i, s := range segs {
			x := b.X + i*w
			length := s.End - s.Start + 1
			if length > 0 && s.Done > 0 {
				fw := int(float64(w) * float64(s.Done) / float64(length))
				if fw > w {
					fw = w
				}
				canvas.FillRectanglePixels(fg, walk.Rectangle{X: x, Y: b.Y, Width: fw, Height: b.Height})
			}
		}
		return nil
	}

	x := b.X
	for _, s := range segs {
		length := s.End - s.Start + 1
		w := int(float64(b.Width) * float64(length) / float64(size))
		if w < 1 {
			w = 1
		}
		fw := 0
		if length > 0 {
			fw = int(float64(w) * float64(s.Done) / float64(length))
		}
		if fw > w {
			fw = w
		}
		if fw > 0 {
			if err := canvas.FillRectanglePixels(fg, walk.Rectangle{X: x, Y: b.Y, Width: fw, Height: b.Height}); err != nil {
				return err
			}
		}
		x += w
	}
	return nil
}
