package netinfo

import (
	"slices"
	"sync"
	"time"
)

// wifiCacheTTL 是自动扫描结果的短时缓存。面板重复打开时优先复用，
// 避免每次展开都触发一次无线扫描；用户点“刷新”会强制重新扫描。
const wifiCacheTTL = 20 * time.Second

var wifiCache struct {
	mu       sync.Mutex
	at       time.Time
	networks []Network
	valid    bool
}

func cachedWiFi() ([]Network, bool) {
	wifiCache.mu.Lock()
	defer wifiCache.mu.Unlock()
	if !wifiCache.valid || time.Since(wifiCache.at) > wifiCacheTTL {
		return nil, false
	}
	return slices.Clone(wifiCache.networks), true
}

func storeWiFi(networks []Network) {
	wifiCache.mu.Lock()
	wifiCache.at = time.Now()
	wifiCache.networks = slices.Clone(networks)
	wifiCache.valid = true
	wifiCache.mu.Unlock()
}

func invalidateWiFiCache() {
	wifiCache.mu.Lock()
	wifiCache.valid = false
	wifiCache.networks = nil
	wifiCache.mu.Unlock()
}
