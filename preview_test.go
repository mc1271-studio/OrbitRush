//go:build !windows

package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 以实机的机体网格、相机和几何光效为预告片制作开头及片尾两个专属镜头。
func trailerHero(g *Game, i int, outro bool) {
	e := &g.e
	e.resize(720)
	g.ui.Engine = e
	phase := float64(i) / 30
	zoom := filmEase(phase * .8)
	level, plane, paint := 0, 8, 17
	if outro {
		level, plane, paint = 5, 6, 10
	}
	z := float64(i) * .54
	e.begin(g.art.sky(level, e.h), pose(V{0, 8, z}, 0, 0, 0), 692, 640, 364, level)
	e.city(z, level, true)
	e.cx = 914
	ship := pose(V{0, 8.25 + .21*sin(phase*2), z + 7.46 + 2.33*zoom}, .98-.21*phase, .29+.08*cos(2*phase), -.28+.06*sin(1.5*phase))
	g.filmJet(plane, paint, ship, 4.8)
	e.finish()
	e.polish(280, 100, 1250, 692)
	shadeLeft(e.px, 1280, 720, 812)
	u := &g.ui
	titleX := 76 - int((1-filmEase(phase*2.4))*110)
	u.logo(78, 110)
	u.typeAt(titleX, 253, 94, white, 0xbadfff, "ORBIT", -1, .185)
	u.typeAt(titleX, 353, 94, cyan, 0x2095ff, "RUSH", -1, .185)
	u.box(77, 427, 430, 2, 0x406397, 186)
	u.box(77, 427, int(430*filmEase(phase*1.8)), 2, cyan, 254)
	sub := "WORLD    /    1.2"
	if g.Lang == 0 {
		sub = "星环疾航    /    1.2"
	}
	u.typeAt(78, 469, 32, white, white, sub, -1, .076)
	if outro {
		label := "SOURCE CODE   /   GITHUB"
		if g.Lang == 0 {
			label = "公开源码   /   GitHub"
		}
		u.text(78, 555, 21, cyan, label)
		u.text(78, 606, 23, white, "github.com/mc1271-studio/OrbitRush")
	} else {
		u.text(78, 550, 20, cyan, "WINDOWS   /   X64")
	}
}

// 与背景音乐同步的斜切转场。仅保留上一段的最后一帧，视频帧流式交给编码器。
func trailerCut(u *UI, last []uint32, i int) {
	if i >= 9 {
		return
	}
	x := float64(i+1) * 187
	for row := 0; row < 720; row++ {
		p := int(x - .4*float64(row))
		left := max(0, min(1280, p))
		off := row * 1280
		copy(u.px[off+left:off+1280], last[off+left:off+1280])
		u.span(row, float64(p-32), float64(p-11), 0x0da3fe, 179)
		u.span(row, float64(p-3), float64(p+6), cyan, 255)
	}
}

// 角标避开游戏仪表和操作按钮。联机演示始终标明本地模拟。
func trailerTag(u *UI, x, y, width int, text string, i, frames int) {
	if text == "" {
		return
	}
	space := min(width, u.mask(text, 25).Rect.Dx()+50)
	if x > 350 {
		x += (width - space) / 2
	}
	width = space
	x -= int(51 * (1 - filmEase(float64(i)/13)))
	u.tile(x, y, width, 52, 8, 0x04102c, 231)
	u.box(x+1, y+8, 4, 36, cyan, 256)
	u.fit(x+21, y+24, 25, width-38, white, text, -1)
	u.box(x+9, y+49, int(float64(width-18)*float64(i+1)/float64(frames)), 2, cyan, 239)
}

func previewBot(g *Game, k, step int) {
	in := pilot(&g.run)
	if k%3 == 0 {
		in.Down[32] = step%210 > 120
	}
	if (step+13*k)%97 < 5*k {
		in.Down['W'], in.Down['S'] = false, false
		in.Down['A'], in.Down['D'] = false, false
	}
	g.Update(in)
}

// TestPreviewVideo 导出 1.2 版双语预告片。默认中文，设置 PREVIEW_LANG=en 导出英文。仅在设置 PREVIEW_FILE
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
		"-c:v", "libx264", "-preset", "faster", "-threads", "3", "-crf", "16", "-pix_fmt", "yuv420p", video)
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

	// 无路径的本地测试角色，不读写个人存档，不访问线上接口。
	previous := offlineTrack
	defer func() { offlineTrack = previous }()
	g := newTestGame()
	if strings.EqualFold(os.Getenv("PREVIEW_LANG"), "en") {
		g.Lang = 2
	}
	trCaption := func(zh, en string) string {
		if g.Lang == 2 {
			return en
		}
		return zh
	}
	g.CreditsG = 1271
	for i := range g.Record[1] {
		g.Record[1][i] = Record{Runs: 1, Wins: 1, Medals: 3}
	}
	for i := range g.Unlocked {
		g.Unlocked[i] = true
	}
	for i := range g.Colors {
		g.Colors[i] = true
	}
	g.desk.user = PilotInfo{ID: "demo0", Name: "Nova", Avatar: 9}
	music, fx := new(Soundtrack), new(Soundtrack)
	music.SetMode("game")
	fx.SetMode("pause")
	const samplesPerFrame = stRate / 30
	var samples, tones [samplesPerFrame]int16
	var raw [samplesPerFrame * 2]byte
	total := 0
	last := make([]uint32, 1280*720)
	type hook func(i int)
	// 每秒 30 帧画面，始终按每秒 60 次计算物理。只为剪辑跳过预跑画面。
	segment := func(frames int, draw hook, step hook) {
		t.Helper()
		if total > 0 {
			fx.tone(false, stAir, 0, stRate/3, 225, 88, .35)
			fx.tone(false, stBass, 0, stRate/4, 119, 36, .24)
		} else {
			fx.Play("boost")
		}
		for i := 0; i < frames; i++ {
			draw(i)
			if total > 0 && i < 9 {
				trailerCut(&g.ui, last, i)
			}
			if i == frames-1 {
				copy(last, g.e.px)
			}
			if _, err := pipe.Write(g.e.out.Pix); err != nil {
				t.Fatalf("第 %d 帧写入失败 %v", total, err)
			}
			if total == 1260 {
				for j, note := range []int{50, 57, 62, 66, 69, 76, 81} {
					music.note(false, stBell, j*1450, stRate*3, note, .13)
				}
			}
			for k := 0; k < 2; k++ {
				offlineTrack = fx
				if step != nil {
					step(2*i + k)
				}
				offlineTrack = nil
				fx.SetMode("pause")
				fx.Render(samples[k*samplesPerFrame/2 : (k+1)*samplesPerFrame/2])
			}
			music.Render(tones[:])
			for j, v := range tones {
				mix := float64(v)*1.17 + float64(samples[j])*.54
				binary.LittleEndian.PutUint16(raw[2*j:], uint16(int16(clamp(mix, -31900, 31900))))
			}
			if _, err := audio.Write(raw[:]); err != nil {
				t.Fatal(err)
			}
			total++
		}
	}
	fly := func(level, plane, paint, mode, lead, frames int, caption string) {
		t.Helper()
		g.closeOnline()
		g.Level, g.Plane, g.Paint, g.mode = level, plane, paint, mode
		g.start()
		for j := 0; j < 2*lead; j++ {
			g.Update(pilot(&g.run))
		}
		segment(frames, func(i int) {
			if g.scene != Flight {
				t.Fatalf("unexpected scene at frame %d", total)
			}
			g.Draw()
			if i < 90 {
				trailerTag(&g.ui, 35, 487, 427, caption, i, min(90, frames))
			}
		}, func(j int) { g.Update(pilot(&g.run)) })
	}
	idle := func(j int) { g.Update(Input{X: -1, Y: -1}) }
	// 00–04 秒，直接穿过光环，再转入标题与雷隼的跟拍镜头。
	fly(5, 8, 16, Campaign, 398, 60, "")
	segment(60, func(i int) { g.age = 2 * i; trailerHero(g, i, false) }, nil)
	// 04–11 秒，选择离线或登录，编辑飞行员名片与语言。
	g.Level, g.Plane, g.Paint = 0, 6, 6
	g.enterDesk(Welcome)
	segment(90, func(i int) {
		g.selected = []int{0, 1, 2, 3, 4}[i/18]
		if i%18 == 0 {
			fx.Play("click")
		}
		g.Draw()
		trailerTag(&g.ui, 725, 537, 455, trCaption("无需登录，立即起飞", "Fly without signing in"), i, 90)
	}, idle)
	g.enterDesk(ProfilePage)
	g.desk.name = ""
	segment(60, func(i int) {
		g.Draw()
		trailerTag(&g.ui, 392, 591, 496, trCaption("选择你的飞行员头像", "Pick your pilot avatar"), i, 60)
	}, func(j int) {
		in := Input{X: -1, Y: -1}
		if j >= 13 && j < 49 && (j-13)%9 == 0 {
			in.Chars = []uint16{uint16("Nova"[(j-13)/9])}
			fx.Play("click")
		}
		if j == 52 {
			in.Press[40] = true
		}
		if j == 59 || j == 80 || j == 98 {
			in.Press[37] = true
		}
		g.Update(in)
	})
	g.desk.user.Name, g.desk.user.Avatar = g.desk.name, g.desk.avatar
	g.openLanguages()
	segment(60, func(i int) {
		g.selected = min([]int{0, 2, 5, 5, 8, 13}[i/10], len(languages)-1)
		g.Draw()
	}, idle)
	// 11–21 秒，使用同一游戏的 8 个实例和内存通道，不建立网络连接。
	// 大厅、发车事件、积分和竞速画面通过正式程序中的状态处理器绘制。
	demo := trCaption("八人竞速    /    本地模拟演示", "Multiplayer   /   Local simulation")
	badge := func() { g.ui.tile(871, 115, 375, 42, 8, ink, 244); g.ui.fit(1058, 136, 19, 350, amber, demo, 0) }
	g.Level, g.Plane, g.Paint = 3, 6, 10
	g.enterDesk(WorldPage)
	segment(60, func(i int) {
		g.selected = 2
		if i > 45 {
			g.selected = 3
		}
		g.Draw()
		badge()
	}, func(j int) {
		if j == 31 || j == 58 || j == 82 {
			g.deskAction(2, 1)
		}
		idle(j)
	})
	people := []PilotInfo{g.desk.user}
	var squad []*Game
	for k, name := range []string{"Finn", "Zuri", "Kite", "Mira", "Rio", "Vega", "Luna"} {
		a := newTestGame()
		a.Level, a.mode, a.Difficulty = g.Level, Duel, g.Difficulty
		a.Plane, a.Paint = []int{0, 9, 5, 8, 7, 1, 4}[k], []int{8, 16, 5, 11, 15, 7, 9}[k]
		a.start()
		squad = append(squad, a)
		people = append(people, PilotInfo{ID: fmt.Sprintf("demo%d", k+1), Name: name, Avatar: []int{1, 3, 5, 2, 7, 10, 11}[k]})
	}
	g.enterDesk(SearchPage)
	a := &openRace{incoming: make(chan raceEnvelope, 180), outgoing: make(chan RaceState, 1)}
	g.netRace = a
	segment(90, func(i int) {
		if i%8 == 0 || i%30 == 0 {
			n := min(8, 2+i/8)
			a.incoming <- raceEnvelope{Type: "lobby", Players: people[:n], Seconds: 3 - i/30}
			g.pollOnline()
			if i%8 == 0 && n < 8 {
				fx.Play("click")
			}
		}
		g.Draw()
		badge()
	}, idle)
	a.incoming <- raceEnvelope{Type: "start", Players: people}
	g.pollOnline()
	if g.scene != Flight || len(a.roster) != 8 {
		t.Fatal("local race simulation")
	}
	squadStep := func(step int) {
		track := offlineTrack
		offlineTrack = nil
		for k, p := range squad {
			previewBot(p, k+1, step)
			if step%6 == 0 {
				a.incoming <- raceEnvelope{Type: "state", State: p.localSnapshot(), ID: people[k+1].ID}
			}
		}
		offlineTrack = track
		g.Update(pilot(&g.run))
	}
	for z := 0; z < 542; z++ {
		squadStep(z)
	}
	segment(150, func(i int) {
		g.Draw()
		// 本地回放没有往返延迟读数，使用 LOCAL 避免将其误认为实测值。
		g.ui.box(199, 115, 75, 20, ink, 256)
		g.ui.right(265, 125, 13, muted, "LOCAL")
		badge()
	}, func(j int) { squadStep(542 + j) })
	g.closeOnline()
	// 21–29 秒，实际机库的旋转视角及可点击色卡。
	g.Level = 0
	g.enter(Hangar)
	for k := 0; k < 4; k++ {
		g.peek = 6 + k
		g.tint = []int{10, 7, 16, 14}[k]
		g.age = 9 + k*12
		g.selected = 4
		segment(60, func(i int) {
			if i == 30 {
				sw := paintSwatch([]int{8, 11, 17, 15}[k])
				g.menuInput(Input{X: sw.x + 7, Y: sw.y + 9, Click: true})
				fx.Play("click")
			}
			g.Draw()
			trailerTag(&g.ui, 619, 99, 478, trCaption("10 架战机    /    18 款涂装", "10 jets    /    18 liveries"), i+60*k, 240)
		}, idle)
	}
	// 29–40 秒，无限飞行、穿越峡谷、决战旗舰。全部通过正常碰撞判定。
	fly(4, 9, 17, Infinite, 535, 120, trCaption("躲避激光，挑战无限飞行", "Dodge lasers in Endless flight"))
	fly(1, 7, 11, Campaign, 309, 90, trCaption("穿越六条航线", "Race across six routes"))
	fly(5, 8, 13, Campaign, 1475, 120, trCaption("锁定目标，迎战旗舰", "Take on the flagship"))
	if !g.run.Boss.Down {
		t.Fatal("flagship still active")
	}
	// 40–46 秒，普通结局的一小段与项目主页，不展示隐藏结局。
	for j := 0; j < 1200 && g.scene == Flight; j++ {
		g.Update(pilot(&g.run))
	}
	if g.scene != Ending || g.film != 0 {
		t.Fatal("ordinary ending required")
	}
	for j := 0; j < 215; j++ {
		idle(j)
	}
	segment(60, func(i int) {
		g.cinema()
		trailerTag(&g.ui, 392, 581, 496, trCaption("解锁隐藏结局", "Find the hidden endings"), i, 60)
	}, idle)
	segment(120, func(i int) {
		g.age = 2 * i
		trailerHero(g, i, true)
		if i >= 105 {
			g.ui.box(0, 0, 1280, 720, 0x03091b, (i-104)*17)
		}
	}, nil)
	if total != 1380 {
		t.Fatalf("recorded %d frames", total)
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
		"-af", "afade=t=out:st=44.4:d=1.6", "-b:a", "128k", "-movflags", "+faststart", temp.Name())
	if msg, err := mux.CombinedOutput(); err != nil {
		t.Fatalf("音视频封装失败: %v %s", err, msg)
	}
	if err := os.Rename(temp.Name(), out); err != nil {
		t.Fatal(err)
	}
	t.Logf("导出 %d 帧，%d 个单声道采样点，输出至 %s", total, total*samplesPerFrame, out)
}
