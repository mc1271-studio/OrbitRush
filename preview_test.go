//go:build !windows

package main

import (
	"encoding/binary"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/image/draw"
)

// TestPreviewVideo 使用测试飞行员展示新航线、无尽模式和旗舰战。仅在设置 PREVIEW_FILE
// 时写出视频，需要 FFmpeg 的 libx264 和 AAC 编码器，不需要窗口或音频设备。
// PREVIEW_FILE="$PWD/OrbitRush.mp4" go test -run '^TestPreviewVideo$' -count=1 -v
func TestPreviewVideo(t *testing.T) {
	out := os.Getenv("PREVIEW_FILE")
	if out == "" {
		t.Skip("未设置 PREVIEW_FILE，跳过引擎画面导出")
	}
	if !filepath.IsAbs(out) || !strings.EqualFold(filepath.Ext(out), ".mp4") {
		t.Fatal("PREVIEW_FILE 必须是 MP4 文件的绝对路径")
	}
	dir := t.TempDir()
	video := filepath.Join(dir, "video.mp4")
	pcm := filepath.Join(dir, "sound.s16le")
	audio, err := os.Create(pcm)
	if err != nil {
		t.Fatal(err)
	}
	defer audio.Close()

	// 逐帧送入编码器，避免写出数 GB 的原始图像。第二步只复用视频流，不再压缩。
	encoder := exec.Command("ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error",
		"-f", "rawvideo", "-pixel_format", "rgba", "-video_size", "1280x720",
		"-framerate", "30", "-i", "pipe:0", "-an",
		"-vf", "scale=in_range=full:out_range=tv:out_color_matrix=bt709,format=yuv420p",
		"-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709",
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "16", "-pix_fmt", "yuv420p", video)
	encoder.Stderr = os.Stderr
	pipe, err := encoder.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := encoder.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if encoder.ProcessState == nil {
			pipe.Close()
			encoder.Process.Kill()
			encoder.Wait()
		}
	}()

	previous := offlineTrack
	defer func() { offlineTrack = previous }()
	offlineTrack = new(Soundtrack)
	g := newTestGame()
	g.enter(Intro)
	screen := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	const samplesPerFrame = stRate / 30
	var samples [samplesPerFrame]int16
	var raw [samplesPerFrame * 2]byte
	total := 0

	// 每帧执行两次 60 Hz 的逻辑更新。其间分别合成 367 和 368 个采样点，
	// 使音效精确跟随按键与碰撞。预跑时只省略画面和输出，仍推进音乐时钟。
	segment := func(scene, frames int, record, enterNext bool) {
		t.Helper()
		for i := 0; i < frames; i++ {
			if g.scene != scene {
				t.Fatalf("第 %d 帧场景异常，应该为 %d，得到 %d", total, scene, g.scene)
			}
			if record {
				im := g.Draw()
				if im.Bounds() != screen.Bounds() {
					// 片头原始尺寸为 910×512，等比例缩放至预览窗口并居中。
					w, h := im.Bounds().Dx(), im.Bounds().Dy()
					scale := min(1280.0/float64(w), 720.0/float64(h))
					w, h = int(float64(w)*scale+.5), int(float64(h)*scale+.5)
					rect := image.Rect(0, 0, w, h).Add(image.Pt((1280-w)/2, (720-h)/2))
					draw.ApproxBiLinear.Scale(screen, rect, im, im.Bounds(), draw.Src, nil)
					im = screen
				}
				if _, err := pipe.Write(im.Pix); err != nil {
					t.Fatalf("第 %d 帧写入失败: %v", total, err)
				}
			}
			for k := 0; k < 2; k++ {
				offlineTrack.Render(samples[k*samplesPerFrame/2 : (k+1)*samplesPerFrame/2])
				in := Input{X: -1, Y: -1}
				if scene == Flight {
					in = pilot(&g.run)
				} else if enterNext && i == frames-1 && k == 1 {
					in = press(13)
				}
				g.Update(in)
			}
			if record {
				for j, sample := range samples {
					binary.LittleEndian.PutUint16(raw[2*j:], uint16(sample))
				}
				if _, err := audio.Write(raw[:]); err != nil {
					t.Fatal(err)
				}
				total++
			}
		}
	}

	// 仅填充测试飞行员的本局数据。newTestGame 没有存档路径。
	g.CreditsG = 1500
	for i := 0; i < 3; i++ {
		g.Record[g.Difficulty][i] = Record{Runs: 1, Wins: 1, Medals: 3}
	}
	segment(Intro, 300, true, false)
	segment(Home, 75, true, false)
	g.act(3, 1)
	for i := 0; i < 6; i++ {
		if i > 0 {
			g.act(1, 1)
			g.act(4, 1)
		}
		segment(Hangar, 33, true, false)
		if i > 0 {
			g.act(2, 1)
			g.act(5, 1)
		}
	}
	g.act(6, 1)
	g.act(0, 1)
	g.act(4, 1)
	segment(Choose, 87, true, true)
	segment(Flight, 240, false, false)
	segment(Flight, 180, true, false)

	// 各段都从航线起点按正常规则飞到剪辑点。前三次切换保持音乐时钟连续。
	for _, clip := range []struct{ level, plane, paint, mode, preroll, duration int }{
		{4, 1, 2, Campaign, 420, 180},
		{5, 3, 1, Campaign, 600, 180},
		{0, 4, 3, Infinite, 780, 150},
		{5, 2, 4, Campaign, 1460, 120},
	} {
		g.Level, g.Plane, g.Paint, g.mode = clip.level, clip.plane, clip.paint, clip.mode
		offlineTrack = new(Soundtrack)
		g.start()
		segment(Flight, clip.preroll, false, false)
		if clip.preroll == 1460 && !g.run.Boss.active() {
			t.Fatal("旗舰未进入战斗")
		}
		segment(Flight, clip.duration, true, false)
	}
	// 仅预览普通结局的开场，隐藏结局留给玩家自行探索。
	for j := 0; j < 1200 && g.scene == Flight; j++ {
		offlineTrack.Render(samples[:stRate/60])
		g.Update(pilot(&g.run))
	}
	if g.scene != Ending || g.film != 0 {
		t.Fatal("未进入普通结局")
	}
	segment(Ending, 90, true, false)
	g.enter(Home)
	g.act(7, 1)
	segment(Credits, 60, true, false)
	if total != 1620 {
		t.Fatalf("录制帧数异常 %d", total)
	}
	if err := audio.Close(); err != nil {
		t.Fatal(err)
	}
	if err := pipe.Close(); err != nil {
		t.Fatal(err)
	}
	if err := encoder.Wait(); err != nil {
		t.Fatal(err)
	}

	// 在目标目录内先封装临时文件，完整写入后才替换指定的输出文件。
	temp, err := os.CreateTemp(filepath.Dir(out), ".preview-*.mp4")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(temp.Name())
	if err := temp.Close(); err != nil {
		t.Fatal(err)
	}
	mux := exec.Command("ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-y",
		"-i", video, "-f", "s16le", "-ar", "22050", "-ac", "1", "-i", pcm,
		"-map", "0:v:0", "-map", "1:a:0", "-c:v", "copy", "-c:a", "aac",
		"-af", "afade=t=out:st=53.6:d=0.4", "-b:a", "96k", "-movflags", "+faststart", temp.Name())
	if msg, err := mux.CombinedOutput(); err != nil {
		t.Fatalf("音视频封装失败: %v %s", err, msg)
	}
	if err := os.Rename(temp.Name(), out); err != nil {
		t.Fatal(err)
	}
	t.Logf("导出 %d 帧，%d 个单声道采样点，输出至 %s", total, total*samplesPerFrame, out)
}
