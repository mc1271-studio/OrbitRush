//go:build windows && amd64 && !purego

package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

// 仅获取编译时链接的 C++ 函数地址。SyscallN 用标准 Win64 ABI 与系统栈同步调用，
// 不在 Go 的可移动栈上运行外部代码，不保留任何传入的数据指针。
func orbitConvertAddr() uintptr
func orbitShadeAddr() uintptr

// 直接提供展开的 16 位 RGBA 与偏移量，避免编译器生成带 16 字节对齐要求的常量池。
const shadeTint16 = 0x00ff0021000d0004
const shadeBias16 = shadeTint16 << 8

func shadePixels(pixels []uint32, weights []uint16, stride, height, width int) {
	syscall.SyscallN(orbitShadeAddr(), uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&weights[0])), uintptr(stride), uintptr(height), uintptr(width), shadeTint16, shadeBias16)
	runtime.KeepAlive(pixels)
	runtime.KeepAlive(weights)
}
func convertPixels(dst, src []uint32, stride, height, width int) {
	if width < 1 || width > stride || height < 1 || height > len(dst)/width || width > len(src) || (height-1) > (len(src)-width)/stride {
		return
	}
	syscall.SyscallN(orbitConvertAddr(), uintptr(unsafe.Pointer(&dst[0])), uintptr(unsafe.Pointer(&src[0])), uintptr(stride), uintptr(height), uintptr(width), 255)
	runtime.KeepAlive(dst)
	runtime.KeepAlive(src)
}

func orbitPanelAddr() uintptr

func panelPixels(pixels []uint32, stride, height, width int, packed uint32, alpha int) {
	c := uintptr(packed)
	gain := uintptr(256-alpha) * 0x0000000100010001
	bias := uintptr(alpha)*((c&255)|((c&0xff00)<<8)|((c&0xff0000)<<16)) | 0xff00000000000000
	syscall.SyscallN(orbitPanelAddr(), uintptr(unsafe.Pointer(&pixels[0])), uintptr(stride), uintptr(height), uintptr(width), gain, bias)
	runtime.KeepAlive(pixels)
}
