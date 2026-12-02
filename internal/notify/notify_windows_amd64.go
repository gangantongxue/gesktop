//go:build windows && amd64

package notify

import (
	"bytes"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"log/slog"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	_ "image/jpeg" // image.Decode：logo 也可能是 JPEG

	win32 "github.com/deploymenttheory/go-bindings-win32/bindings/runtime/win32"
	"github.com/deploymenttheory/go-bindings-winrt/bindings/runtime/winrt"
	"github.com/deploymenttheory/go-bindings-winrt/bindings/winrt/applicationmodel"
	"github.com/deploymenttheory/go-bindings-winrt/bindings/winrt/foundation"
	streams "github.com/deploymenttheory/go-bindings-winrt/bindings/winrt/storage/streams"
	uinotifications "github.com/deploymenttheory/go-bindings-winrt/bindings/winrt/ui/notifications"
	"github.com/deploymenttheory/go-bindings-winrt/bindings/winrt/ui/notifications/management"
)

// iidBufferByteAccess 是 IBufferByteAccess（robuffer.h）的 COM 接口标识，
// 方法为 HRESULT Buffer(byte **value)，vtable 槽位 3。
var iidBufferByteAccess = win32.GUID{
	Data1: 0x905a0fef, Data2: 0xbc53, Data3: 0x11df,
	Data4: [8]byte{0x8c, 0x49, 0x00, 0x1e, 0x4f, 0xc6, 0x86, 0xda},
}

// startPlatform 在后台 goroutine 上监听系统通知中心。
// goroutine 固定在一个 OS 线程：WinRT 对象与 Await 有线程亲和要求。
func startPlatform(s *Store) {
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		if err := winrt.Initialize(); err != nil {
			slog.Warn("notify winrt initialize", "err", err)
			s.publish(nil, StatusUnknown)
			return
		}

		statics, err := management.UserNotificationListenerStatics()
		if err != nil {
			slog.Warn("notify listener statics", "err", err)
			s.publish(nil, StatusUnknown)
			return
		}
		defer statics.Release()

		listener, err := statics.Current()
		if err != nil {
			slog.Warn("notify listener current", "err", err)
			s.publish(nil, StatusUnknown)
			return
		}
		defer listener.Release()

		status, err := listener.GetAccessStatus()
		if err != nil {
			slog.Warn("notify access status", "err", err)
			s.publish(nil, StatusUnknown)
			return
		}
		// 首次使用会弹出系统授权框；Await 阻塞在本 goroutine 上直到用户选择。
		if status == management.UserNotificationListenerAccessStatusUnspecified {
			if op, opErr := listener.RequestAccessAsync(); opErr == nil {
				st, awaitErr := op.Await()
				op.Release()
				if awaitErr != nil {
					slog.Warn("notify await access", "err", awaitErr)
				} else {
					status = st
				}
			} else {
				slog.Warn("notify request access", "err", opErr)
			}
		}
		if status != management.UserNotificationListenerAccessStatusAllowed {
			s.publish(nil, StatusDenied)
			return
		}

		w := &listenerWorker{
			store:    s,
			listener: listener,
			icons:    &iconCache{icons: make(map[string][]byte)},
		}
		if err := w.refresh(); err != nil {
			slog.Warn("notify initial fetch", "err", err)
		}

		// NotificationChanged 事件对未打包应用固定返回 0x80070490
		// （WindowsAppSDK#6172，仅打包应用可用），因此改为轮询比对
		// ID 集合来检测新增与删除，延迟约一个轮询周期。
		ticker := time.NewTicker(pollInterval)
		defer ticker.Stop()
		for range ticker.C {
			if err := w.refresh(); err != nil {
				slog.Warn("notify refresh", "err", err)
			}
		}
	}()
}

// pollInterval 是无事件可用时的全量轮询间隔。
const pollInterval = 800 * time.Millisecond

// listenerWorker 持有监听所需的长生命周期 COM 对象与上一次快照的 ID 集合。
type listenerWorker struct {
	store    *Store
	listener *management.IUserNotificationListener
	icons    *iconCache
	prev     map[uint32]struct{}
}

// refresh 拉取一次全量通知并发布为新快照。
func (w *listenerWorker) refresh() error {
	op, err := w.listener.GetNotificationsAsync(uinotifications.NotificationKindsToast)
	if err != nil {
		return err
	}
	view, err := op.Await()
	op.Release()
	if err != nil {
		return err
	}
	defer view.Release()

	size, err := view.Size()
	if err != nil {
		return err
	}
	items := make([]Item, 0, size)
	for i := range size {
		un, unErr := view.GetAt(i)
		if unErr != nil || un == nil {
			continue
		}
		items = append(items, itemOf(un, w.icons))
		un.Release()
	}
	// 首次刷新以当前集合为基线，启动时的存量通知不触发卡片。
	var added []uint32
	if w.prev != nil {
		for _, it := range items {
			if _, ok := w.prev[it.ID]; !ok {
				added = append(added, it.ID)
			}
		}
	}
	w.prev = make(map[uint32]struct{}, len(items))
	for _, it := range items {
		w.prev[it.ID] = struct{}{}
	}
	w.store.publish(items, StatusAllowed)
	w.store.emitAdded(added)
	return nil
}

// itemOf 从一条系统通知提取渲染所需字段，提取失败的部分留空。
func itemOf(un *uinotifications.IUserNotification, icons *iconCache) Item {
	var item Item
	item.ID, _ = un.Id()
	if ai, err := un.AppInfo(); err == nil && ai != nil {
		item.AppID, _ = ai.AppUserModelId()
		if info, infoErr := ai.DisplayInfo(); infoErr == nil && info != nil {
			item.App, _ = info.DisplayName()
			if item.AppID == "" {
				// 没有 AUMID 的应用退化用包族名做缓存键；跳转不可用。
				item.AppID, _ = ai.PackageFamilyName()
			}
			key := item.AppID
			if key == "" {
				key = item.App
			}
			item.IconPNG = icons.get(key, info)
			info.Release()
		}
		ai.Release()
	}
	if ct, err := un.CreationTime(); err == nil {
		item.Time = fromWinTime(ct)
	}
	if n, err := un.Notification(); err == nil && n != nil {
		item.Title, item.Body = notificationText(n)
		n.Release()
	}
	return item
}

// notificationText 收集通知视觉绑定里的文本：首个非空元素通常是标题，
// 其余合并为正文。
func notificationText(n *uinotifications.INotification) (title, body string) {
	visual, err := n.Visual()
	if err != nil || visual == nil {
		return
	}
	defer visual.Release()

	bindings, err := visual.Bindings()
	if err != nil || bindings == nil {
		return
	}
	defer bindings.Release()

	size, err := bindings.Size()
	if err != nil {
		return
	}
	var parts []string
	for i := range size {
		binding, bindErr := bindings.GetAt(i)
		if bindErr != nil || binding == nil {
			continue
		}
		if texts, textErr := binding.GetTextElements(); textErr == nil && texts != nil {
			if n2, sizeErr := texts.Size(); sizeErr == nil {
				for j := range n2 {
					el, elErr := texts.GetAt(j)
					if elErr != nil || el == nil {
						continue
					}
					if s, sErr := el.Text(); sErr == nil {
						if s = strings.TrimSpace(s); s != "" {
							parts = append(parts, s)
						}
					}
					el.Release()
				}
			}
			texts.Release()
		}
		binding.Release()
	}
	if len(parts) > 0 {
		title = parts[0]
	}
	if len(parts) > 1 {
		body = strings.Join(parts[1:], " ")
	}
	return
}

// iconCache 按应用缓存图标字节，避免每次刷新都读取 logo 流。
type iconCache struct {
	mu    sync.Mutex
	icons map[string][]byte
}

// get 返回缓存的应用图标；未命中时读取 GetLogo 返回的流并缓存（含失败结果）。
func (c *iconCache) get(key string, info *applicationmodel.IAppDisplayInfo) []byte {
	if key == "" {
		return nil
	}
	c.mu.Lock()
	if b, ok := c.icons[key]; ok {
		c.mu.Unlock()
		return b
	}
	c.mu.Unlock()
	b := readLogo(info)
	c.mu.Lock()
	c.icons[key] = b
	c.mu.Unlock()
	return b
}

// readLogo 读取应用 logo（32×32，通常为 PNG）的原始字节。
// 失败原因打 Debug 日志，便于用 notifyprobe -v 定位。
func readLogo(info *applicationmodel.IAppDisplayInfo) []byte {
	ref, err := info.GetLogo(foundation.Size{Width: 32, Height: 32})
	if err != nil || ref == nil {
		slog.Debug("logo GetLogo", "err", err, "nilRef", ref == nil)
		return nil
	}
	defer ref.Release()
	op, err := ref.OpenReadAsync()
	if err != nil || op == nil {
		slog.Debug("logo OpenReadAsync", "err", err, "nilOp", op == nil)
		return nil
	}
	raw, err := op.Await()
	op.Release()
	if err != nil || raw == nil {
		slog.Debug("logo open await", "err", err, "nilStream", raw == nil)
		return nil
	}
	// OpenReadAsync 返回的接口是平铺的，需要 QI 出带 Size/GetInputStreamAt 的基接口。
	stream, err := winrt.QueryInterface[streams.IRandomAccessStream](unsafe.Pointer(raw), &streams.IID_IRandomAccessStream)
	raw.Release()
	if err != nil || stream == nil {
		slog.Debug("logo QI stream", "err", err, "nilStream", stream == nil)
		return nil
	}
	defer stream.Release()
	size, err := stream.Size()
	if err != nil || size == 0 || size > 1<<20 {
		slog.Debug("logo size", "err", err, "size", size)
		return nil
	}
	input, err := stream.GetInputStreamAt(0)
	if err != nil || input == nil {
		slog.Debug("logo GetInputStreamAt", "err", err, "nilInput", input == nil)
		return nil
	}
	defer input.Release()
	buf, err := streams.Create(uint32(size))
	if err != nil || buf == nil {
		slog.Debug("logo buffer create", "err", err, "nilBuf", buf == nil)
		return nil
	}
	readOp, err := input.ReadAsync(&buf.IBuffer, uint32(size), streams.InputStreamOptionsNone)
	if err != nil {
		slog.Debug("logo ReadAsync", "err", err)
		return nil
	}
	readBuf, err := readOp.Await()
	readOp.Release()
	if err != nil || readBuf == nil {
		slog.Debug("logo read await", "err", err, "nilBuf", readBuf == nil)
		return nil
	}
	defer readBuf.Release()
	data, err := bufferBytes(readBuf)
	if err != nil || len(data) == 0 {
		slog.Debug("logo buffer bytes", "err", err, "len", len(data))
		return nil
	}
	// 很多应用 logo 的画布远大于图案本身，裁掉透明边距后渲染才不会显小。
	return trimImageMargins(data)
}

// trimImageMargins 裁掉图片四周的透明（或接近透明）边距并统一转码为 PNG；
// 解码失败或没有可裁边距时原样返回。
func trimImageMargins(data []byte) []byte {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return data
	}
	b := img.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, a := img.At(x, y).RGBA()
			if a>>8 <= 16 {
				continue
			}
			minX, maxX = min(minX, x), max(maxX, x)
			minY, maxY = min(minY, y), max(maxY, y)
		}
	}
	if maxX < minX || (minX == b.Min.X && minY == b.Min.Y &&
		maxX == b.Max.X-1 && maxY == b.Max.Y-1) {
		return data // 全透明或无边距
	}
	cropped := image.NewNRGBA(image.Rect(0, 0, maxX-minX+1, maxY-minY+1))
	draw.Draw(cropped, cropped.Bounds(), img, image.Point{X: minX, Y: minY}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, cropped); err != nil {
		return data
	}
	return buf.Bytes()
}

// bufferByteAccess 与 IBuffer 的 COM 形状：首字段是 vtbl 指针。
type bufferByteAccess struct {
	vtbl *bufferByteAccessVtbl
}

type bufferByteAccessVtbl struct {
	queryInterface uintptr
	addRef         uintptr
	release        uintptr
	data           uintptr
}

// bufferBytes 通过 IBufferByteAccess 读出 IBuffer 的底层数组。
// 返回值是复制出的独立副本，调用方可在缓冲区释放后继续使用。
func bufferBytes(buf *streams.IBuffer) ([]byte, error) {
	n, err := buf.Length()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, nil
	}
	access, err := winrt.QueryInterface[bufferByteAccess](unsafe.Pointer(buf), &iidBufferByteAccess)
	if err != nil {
		return nil, err
	}
	defer syscall.SyscallN(access.vtbl.release, uintptr(unsafe.Pointer(access)))
	// IBufferByteAccess::Data(BYTE **pData)：数据指针经出参写回。
	var data *byte
	if r1, _, _ := syscall.SyscallN(
		access.vtbl.data,
		uintptr(unsafe.Pointer(access)),
		uintptr(unsafe.Pointer(&data)),
	); r1 != 0 || data == nil {
		return nil, errors.New("IBufferByteAccess.Data failed")
	}
	return bytes.Clone(unsafe.Slice(data, n)), nil
}

// withListener 在锁定线程上获取监听器执行一次性操作（删除/清空）。
func withListener(fn func(*management.IUserNotificationListener) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := winrt.Initialize(); err != nil {
		return err
	}
	statics, err := management.UserNotificationListenerStatics()
	if err != nil {
		return err
	}
	defer statics.Release()
	listener, err := statics.Current()
	if err != nil {
		return err
	}
	defer listener.Release()
	return fn(listener)
}

// removeSystemNotification 从系统通知中心删除单条通知。
func removeSystemNotification(id uint32) error {
	return withListener(func(l *management.IUserNotificationListener) error {
		return l.RemoveNotification(id)
	})
}

// clearSystemNotifications 清空系统通知中心。
// ClearNotifications() 在本环境固定返回 0x80070490（Element not found），
// 改为先拉全量 ID 再逐条 RemoveNotification——与单条删除同路径，已实测可用。
func clearSystemNotifications() error {
	return withListener(func(l *management.IUserNotificationListener) error {
		op, err := l.GetNotificationsAsync(uinotifications.NotificationKindsToast)
		if err != nil {
			return err
		}
		view, err := op.Await()
		op.Release()
		if err != nil {
			return err
		}
		defer view.Release()
		size, err := view.Size()
		if err != nil {
			return err
		}
		var firstErr error
		for i := range size {
			un, unErr := view.GetAt(i)
			if unErr != nil || un == nil {
				continue
			}
			id, idErr := un.Id()
			un.Release()
			if idErr != nil {
				continue
			}
			if err := l.RemoveNotification(id); err != nil && firstErr == nil {
				firstErr = err
			}
		}
		return firstErr
	})
}

// fromWinTime 把 WinRT DateTime（自 0001-01-01 起的 100ns）转为本地时间。
func fromWinTime(dt foundation.DateTime) time.Time {
	return time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC).
		Add(time.Duration(dt.UniversalTime) * 100 * time.Nanosecond).
		Local()
}
