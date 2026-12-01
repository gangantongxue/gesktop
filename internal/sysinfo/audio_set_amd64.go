//go:build windows && amd64

package sysinfo

import (
	"math"
	"unsafe"
)

// setEndpointVolumeScalar 调用 IAudioEndpointVolume::SetMasterVolumeLevelScalar。
// 参数是 float，syscall.SyscallN 只能传整数寄存器，因此用汇编把值放进 XMM1。
// Windows x64 中该方法的参数位置是 RCX=this、XMM1=float、R8=eventContext。
func setEndpointVolumeScalar(volume unsafe.Pointer, percent int) uintptr {
	if volume == nil {
		return 1
	}
	vt := *(*unsafe.Pointer)(volume)
	fn := *(*uintptr)(unsafe.Add(vt, audioSetMasterVolumeLevelScalar*unsafe.Sizeof(uintptr(0))))
	return callSetVolumeScalar(fn, uintptr(volume), math.Float32bits(float32(percent)/100))
}

// callSetVolumeScalar 在 audio_set_amd64.s 中实现。
func callSetVolumeScalar(fn, iface uintptr, levelBits uint32) uintptr
