//go:build windows

package main

// 此文件只负责原生窗口、输入与显示。所有窗口消息及游戏更新都在同一
// 操作系统线程上处理。游戏逻辑不依赖 Win32，因而也可以单独离线测试。

import (
	"image"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// 系统 DLL 使用绝对路径，防止从当前目录意外加载同名文件。
func hostSystemDLL(name string) *syscall.LazyDLL {
	var dir [32768]uint16
	n, _, err := syscall.NewLazyDLL("kernel32.dll").NewProc("GetSystemDirectoryW").Call(
		uintptr(unsafe.Pointer(&dir[0])), uintptr(len(dir)))
	if n == 0 || n >= uintptr(len(dir)) {
		panic(err)
	}
	return syscall.NewLazyDLL(syscall.UTF16ToString(dir[:n]) + "\\" + name)
}

var (
	hostUser    = hostSystemDLL("user32.dll")
	hostGDI     = hostSystemDLL("gdi32.dll")
	hostDefProc = hostUser.NewProc("DefWindowProcW")
	hostPeek    = hostUser.NewProc("PeekMessageW")

	hostTranslate   = hostUser.NewProc("TranslateMessage")
	hostDispatch    = hostUser.NewProc("DispatchMessageW")
	hostGetDC       = hostUser.NewProc("GetDC")
	hostReleaseDC   = hostUser.NewProc("ReleaseDC")
	hostGetClient   = hostUser.NewProc("GetClientRect")
	hostCursor      = hostUser.NewProc("GetCursorPos")
	hostToClient    = hostUser.NewProc("ScreenToClient")
	hostSetPos      = hostUser.NewProc("SetWindowPos")
	hostPatBlt      = hostGDI.NewProc("PatBlt")
	hostStretchMode = hostGDI.NewProc("SetStretchBltMode")
	hostStretch     = hostGDI.NewProc("StretchDIBits")
)

// 按 Windows SDK 的字段顺序及自然对齐声明 Win32 数据。
type hostPoint struct{ X, Y int32 }
type hostRect struct{ L, T, R, B int32 }
type hostMsg struct {
	Window  uintptr
	ID      uint32
	W, L    uintptr
	Time    uint32
	Point   hostPoint
	Private uint32
}
type hostClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ExtraClass, ExtraWindow            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}
type hostPaint struct {
	DC              uintptr
	Erase           int32
	Rect            hostRect
	Restore, Update int32
	Reserved        [32]byte
}
type hostPlacement struct {
	Size, Flags, Show uint32
	Min, Max          hostPoint
	Normal            hostRect
}
type hostMonitor struct {
	Size         uint32
	Screen, Work hostRect
	Flags        uint32
}
type hostBitmap struct {
	Size               uint32
	Width, Height      int32
	Planes, Bits       uint16
	Compression, Bytes uint32
	Xppm, Yppm         int32
	Used, Important    uint32
}

type hostWindow struct {
	game                            *Game
	input                           Input
	placement                       hostPlacement
	bitmap                          hostBitmap
	bgra                            []uint32
	focused, minimized, closed      bool
	full, toggle, resetClock, dirty bool
}

// 等比例缩放。绘制和鼠标命中测试始终共用这一个矩形。
func hostViewport(w, h int) (x, y, width, height int) {
	if w <= 0 || h <= 0 {
		return
	}
	width, height = w, h
	if w*ViewH > h*ViewW {
		width = h * ViewW / ViewH
	} else {
		height = w * ViewH / ViewW
	}
	x, y = (w-width)/2, (h-height)/2
	return
}

func (a *hostWindow) setPointer(hwnd uintptr, px, py int) {
	var r hostRect
	hostGetClient.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	x, y, w, h := hostViewport(int(r.R), int(r.B))
	a.input.X, a.input.Y = -1, -1
	if px >= x && px < x+w && py >= y && py < y+h {
		a.input.X = (px - x) * ViewW / w
		a.input.Y = (py - y) * ViewH / h
	}
}

func (a *hostWindow) pollPointer(hwnd uintptr) {
	var pt hostPoint
	ok, _, _ := hostCursor.Call(uintptr(unsafe.Pointer(&pt)))
	if ok != 0 {
		ok, _, _ = hostToClient.Call(hwnd, uintptr(unsafe.Pointer(&pt)))
	}
	if ok == 0 {
		a.input.X, a.input.Y = -1, -1
		return
	}
	a.setPointer(hwnd, int(pt.X), int(pt.Y))
}

// image.RGBA 与 32 位 DIB 的红蓝通道相反。转换一次后，WM_PAINT 也能随时
// 使用最后完整的一帧，不会在缩放、拖动窗口时重复执行游戏逻辑。
func (a *hostWindow) cacheFrame(frame *image.RGBA) {
	// 开场影片、菜单和场景可使用不同分辨率，只在需要时扩容。
	w, h := frame.Bounds().Dx(), frame.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return
	}
	if cap(a.bgra) < w*h {
		a.bgra = make([]uint32, w*h)
	} else {
		a.bgra = a.bgra[:w*h]
	}
	a.bitmap.Width, a.bitmap.Height = int32(w), -int32(h)
	// x64 版由 SSE2 以连续像素块转换，保留行距和奇数尾像素。
	convertPixels(a.bgra, words(frame.Pix), frame.Stride/4, h, w)
	a.dirty = false
}

func (a *hostWindow) blit(hwnd, dc uintptr) {
	if dc == 0 || len(a.bgra) == 0 {
		return
	}
	var r hostRect
	hostGetClient.Call(hwnd, uintptr(unsafe.Pointer(&r)))
	cw, ch := int(r.R), int(r.B)
	x, y, w, h := hostViewport(cw, ch)
	const blackness = 0x00000042
	if w < cw {
		hostPatBlt.Call(dc, 0, 0, uintptr(x), uintptr(ch), blackness)
		hostPatBlt.Call(dc, uintptr(x+w), 0, uintptr(cw-w-x), uintptr(ch), blackness)
	}
	if h < ch {
		hostPatBlt.Call(dc, 0, 0, uintptr(cw), uintptr(y), blackness)
		hostPatBlt.Call(dc, 0, uintptr(y+h), uintptr(cw), uintptr(ch-h-y), blackness)
	}
	if w <= 0 || h <= 0 {
		return
	}
	hostStretchMode.Call(dc, 3) // COLORONCOLOR 保留像素边缘
	hostStretch.Call(dc, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, uintptr(a.bitmap.Width), uintptr(-a.bitmap.Height),
		uintptr(unsafe.Pointer(&a.bgra[0])), uintptr(unsafe.Pointer(&a.bitmap)), 0, 0x00cc0020)
}

func (a *hostWindow) switchScreen(hwnd uintptr) {
	const (
		styleIndex   = ^uintptr(15) // GWL_STYLE = -16
		normal       = 0x00cf0000   // WS_OVERLAPPEDWINDOW
		popup        = 0x80000000
		visible      = 0x10000000
		frameChanged = 0x0020
	)
	setStyle := hostUser.NewProc("SetWindowLongPtrW")
	if !a.full {
		// 记录最大化状态与跨显示器的位置，退出全屏后原样恢复。
		mon, _, _ := hostUser.NewProc("MonitorFromWindow").Call(hwnd, 2)
		var info hostMonitor
		info.Size = uint32(unsafe.Sizeof(info))
		ok, _, _ := hostUser.NewProc("GetMonitorInfoW").Call(mon, uintptr(unsafe.Pointer(&info)))
		if ok == 0 {
			return
		}
		a.placement.Size = uint32(unsafe.Sizeof(a.placement))
		ok, _, _ = hostUser.NewProc("GetWindowPlacement").Call(hwnd, uintptr(unsafe.Pointer(&a.placement)))
		if ok == 0 {
			return
		}
		a.full = true
		if a.placement.Show == 3 {
			hostUser.NewProc("ShowWindow").Call(hwnd, 9)
		}
		setStyle.Call(hwnd, styleIndex, visible|popup)
		r := info.Screen
		hostSetPos.Call(hwnd, 0, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), frameChanged)
	} else {
		setStyle.Call(hwnd, styleIndex, visible|normal)
		hostUser.NewProc("SetWindowPlacement").Call(hwnd, uintptr(unsafe.Pointer(&a.placement)))
		hostSetPos.Call(hwnd, 0, 0, 0, 0, 0, frameChanged|7)
		a.full = false
	}
	a.resetClock = true
}

func (a *hostWindow) pause(hwnd uintptr) {
	if a.input.Held {
		hostUser.NewProc("ReleaseCapture").Call()
	}
	a.input = Input{X: -1, Y: -1}
	a.game.Blur()
	a.resetClock, a.dirty = true, true
}

func (a *hostWindow) windowProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x0002: // WM_DESTROY
		a.closed = true
		hostUser.NewProc("PostQuitMessage").Call(0)
		return 0
	case 0x0005: // WM_SIZE
		a.minimized = wp == 1
		if a.minimized && a.focused {
			a.pause(hwnd)
		}
		a.resetClock = true
		return 0
	case 0x0007: // WM_SETFOCUS
		a.focused, a.resetClock = true, true
		return 0
	case 0x0008: // WM_KILLFOCUS
		a.focused = false
		a.pause(hwnd)
		return 0
	case 0x000f: // WM_PAINT
		var ps hostPaint
		dc, _, _ := hostUser.NewProc("BeginPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		a.blit(hwnd, dc)
		hostUser.NewProc("EndPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 0x0014: // WM_ERASEBKGND，整个客户区均由 blit 覆盖
		return 1
	case 0x0102: // WM_CHAR, including IME results as UTF-16.
		if wp >= 32 && wp != 127 && wp <= 65535 && len(a.input.Chars) < 512 {
			a.input.Chars = append(a.input.Chars, uint16(wp))
		}
		return 0
	case 0x0100, 0x0104: // WM_KEYDOWN / WM_SYSKEYDOWN
		first := lp&(1<<30) == 0
		if wp == 0x7a || (wp == 0x0d && lp&(1<<29) != 0) { // F11 / Alt+Enter
			if first {
				a.toggle = true
			}
			return 0
		}
		if msg == 0x0100 && wp < 256 {
			if first {
				a.input.Press[wp] = true
			}
			a.input.Down[wp] = true
			return 0
		}
		// 其余系统键交给 Windows，保留 Alt+F4 等系统快捷键。
	case 0x0101, 0x0105:
		if wp < 256 {
			a.input.Down[wp] = false
		}
		if msg == 0x0101 {
			return 0
		}
	case 0x0201: // WM_LBUTTONDOWN，记录按下瞬间的位置，防止短点击被漏掉
		a.setPointer(hwnd, int(int16(lp)), int(int16(lp>>16)))
		if a.input.X >= 0 {
			a.input.Held, a.input.Click = true, true
			hostUser.NewProc("SetCapture").Call(hwnd)
		}
		return 0
	case 0x0202: // WM_LBUTTONUP
		if a.input.Held {
			hostUser.NewProc("ReleaseCapture").Call()
		}
		a.input.Held = false
		return 0
	case 0x0215: // WM_CAPTURECHANGED
		a.input.Held = false
		return 0
	case 0x0231, 0x0211: // WM_ENTERSIZEMOVE / WM_ENTERMENULOOP
		if a.focused {
			a.pause(hwnd)
		}
		return 0
	case 0x02e0: // WM_DPICHANGED
		if !a.full && lp != 0 {
			var r hostRect
			hostUser.NewProc("CopyRect").Call(uintptr(unsafe.Pointer(&r)), lp)
			hostSetPos.Call(hwnd, 0, uintptr(r.L), uintptr(r.T), uintptr(r.R-r.L), uintptr(r.B-r.T), 0x0014)
		}
		return 0
	}
	value, _, _ := hostDefProc.Call(hwnd, msg, wp, lp)
	return value
}

func hostMakeDPIAware() {
	dpi := hostUser.NewProc("SetProcessDpiAwarenessContext")
	if dpi.Find() == nil {
		ok, _, _ := dpi.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
		if ok != 0 {
			return
		}
	}
	hostUser.NewProc("SetProcessDPIAware").Call()
}

func (a *hostWindow) open() (uintptr, error) {
	instance, _, _ := syscall.NewLazyDLL("kernel32.dll").NewProc("GetModuleHandleW").Call(0)
	icon, _, _ := hostUser.NewProc("LoadIconW").Call(instance, 1)
	if icon == 0 {
		icon, _, _ = hostUser.NewProc("LoadIconW").Call(0, 32512)
	}
	cursor, _, _ := hostUser.NewProc("LoadCursorW").Call(0, 32512)
	name, _ := syscall.UTF16PtrFromString("OrbitRushWindow")
	title, _ := syscall.UTF16PtrFromString("星环疾航 · Orbit Rush")
	wc := hostClass{
		Style: 3, Proc: syscall.NewCallback(a.windowProc), Instance: instance,
		Icon: icon, SmallIcon: icon, Cursor: cursor, Name: name,
	}
	wc.Size = uint32(unsafe.Sizeof(wc))
	ok, _, err := hostUser.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	if ok == 0 {
		return 0, err
	}

	const style = 0x00cf0000
	var work, border hostRect
	ok, _, _ = hostUser.NewProc("SystemParametersInfoW").Call(0x0030, 0, uintptr(unsafe.Pointer(&work)), 0)
	if ok == 0 {
		w, _, _ := hostUser.NewProc("GetSystemMetrics").Call(0)
		h, _, _ := hostUser.NewProc("GetSystemMetrics").Call(1)
		work = hostRect{0, 0, int32(w), int32(h)}
	}
	hostUser.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&border)), style, 0, 0)
	sw, sh := work.R-work.L, work.B-work.T
	bw, bh := border.R-border.L, border.B-border.T
	k := min(int32(80), (sw-bw-24)/16, (sh-bh-24)/9)
	k = max(k, 1)
	w, h := 16*k+bw, 9*k+bh
	x, y := work.L+(sw-w)/2, work.T+(sh-h)/2
	hwnd, _, err := hostUser.NewProc("CreateWindowExW").Call(0,
		uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(title)), style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, instance, 0)
	if hwnd == 0 {
		return 0, err
	}
	hostUser.NewProc("ShowWindow").Call(hwnd, 1)
	hostUser.NewProc("UpdateWindow").Call(hwnd)
	return hwnd, nil
}

func (a *hostWindow) run(hwnd uintptr) {
	// 固定 60 Hz 更新。短暂卡顿时最多追赶五帧，离开窗口时不积累时间。
	const step = time.Second / 60
	var msg hostMsg
	last, lag := time.Now(), step
	for !a.closed {
		for {
			ok, _, _ := hostPeek.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1)
			if ok == 0 {
				break
			}
			if msg.ID == 0x0012 {
				return
			} // WM_QUIT
			if a.game.scene >= Welcome {
				hostTranslate.Call(uintptr(unsafe.Pointer(&msg)))
			}
			hostDispatch.Call(uintptr(unsafe.Pointer(&msg)))
		}
		if a.closed {
			return
		}
		active := a.focused && !a.minimized
		if active {
			now := time.Now()
			lag = min(lag+now.Sub(last), 5*step)
			last = now
			if a.resetClock {
				lag = step
				a.resetClock = false
			}
			if !a.input.Click {
				a.pollPointer(hwnd)
			}
			for lag >= step {
				lag -= step
				a.game.Update(a.input)
				a.input.Press = [256]bool{}
				a.input.Chars = nil
				a.input.Click = false
				if a.game.Quit {
					hostUser.NewProc("DestroyWindow").Call(hwnd)
					return
				}
				if a.toggle || a.game.ToggleFull {
					a.toggle, a.game.ToggleFull = false, false
					a.switchScreen(hwnd)
				}
				a.dirty = true
			}
		}
		if a.dirty && !a.minimized {
			a.cacheFrame(a.game.Draw())
			dc, _, _ := hostGetDC.Call(hwnd)
			a.blit(hwnd, dc)
			if dc != 0 {
				hostReleaseDC.Call(hwnd, dc)
			}
		}
		if !active {
			hostUser.NewProc("WaitMessage").Call()
		} else if wait := step - lag - time.Since(last); wait > 0 {
			time.Sleep(wait)
		}
	}
}

func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	hostMakeDPIAware()
	cleanup := initAudio()
	defer cleanup()
	a := &hostWindow{game: newGame(), input: Input{X: -1, Y: -1}}
	a.bitmap = hostBitmap{Size: uint32(unsafe.Sizeof(a.bitmap)), Planes: 1, Bits: 32}
	a.cacheFrame(a.game.Draw())
	hwnd, err := a.open()
	if err != nil {
		title, _ := syscall.UTF16PtrFromString("星环疾航")
		message, _ := syscall.UTF16PtrFromString("无法创建游戏窗口。\n" + err.Error())
		hostUser.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x10)
		return
	}
	a.run(hwnd)
	a.game.stopJob()
	a.game.flushProgress()
	a.game.closeOnline()
	a.game.disconnect()
}
