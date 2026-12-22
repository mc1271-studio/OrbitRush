package main

import (
	"encoding/binary"
	"math"
	"os"
	"slices"
	"testing"
)

// 单独执行 go test -v audio.go audio_test.go 即可，无需声卡、窗口或外部资源。
func stCheckAudio(t *testing.T, samples []int16) float64 {
	t.Helper()
	var sum, peak float64
	for _, v := range samples {
		x := math.Abs(float64(v) / 32768)
		peak = max(peak, x)
		sum += x * x
	}
	if peak == 0 || peak >= .999 {
		t.Fatalf("意外的静音或满幅信号，峰值 %.5f", peak)
	}
	rms := math.Sqrt(sum / float64(len(samples)))
	t.Logf("峰值 %.3f，均方根电平 %.1f dBFS", peak, 20*math.Log10(rms))
	return rms
}

func TestSoundtrackMute(t *testing.T) {
	var s Soundtrack
	buf := make([]int16, stRate)
	zero := make([]int16, len(buf))
	for _, mode := range []string{"", "intro", "game", "menu", "pause", "win", "lose"} {
		s.SetMode(mode)
		if mode != "" {
			s.Play("boost")
			s.Render(buf)
			s.SetMode("silent")
		}
		buf[0] = 1234 // 验证混音器会清除缓冲区中的旧数据。
		s.Play("hit")
		s.Render(buf)
		if !slices.Equal(buf, zero) {
			t.Fatalf("从模式 %q 静音后仍有声音", mode)
		}
	}
}

func stIntroSamples() []int16 {
	var s Soundtrack
	s.SetMode("intro")
	samples := make([]int16, 10*stRate)
	s.Render(samples)
	return samples
}

func TestSoundtrackIntro(t *testing.T) {
	pcm := stIntroSamples()
	if stRate != 22050 || len(pcm) != 220500 {
		t.Fatal("开场需要 10 秒、22050 Hz、单声道的采样数据")
	}
	if slices.ContainsFunc(pcm[:stRate/5], func(x int16) bool { return x != 0 }) {
		t.Fatal("开场黑屏期间过早起音")
	}
	var levels [10]float64
	for i := range levels {
		levels[i] = stCheckAudio(t, pcm[i*stRate:(i+1)*stRate])
	}
	if levels[9] > levels[6]*.1 || levels[9] >= levels[8] {
		t.Fatal("开场最后一秒的混响尾音衰减不足")
	}
}

func TestSoundtrackSkipIntro(t *testing.T) {
	// 跳过片头后，按 Windows 缓冲区分段渲染的结果应与直接启动时逐点相同。
	for _, mode := range []string{"menu", "game"} {
		var fresh, skipped Soundtrack
		want, got := make([]int16, 10*stRate), make([]int16, 10*stRate)
		fresh.SetMode(mode)
		fresh.Render(want)
		stCheckAudio(t, want)
		skipped.SetMode("intro")
		skipped.Render(got[:4*stRate])
		skipped.SetMode(mode)
		for i := 0; i < len(got); i += 320 {
			skipped.Render(got[i:min(i+320, len(got))])
		}
		if !slices.Equal(got, want) {
			t.Fatalf("模式 %q 有片头残音或分段渲染不一致", mode)
		}
	}
}

func TestSoundtrackEffects(t *testing.T) {
	for _, effect := range []string{"click", "start", "shoot", "explode", "ring", "star", "package", "hit", "shield", "boost", "level", "win", "lose", "pause", "resume"} {
		t.Run(effect, func(t *testing.T) {
			var s Soundtrack
			s.SetMode("pause") // 关闭背景乐，单独检测每种音效。
			s.Play(effect)
			buf := make([]int16, 2*stRate)
			s.Render(buf)
			stCheckAudio(t, buf)
		})
	}
}

func TestSoundtrackMix(t *testing.T) {
	var s Soundtrack
	s.SetMode("game")
	pcm := make([]int16, 10*stRate)
	const frame = stRate / 45
	for i := 0; i < len(pcm)/frame; i++ {
		if i%4 == 0 {
			s.Play("shoot")
		}
		if i%15 == 0 {
			s.Play("ring")
		}
		if i%13 == 0 {
			s.Play("explode")
		}
		if i%120 == 0 {
			s.Play("level")
		}
		s.Render(pcm[i*frame : (i+1)*frame])
	}
	stCheckAudio(t, pcm)
}

// TestIntroExport 默认不写文件。INTRO_PCM 指定输出文件路径时才会创建或覆盖它。
// 格式为裸 PCM，22050 Hz，单声道，16 位有符号整数，小端序，共 441000 字节。
func TestIntroExport(t *testing.T) {
	path := os.Getenv("INTRO_PCM")
	if path == "" {
		t.Skip("未设置 INTRO_PCM，跳过开场音频导出")
	}
	pcm := stIntroSamples()
	if stRate != 22050 || len(pcm) != 220500 {
		t.Fatal("开场音频长度或采样率不符，取消导出")
	}
	raw := make([]byte, len(pcm)*2)
	for i, sample := range pcm {
		binary.LittleEndian.PutUint16(raw[i*2:], uint16(sample))
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
}

func BenchmarkSoundtrackRender(b *testing.B) {
	var s Soundtrack
	s.SetMode("game")
	buf := make([]int16, 320)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.Render(buf)
	}
}
