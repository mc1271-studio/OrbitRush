//go:build windows

package main

import (
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"
)

// 主线程只发送命令，混音和声卡驱动由同一个工作协程调用。
// 无可用的音频设备时允许游戏保持静音运行。
type soundCommand struct {
	mode bool
	name string
}

var soundQueue chan soundCommand

func initAudio() func() {
	queue := make(chan soundCommand, 64)
	soundQueue = queue
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		runWaveOutput(queue, stop)
	}()
	return func() {
		soundQueue = nil
		close(stop)
		select {
		case <-done:
		case <-time.After(time.Second): // 驱动异常时也能关闭窗口
		}
	}
}

func soundMode(mode string) {
	if soundQueue == nil {
		return
	}
	cmd := soundCommand{true, mode}
	select {
	case soundQueue <- cmd:
	default:
		// 即使短时间内出现大量音效，也优先保证静音与切换曲目的指令生效。
		select {
		case <-soundQueue:
		default:
		}
		select {
		case soundQueue <- cmd:
		default:
		}
	}
}

func soundEffect(name string) {
	select {
	case soundQueue <- soundCommand{false, name}:
	default:
	}
}

// 以下结构分别与 WAVEFORMATEX、WAVEHDR 的字段布局一致。
type waveFormat struct {
	Format, Channels   uint16
	Rate, BytesPerSec  uint32
	Align, Bits, Extra uint16
}
type waveHeader struct {
	Data             uintptr
	Length, Recorded uint32
	User             uintptr
	Flags, Loops     uint32
	Next, Reserved   uintptr
}
type waveBlock struct {
	header waveHeader
	pcm    [320]int16
	queued bool
}

func runWaveOutput(queue <-chan soundCommand, stop <-chan struct{}) {
	winmm := hostSystemDLL("winmm.dll")
	open := winmm.NewProc("waveOutOpen")
	prepare := winmm.NewProc("waveOutPrepareHeader")
	write := winmm.NewProc("waveOutWrite")
	reset := winmm.NewProc("waveOutReset")
	unprepare := winmm.NewProc("waveOutUnprepareHeader")
	closeDevice := winmm.NewProc("waveOutClose")
	if open.Find() != nil || prepare.Find() != nil || write.Find() != nil ||
		reset.Find() != nil || unprepare.Find() != nil || closeDevice.Find() != nil {
		return
	}

	var device uintptr
	fmt := waveFormat{Format: 1, Channels: 1, Rate: 22050, BytesPerSec: 44100, Align: 2, Bits: 16}
	result, _, _ := open.Call(uintptr(unsafe.Pointer(&device)), 0xffffffff,
		uintptr(unsafe.Pointer(&fmt)), 0, 0, 0)
	if result != 0 {
		return
	}

	// 固定四个缓冲区，最大预填时长约 58 毫秒。驱动在 waveOutWrite 返回后
	// 仍会读取数据，所以从准备缓冲区到停止播放期间必须保持地址不变。
	blocks := new([4]waveBlock)
	var pinned runtime.Pinner
	pinned.Pin(blocks)
	prepared := 0
	const headerBytes = unsafe.Sizeof(waveHeader{})
	defer func() {
		reset.Call(device)
		for i := 0; i < prepared; i++ {
			unprepare.Call(device, uintptr(unsafe.Pointer(&blocks[i].header)), headerBytes)
		}
		closeDevice.Call(device)
		pinned.Unpin()
	}()
	for i := range blocks {
		b := &blocks[i]
		b.header.Data = uintptr(unsafe.Pointer(&b.pcm[0]))
		b.header.Length = uint32(unsafe.Sizeof(b.pcm))
		result, _, _ = prepare.Call(device, uintptr(unsafe.Pointer(&b.header)), headerBytes)
		if result != 0 {
			return
		}
		prepared++
	}

	var mixer Soundtrack
	next := 0
	const poll = 7 * time.Millisecond
	tick := time.NewTicker(poll)
	defer tick.Stop()
	tick.Stop()
	running := false
	for {
		select {
		case <-stop:
			return
		case cmd := <-queue:
			if !cmd.mode {
				mixer.Play(cmd.name)
				continue
			}
			mixer.SetMode(cmd.name)
			if cmd.name == "silent" {
				if running {
					tick.Stop()
					running = false
					if result, _, _ := reset.Call(device); result != 0 {
						return
					}
					for i := range blocks {
						blocks[i].queued = false
					}
					next = 0
				}
			} else if !running {
				tick.Reset(poll)
				running = true
			}
		case <-tick.C:
			if !running {
				continue
			}
			for range blocks {
				b := &blocks[next]
				// WHDR_DONE 置位后，才能重写这块缓冲区。
				if b.queued && atomic.LoadUint32(&b.header.Flags)&1 == 0 {
					break
				}
				mixer.Render(b.pcm[:])
				result, _, _ = write.Call(device, uintptr(unsafe.Pointer(&b.header)), headerBytes)
				if result != 0 {
					return
				}
				b.queued = true
				next = (next + 1) % len(blocks)
			}
		}
	}
}
