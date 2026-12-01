//go:build windows && !amd64

package sysinfo

import "unsafe"

// setEndpointVolumeScalar 在其他 Windows 架构上暂不可用。
func setEndpointVolumeScalar(unsafe.Pointer, int) uintptr { return 1 }
