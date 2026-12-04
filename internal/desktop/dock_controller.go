package desktop

import (
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"gesktop/internal/appwin"
	"gesktop/internal/dock"
	desktopui "gesktop/internal/ui"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// DockController 驱动底部 Dock：轮询运行中的应用、维护图标缓存、
// 处理点击与右键菜单，并把排序与常驻写回 dock.json。
// 除轮询 goroutine 外，所有状态只在主线程读写。
type DockController struct {
	win     *mygo.Window
	view    *desktopui.DockView
	dataDir string
	// genie 播窗口吸入动画；nil 时退回普通的窗口切换。
	genie *GenieOverlay

	mon       Monitor
	cfg       dock.Config
	apps      []appwin.App
	trashFull bool
	icons     map[string]*ui.Bitmap
	// iconTries 记录取图标失败的应用与次数，用于退避重试；
	// 应用图标可能晚于窗口出现，不能一次失败就永久放弃。
	iconTries map[string]iconAttempt
	// shots 缓存最小化前的窗口快照，恢复动画要拿它倒放；
	// 窗口最小化后拿不到画面，只能在最小化那一刻存下来。
	shots     map[uintptr]genieShot
	shotOrder []uintptr
	width     float32
	sig       string
	shown     bool

	cfgEnabled   atomic.Bool
	policyHidden atomic.Bool
	scanning     atomic.Bool
	stopped      atomic.Bool

	stopCh chan struct{}
	wakeCh chan struct{}
}

// genieShot 是一次最小化前留下的窗口画面与它的屏幕矩形。
type genieShot struct {
	bitmap *ui.Bitmap
	rect   Rect
}

// iconAttempt 是一次失败的图标读取：时间和累计次数决定下次何时再试。
type iconAttempt struct {
	last time.Time
	n    int
}

// NewDockController 创建 Dock 控制器。窗口由调用方创建并保持隐藏，
// Start 负责按配置决定是否显示。
func NewDockController(win *mygo.Window, view *desktopui.DockView, mon Monitor, dataDir string, cfg dock.Config) *DockController {
	d := &DockController{
		win:       win,
		view:      view,
		dataDir:   dataDir,
		genie:     NewGenieOverlay(win),
		mon:       mon,
		cfg:       dock.Normalize(cfg),
		icons:     map[string]*ui.Bitmap{},
		iconTries: map[string]iconAttempt{},
		shots:     map[uintptr]genieShot{},
		shotOrder: make([]uintptr, 0, genieShotLimit),
		stopCh:    make(chan struct{}),
		wakeCh:    make(chan struct{}, 1),
	}
	d.cfgEnabled.Store(d.cfg.Enabled)

	view.ScreenW = mon.ScreenWidthDIP()
	view.ScreenH = mon.ScreenHeightDIP()
	view.OnActivate = d.activate
	view.OnContextMenu = d.contextMenu
	view.OnOpenTrash = d.openTrash
	view.OnMove = d.move
	view.OnCross = d.cross
	return d
}

// Start 启动轮询并按配置显示 Dock。
func (d *DockController) Start() {
	if d == nil || d.stopped.Load() {
		return
	}
	d.syncVisibility()
	go d.loop()
}

// Stop 停止轮询；退出时调用，可重复。
func (d *DockController) Stop() {
	if d == nil || d.stopped.Swap(true) {
		return
	}
	close(d.stopCh)
	if d.genie != nil {
		d.genie.Stop()
	}
}

// Enabled 报告配置里的 Dock 开关，供主菜单勾选状态使用。
func (d *DockController) Enabled() bool { return d != nil && d.cfgEnabled.Load() }

// SetEnabled 切换 Dock 开关并持久化；在主线程调用。
func (d *DockController) SetEnabled(v bool) {
	if d == nil {
		return
	}
	d.cfgEnabled.Store(v)
	if d.cfg.Enabled != v {
		d.cfg.Enabled = v
		d.save()
	}
	d.syncVisibility()
}

// SetHidden 由全屏策略调用：任意全屏策略下隐藏，退出全屏恢复。
func (d *DockController) SetHidden(v bool) {
	if d == nil {
		return
	}
	if d.policyHidden.Swap(v) == v {
		return
	}
	d.syncVisibility()
}

// SetMonitor 在显示器或 DPI 变化后更新位置与图标尺寸。
func (d *DockController) SetMonitor(mon Monitor) {
	if d == nil {
		return
	}
	d.mon = mon
	// 图标位图是按旧缩放取的，换缩放后重新取一次。
	clear(d.icons)
	clear(d.iconTries)
	d.view.ScreenW = mon.ScreenWidthDIP()
	d.view.ScreenH = mon.ScreenHeightDIP()
	if d.shown {
		d.place()
	}
	d.win.Invalidate()
}

// Refresh 请求尽快重新枚举一次窗口；隐藏期间调用只记录，恢复显示时刷新。
func (d *DockController) Refresh() {
	if d == nil || d.stopped.Load() {
		return
	}
	select {
	case d.wakeCh <- struct{}{}:
	default:
	}
}

// loop 枚举运行中的应用并交给主线程更新视图。隐藏时跳过枚举，
// 恢复显示由 syncVisibility 唤醒一次立即刷新。
func (d *DockController) loop() {
	ticker := time.NewTicker(600 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-d.stopCh:
			return
		case <-ticker.C:
		case <-d.wakeCh:
		}
		if !d.scanning.Load() || d.stopped.Load() {
			continue
		}
		// 窗口枚举与回收站查询都是只读 Win32 调用，可以在后台线程做。
		apps := appwin.Apps()
		trash := appwin.RecycleBinItems() > 0
		mygo.RunOnMain(func() {
			if d.stopped.Load() {
				return
			}
			d.apply(apps, trash)
		})
	}
}

// syncVisibility 统一「配置开关」与「全屏策略」两个隐藏来源。
func (d *DockController) syncVisibility() {
	want := d.cfgEnabled.Load() && !d.policyHidden.Load()
	d.scanning.Store(want)
	if want == d.shown {
		if want {
			d.Refresh()
		}
		return
	}
	d.shown = want
	if want {
		d.place()
		d.win.ShowInactive()
		d.Refresh()
		return
	}
	d.win.Hide()
}

// place 按当前图标数量重新计算宽度并居中到底部。
func (d *DockController) place() {
	width := dock.WindowWidth(len(d.view.Pinned), len(d.view.Running))
	d.width = width
	d.view.OriginX, d.view.OriginY = DockOrigin(d.mon, width)
	PlaceDock(d.win, d.mon, width)
}

// apply 把枚举结果铺到视图上；只在内容真的变化时重绘与改窗口尺寸。
// 在主线程调用。
func (d *DockController) apply(apps []appwin.App, trashFull bool) {
	d.apps = apps
	d.trashFull = trashFull

	byID := make(map[string]appwin.App, len(apps))
	for _, a := range apps {
		byID[a.ID] = a
	}
	pinnedIDs := make(map[string]bool, len(d.cfg.Pinned))
	for _, p := range d.cfg.Pinned {
		pinnedIDs[p.ID()] = true
	}

	// 运行顺序：先按已保存的顺序，新出现的应用按 z 序追加在后面。
	order := make([]string, 0, len(apps))
	seen := make(map[string]bool, len(apps))
	for _, id := range d.cfg.Order {
		if _, ok := byID[id]; ok && !pinnedIDs[id] && !seen[id] {
			order = append(order, id)
			seen[id] = true
		}
	}
	for _, a := range apps {
		if !pinnedIDs[a.ID] && !seen[a.ID] {
			order = append(order, a.ID)
			seen[a.ID] = true
		}
	}
	if d.cfg.SetRunningOrder(order) {
		d.save()
	}

	pinned := make([]desktopui.DockItem, 0, len(d.cfg.Pinned))
	for _, p := range d.cfg.Pinned {
		id := p.ID()
		app, running := byID[id]
		name := strings.TrimSpace(p.Name)
		if name == "" {
			name = appwin.DisplayName(p.Path, p.AUMID)
		}
		item := desktopui.DockItem{
			ID:      id,
			Name:    name,
			Path:    p.Path,
			AUMID:   p.AUMID,
			Pinned:  true,
			Running: running,
		}
		if running {
			item.Path, item.AUMID = app.Path, app.AUMID
			if name == "" {
				name = appNameOr(app)
			}
			item.Name = name
		}
		item.Icon = d.icon(id, item.Path, item.AUMID)
		pinned = append(pinned, item)
	}

	running := make([]desktopui.DockItem, 0, len(order))
	for _, id := range order {
		app := byID[id]
		name := appwin.DisplayName(app.Path, app.AUMID)
		if name == "" {
			name = appNameOr(app)
		}
		item := desktopui.DockItem{
			ID:      id,
			Name:    name,
			Path:    app.Path,
			AUMID:   app.AUMID,
			Running: true,
		}
		item.Icon = d.icon(id, item.Path, item.AUMID)
		running = append(running, item)
	}

	// 悬停序号是上一帧的位置，条目变少时越界会让放大状态卡住。
	if total := len(pinned) + len(running) + 1; d.view.HoveredIndex() >= total {
		d.view.ClearHover()
	}

	sig := signature(pinned, running, trashFull)
	if sig == d.sig && widthOf(pinned, running) == d.width {
		return
	}
	d.view.Pinned = pinned
	d.view.Running = running
	d.view.TrashFull = trashFull
	d.sig = sig
	if widthOf(pinned, running) != d.width {
		d.place()
	}
	d.win.Invalidate()
}

// signature 记录上一次铺到视图上的内容，用来跳过无变化的重绘。
func signature(pinned, running []desktopui.DockItem, trash bool) string {
	var b strings.Builder
	for _, list := range [][]desktopui.DockItem{pinned, running} {
		for _, it := range list {
			b.WriteString(it.ID)
			if it.Icon != nil {
				b.WriteByte('i')
			}
			if it.Running {
				b.WriteByte('+')
			}
			b.WriteByte('|')
		}
		b.WriteByte(';')
	}
	if trash {
		b.WriteByte('T')
	}
	return b.String()
}

func widthOf(pinned, running []desktopui.DockItem) float32 {
	return dock.WindowWidth(len(pinned), len(running))
}

// icon 取应用图标并缓存；失败后按次数退避重试，图标晚到也能补上。
func (d *DockController) icon(id, path, aumid string) *ui.Bitmap {
	if b, ok := d.icons[id]; ok {
		return b
	}
	if a, ok := d.iconTries[id]; ok {
		wait := 15 * time.Second
		if a.n >= 3 {
			wait = 60 * time.Second
		}
		if time.Since(a.last) < wait {
			return nil
		}
	}
	src := appwin.IconPath(path, aumid)
	if src == "" {
		d.failIcon(id)
		return nil
	}
	scale := float64(d.mon.DPI) / 96
	if scale <= 0 {
		scale = 1
	}
	size := int(float64(dock.IconSizeDIP)*scale + 0.5)
	png, err := mygo.Shell.FileIcon(src, size)
	if err != nil || len(png) == 0 {
		slog.Debug("dock icon", "id", id, "err", err)
		d.failIcon(id)
		return nil
	}
	bmp, err := ui.DecodeBitmap(png)
	if err != nil {
		slog.Debug("decode dock icon", "id", id, "err", err)
		d.failIcon(id)
		return nil
	}
	delete(d.iconTries, id)
	d.icons[id] = bmp
	return bmp
}

// failIcon 记一次失败，下一次按退避时间再试。
func (d *DockController) failIcon(id string) {
	a := d.iconTries[id]
	a.last = time.Now()
	a.n++
	d.iconTries[id] = a
}

// activate 左键：已运行则切换（在最前且未最小化时最小化），否则启动。
// 能拿到窗口快照时用「魔法吸入」代替普通的最小化/恢复。
func (d *DockController) activate(item desktopui.DockItem) {
	app, ok := d.appByID(item.ID)
	if !ok || !app.Running() {
		if err := appwin.Launch(item.Path, item.AUMID); err != nil {
			slog.Warn("dock launch", "id", item.ID, "err", err)
		}
		return
	}
	if d.playGenie(app, item) {
		return
	}
	appwin.Activate(app)
}

// genieShotLimit 是缓存的窗口快照数量上限：快照按窗口矩形算下来每张
// 数 MB，长期运行不能无限攒。
const genieShotLimit = 8

// playGenie 尝试用吸入动画完成这次点击。返回 false 表示条件不齐
// （拿不到快照、图标不在布局里），调用方退回普通的窗口切换。
func (d *DockController) playGenie(app appwin.App, item desktopui.DockItem) bool {
	if d.genie == nil {
		return false
	}
	top, ok := app.Top()
	if !ok || top.Handle == 0 {
		return false
	}
	hwnd := top.Handle
	minimized, foreground := appwin.State(hwnd)

	if minimized {
		// 恢复：最小化后拿不到画面，只能用最小化前存下的快照倒放。
		shot, ok := d.recall(hwnd)
		if !ok {
			return false
		}
		x, y, ok := d.anchorFor(item, shot.rect)
		if !ok {
			return false
		}
		d.genie.Play(GeniePlay{
			Snapshot: shot.bitmap,
			Rect:     shot.rect,
			Scale:    d.scale(),
			AnchorX:  x,
			AnchorY:  y,
			Forward:  false,
			OnDone: func() {
				appwin.WithoutTransitions(hwnd, func() { appwin.Activate(app) })
			},
		})
		return true
	}
	if !foreground {
		// 后台窗口只是置前，没有形变可言。
		return false
	}
	// 吸入：先截快照，再把动画窗盖上去，最后才最小化真窗口——
	// 三步都在同一帧里完成，中间不会露出桌面。
	snap, err := captureWindowSnapshot(hwnd)
	if err != nil || snap == nil {
		slog.Debug("dock genie snapshot", "id", item.ID, "err", err)
		return false
	}
	rect, ok := d.windowRect(hwnd)
	if !ok {
		return false
	}
	x, y, ok := d.anchorFor(item, rect)
	if !ok {
		return false
	}
	scale := d.scale()
	d.remember(hwnd, snap, rect)
	d.genie.Play(GeniePlay{
		Snapshot: snap,
		Rect:     rect,
		Scale:    scale,
		AnchorX:  x,
		AnchorY:  y,
		Forward:  true,
	})
	appwin.WithoutTransitions(hwnd, func() { appwin.MinimizeWindow(hwnd) })
	return true
}

// anchorFor 返回 item 图标中心相对动画窗口左上角的 DIP 坐标。
// 收束点必须夹进窗口（由 Play 负责），否则形变带滑出窗口会让画面提前消失。
func (d *DockController) anchorFor(item desktopui.DockItem, rect Rect) (float32, float32, bool) {
	centers := dock.Layout(len(d.view.Pinned), len(d.view.Running))
	index := slices.IndexFunc(d.view.Pinned, func(it desktopui.DockItem) bool { return it.ID == item.ID })
	if index < 0 {
		base := len(d.view.Pinned)
		if i := slices.IndexFunc(d.view.Running, func(it desktopui.DockItem) bool { return it.ID == item.ID }); i >= 0 {
			index = base + i
		}
	}
	if index < 0 || index >= len(centers) {
		return 0, 0, false
	}
	scale := d.scale()
	// 图标中心的屏幕 DIP 位置，减去动画窗口原点的 DIP 位置。
	// 单显示器下两边用同一个缩放，差值就是窗口内的坐标。
	x := d.view.OriginX + centers[index] - float32(float64(rect.Left)/scale)
	y := d.view.OriginY + dock.WindowHeadroomDIP + dock.HeightDIP/2 -
		float32(float64(rect.Top)/scale)
	return x, y, true
}

// scale 返回物理像素每 DIP 数；Dock 和动画窗都在主屏上，用主屏的缩放。
func (d *DockController) scale() float64 {
	s := float64(d.mon.DPI) / 96
	if s <= 0 {
		return 1
	}
	return s
}

// windowRect 返回窗口的屏幕矩形，单位物理像素。
func (d *DockController) windowRect(hwnd uintptr) (Rect, bool) {
	x, y, w, h, ok := appwin.Bounds(hwnd)
	if !ok {
		return Rect{}, false
	}
	return Rect{Left: x, Top: y, Right: x + w, Bottom: y + h}, true
}

// remember 存下最小化前的快照，超出上限先淘汰最久没用的。
func (d *DockController) remember(hwnd uintptr, snap *ui.Bitmap, rect Rect) {
	if snap == nil {
		return
	}
	if d.shots == nil {
		d.shots = map[uintptr]genieShot{}
	}
	if _, ok := d.shots[hwnd]; !ok {
		d.shotOrder = append(d.shotOrder, hwnd)
	}
	d.shots[hwnd] = genieShot{bitmap: snap, rect: rect}
	for len(d.shotOrder) > genieShotLimit {
		delete(d.shots, d.shotOrder[0])
		d.shotOrder = d.shotOrder[1:]
	}
}

// recall 取出并丢弃快照：一次最小化对应一次恢复。
func (d *DockController) recall(hwnd uintptr) (genieShot, bool) {
	shot, ok := d.shots[hwnd]
	if !ok {
		return genieShot{}, false
	}
	delete(d.shots, hwnd)
	if i := slices.Index(d.shotOrder, hwnd); i >= 0 {
		d.shotOrder = slices.Delete(d.shotOrder, i, i+1)
	}
	return shot, true
}

// contextMenu 右键：弹出原生菜单。Popup 会接管消息循环，
// 因此丢到主线程的下一轮执行，不阻塞当前帧的渲染。
func (d *DockController) contextMenu(item desktopui.DockItem) {
	app, running := d.appByID(item.ID)
	items := make([]*mygo.MenuItem, 0, 5)
	if running {
		items = append(items, &mygo.MenuItem{
			ID:    "close",
			Label: "关闭窗口",
			Click: func(*mygo.MenuItem, *mygo.Window) { appwin.Close(app) },
		}, mygo.Separator())
	}
	if item.Pinned {
		items = append(items, &mygo.MenuItem{
			ID:    "unpin",
			Label: "取消常驻",
			Click: func(*mygo.MenuItem, *mygo.Window) { d.setPinned(item, false) },
		})
	} else {
		items = append(items, &mygo.MenuItem{
			ID:    "pin",
			Label: "设为常驻",
			Click: func(*mygo.MenuItem, *mygo.Window) { d.setPinned(item, true) },
		})
	}
	openLabel := "打开"
	if running {
		openLabel = "打开新窗口"
	}
	items = append(items, &mygo.MenuItem{
		ID:    "open",
		Label: openLabel,
		Click: func(*mygo.MenuItem, *mygo.Window) {
			if err := appwin.Launch(item.Path, item.AUMID); err != nil {
				slog.Warn("dock launch", "id", item.ID, "err", err)
			}
		},
	})

	menu := mygo.NewMenu(items)
	win := d.win
	go mygo.RunOnMain(func() { menu.Popup(win) })
}

// setPinned 增删常驻项并立即刷新视图。
func (d *DockController) setPinned(item desktopui.DockItem, pinned bool) {
	if d.cfg.SetPinned(dock.PinnedApp{Path: item.Path, AUMID: item.AUMID, Name: item.Name}, pinned) {
		d.save()
	}
	d.apply(d.apps, d.trashFull)
}

// openTrash 打开回收站窗口。
func (d *DockController) openTrash() {
	if err := appwin.OpenRecycleBin(); err != nil {
		slog.Warn("open recycle bin", "err", err)
	}
}

// move 处理图标拖拽：同区内改顺序，跨区则在改顺序的同时切换常驻。
func (d *DockController) move(srcID string, srcPinned bool, dstID string, dstPinned bool) {
	if srcID == "" || dstID == "" || srcID == dstID {
		return
	}
	changed := false
	switch {
	case srcPinned && dstPinned:
		changed = d.cfg.MovePinned(srcID, dstID)
	case !srcPinned && !dstPinned:
		changed = d.cfg.MoveRunning(srcID, dstID)
	case srcPinned && !dstPinned:
		// 拖过分割线：取消常驻，再插到目标图标之前。
		if pin, ok := d.pinnedByID(srcID); ok {
			changed = d.cfg.SetPinned(pin, false)
		}
		changed = d.cfg.MoveRunning(srcID, dstID) || changed
	default: // 运行中拖到常驻区
		if app, ok := d.appByID(srcID); ok {
			pin := dock.PinnedApp{Path: app.Path, AUMID: app.AUMID, Name: appNameOr(app)}
			changed = d.cfg.SetPinned(pin, true)
			changed = d.cfg.MovePinned(srcID, dstID) || changed
			changed = d.cfg.DropRunning(srcID) || changed
		}
	}
	if changed {
		d.save()
	}
	d.apply(d.apps, d.trashFull)
}

// cross 处理把图标拖到分割线上的投放：跨过分割线即切换常驻状态。
// 另一侧为空时这是唯一可靠的跨区手势，所以分割线本身也是投放目标。
func (d *DockController) cross(srcID string, srcPinned bool) {
	if srcID == "" {
		return
	}
	changed := false
	if !srcPinned {
		if app, ok := d.appByID(srcID); ok {
			pin := dock.PinnedApp{Path: app.Path, AUMID: app.AUMID, Name: appNameOr(app)}
			changed = d.cfg.SetPinned(pin, true)
			changed = d.cfg.DropRunning(srcID) || changed
		}
	} else if pin, ok := d.pinnedByID(srcID); ok {
		changed = d.cfg.SetPinned(pin, false)
		changed = d.cfg.MoveRunning(srcID, "") || changed
	}
	if changed {
		d.save()
	}
	d.apply(d.apps, d.trashFull)
}

func (d *DockController) appByID(id string) (appwin.App, bool) {
	i := slices.IndexFunc(d.apps, func(a appwin.App) bool { return a.ID == id })
	if i < 0 {
		return appwin.App{}, false
	}
	return d.apps[i], true
}

func (d *DockController) pinnedByID(id string) (dock.PinnedApp, bool) {
	i := slices.IndexFunc(d.cfg.Pinned, func(p dock.PinnedApp) bool { return p.ID() == id })
	if i < 0 {
		return dock.PinnedApp{}, false
	}
	return d.cfg.Pinned[i], true
}

func (d *DockController) save() {
	if err := dock.Save(d.dataDir, d.cfg); err != nil {
		slog.Warn("save dock config", "err", err)
	}
}

func appNameOr(app appwin.App) string {
	if name := appwin.DisplayName(app.Path, app.AUMID); name != "" {
		return name
	}
	return strings.TrimSpace(app.Name)
}
