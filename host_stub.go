//go:build !windows

package main

// 仅供非 Windows 环境下测试逻辑与离线渲染。正式游戏使用 Win32 和 waveOut。
var offlineTrack *Soundtrack

func soundMode(m string) {
	if offlineTrack != nil {
		offlineTrack.SetMode(m)
	}
}
func soundEffect(name string) {
	if offlineTrack != nil {
		offlineTrack.Play(name)
	}
}
