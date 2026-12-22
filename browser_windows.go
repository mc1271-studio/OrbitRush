//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

func openLoginURL(url string) bool {
	u, e := syscall.UTF16PtrFromString(url)
	if e != nil {
		return false
	}
	r, _, _ := hostSystemDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, 0, uintptr(unsafe.Pointer(u)), 0, 0, 1)
	return r > 32
}
