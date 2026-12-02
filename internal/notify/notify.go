// Package notify 提供系统通知中心的只读快照，供消息弹窗与右上角卡片渲染。
//
// 数据只存在于内存：平台实现监听系统通知变化并重新拉取，
// 应用重启后以系统通知中心的当前内容为准，不做任何持久化。
// 删除/清空会同步写回系统通知中心，因此跨重启仍然生效。
package notify

import (
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"
)

// maxItems 限制快照条数，避免通知中心堆积大量条目时拖慢渲染。
const maxItems = 50

// Item 是一条通知渲染所需的信息。
type Item struct {
	ID      uint32 // 系统通知 ID，用于单条删除
	App     string // 应用名称（小字行）
	AppID   string // AUMID，用于点击跳转与图标缓存
	Title   string // 通知标题
	Body    string // 通知正文
	IconPNG []byte // 应用图标原始字节，UI 层解码缓存
	Time    time.Time
}

// Status 描述通知读取权限状态。
type Status uint8

const (
	StatusUnknown Status = iota // 尚未请求或平台不支持
	StatusAllowed               // 用户已允许读取
	StatusDenied                // 用户或系统拒绝读取
)

// Store 保存最近一次拉取的通知列表，并向订阅者广播变化。
type Store struct {
	mu      sync.Mutex
	items   []Item
	status  Status
	subs    map[uint64]func()
	nextSub uint64
	// addedSubs 收到运行期间新到达的通知，驱动右上角卡片。
	addedSubs map[uint64]func(Item)
	nextAdded uint64
	// removed 是会话内删除墓碑：挡住删除与异步刷新之间的竞态回闪。
	removed map[uint32]struct{}
	started bool
}

// Default 是进程级单例，弹窗与卡片直接读取它。
var Default = &Store{}

// Start 幂等启动平台监听；首次调用会在后台请求系统通知读取权限。
func (s *Store) Start() {
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return
	}
	s.started = true
	s.mu.Unlock()
	startPlatform(s)
}

// Snapshot 返回按时间倒序的通知副本。
func (s *Store) Snapshot() []Item {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.items)
}

// Status 返回当前通知读取权限状态。
func (s *Store) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// Subscribe 注册“列表变化”回调，返回取消订阅函数；回调在平台线程上执行。
func (s *Store) Subscribe(fn func()) (cancel func()) {
	if fn == nil {
		return func() {}
	}
	s.mu.Lock()
	if s.subs == nil {
		s.subs = make(map[uint64]func())
	}
	s.nextSub++
	id := s.nextSub
	s.subs[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.subs, id)
		s.mu.Unlock()
	}
}

// SubscribeAdded 注册“新通知到达”回调，只推送运行期间新增的条目，
// 启动时的存量通知不会触发。返回取消订阅函数。
func (s *Store) SubscribeAdded(fn func(Item)) (cancel func()) {
	if fn == nil {
		return func() {}
	}
	s.mu.Lock()
	if s.addedSubs == nil {
		s.addedSubs = make(map[uint64]func(Item))
	}
	s.nextAdded++
	id := s.nextAdded
	s.addedSubs[id] = fn
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		delete(s.addedSubs, id)
		s.mu.Unlock()
	}
}

// Remove 删除单条通知：先写墓碑让本地立即消失，再尽力同步到系统通知中心。
func (s *Store) Remove(id uint32) {
	s.mu.Lock()
	if s.removed == nil {
		s.removed = make(map[uint32]struct{})
	}
	s.removed[id] = struct{}{}
	status := s.status
	current := slices.Clone(s.items)
	s.mu.Unlock()
	go func() {
		if err := removeSystemNotification(id); err != nil {
			slog.Warn("remove system notification", "id", id, "err", err)
		}
	}()
	s.publish(current, status)
}

// Clear 清空全部通知：墓碑当前全部条目并同步清空系统通知中心。
func (s *Store) Clear() {
	s.mu.Lock()
	if s.removed == nil {
		s.removed = make(map[uint32]struct{})
	}
	for _, it := range s.items {
		s.removed[it.ID] = struct{}{}
	}
	status := s.status
	s.mu.Unlock()
	go func() {
		if err := clearSystemNotifications(); err != nil {
			slog.Warn("clear system notifications", "err", err)
		}
	}()
	s.publish(nil, status)
}

// publish 由平台实现调用：滤掉墓碑、按时间倒序截断后写入快照，并通知订阅者。
// 订阅者在锁外调用，避免重绘回调里再次读取 Store 造成重入。
func (s *Store) publish(items []Item, status Status) {
	s.mu.Lock()
	if len(s.removed) > 0 {
		items = slices.DeleteFunc(items, func(it Item) bool {
			_, gone := s.removed[it.ID]
			return gone
		})
	}
	slices.SortFunc(items, func(a, b Item) int { return b.Time.Compare(a.Time) })
	if len(items) > maxItems {
		items = items[:maxItems]
	}
	s.items = items
	s.status = status
	subscribers := slices.Collect(maps.Values(s.subs))
	s.mu.Unlock()
	for _, fn := range subscribers {
		fn()
	}
}

// emitAdded 把本次刷新确认新增的条目分发给卡片订阅者；已删除的跳过。
func (s *Store) emitAdded(ids []uint32) {
	if len(ids) == 0 {
		return
	}
	s.mu.Lock()
	var fresh []Item
	for _, id := range ids {
		if _, gone := s.removed[id]; gone {
			continue
		}
		for _, it := range s.items {
			if it.ID == id {
				fresh = append(fresh, it)
				break
			}
		}
	}
	subscribers := slices.Collect(maps.Values(s.addedSubs))
	s.mu.Unlock()
	for _, it := range fresh {
		for _, fn := range subscribers {
			fn(it)
		}
	}
}
