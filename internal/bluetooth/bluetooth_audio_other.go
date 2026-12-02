//go:build !windows || !amd64

package bluetooth

// connectAudio 在非 Windows/amd64 平台不可用，直接交给服务路径（同样不可用）。
// 返回 attempted=false，调用方会继续走通用降级链并给出最终错误。
func connectAudio(uint64) (attempted bool, err error) { return false, nil }

// disconnectAudio 在非 Windows/amd64 平台没有可关闭的音频连接。
func disconnectAudio(uint64) (closed bool, err error) { return false, nil }
