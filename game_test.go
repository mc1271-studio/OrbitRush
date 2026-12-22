package main

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func press(key int) Input {
	in := Input{X: -1, Y: -1}
	in.Press[key] = true
	return in
}
func newTestGame() *Game {
	return &Game{Profile: Profile{Difficulty: 1}, frames: splitIntro(), lastIntro: -1, mx: -1, my: -1}
}

// 测试飞行员仅读取下一道门的位置并发送普通按键，使用和游戏相同的碰撞规则。
func pilot(r *Run) Input {
	in := Input{X: -1, Y: -1}
	in.Down[32] = true
	if g := r.nextGate(); g != nil {
		d := g.Pos.sub(r.Player).sub(r.Velo.mul(3))
		in.Down['A'] = d.X < -.16
		in.Down['D'] = d.X > .16
		in.Down['W'] = d.Y > .16
		in.Down['S'] = d.Y < -.16
	}
	if b := &r.Boss; b.active() {
		d := b.Pos.sub(r.Player).sub(r.Velo.mul(3))
		in.Down['A'] = d.X < -.22
		in.Down['D'] = d.X > .22
		in.Down['W'] = d.Y > .22
		in.Down['S'] = d.Y < -.22
	}
	if r.Energy >= 100 {
		in.Press['E'] = true
	}
	return in
}
func TestRoutes(t *testing.T) {
	for d := 0; d < 3; d++ {
		for i := 0; i < 6; i++ {
			g := newTestGame()
			g.Level = i
			g.Difficulty = d
			g.start()
			for n := 0; n < 6000 && g.scene == Flight; n++ {
				g.Update(pilot(&g.run))
			}
			r := g.run
			t.Logf("level %d difficulty %d rings %d/%d health %d score %d kills %d", i, d, r.Hits, g.count(), r.HP, r.Score, r.Kills)
			if (i == 2 || i == 5) && !r.Boss.Down {
				t.Error("boss still alive")
			}
			if (g.scene != Result && g.scene != Ending) || !r.Win || g.stats().Wins != 1 || g.stats().Runs != 1 {
				t.Errorf("route %d difficulty %d not completed", i, d)
			}
			g.start()
			for n := 0; n < 6000 && g.scene == Flight; n++ {
				g.Update(Input{})
			}
			if g.scene != Result || g.run.Win || g.stats().Runs != 2 || g.stats().Wins != 1 {
				t.Errorf("idle run should be lost: %d, %d", d, i)
			}
		}
	}
}
func TestScreens(t *testing.T) {
	g := newTestGame()
	if len(g.frames) != 300 {
		t.Fatalf("opening frame count: %d", len(g.frames))
	}
	g.Update(press(13))
	if g.scene != Home {
		t.Fatal("skip")
	}
	g.Update(press(13))
	if g.scene != Choose {
		t.Fatal("choose")
	}
	g.Update(press(13))
	if g.scene != Flight {
		t.Fatal("flight")
	}
	g.Blur()
	if g.scene != Pause {
		t.Fatal("auto-pause")
	}
	g.Update(press(27))
	if g.scene != Flight {
		t.Fatal("resume")
	}
	g.Update(press('P'))
	g.Update(press(40))
	g.Update(press(40))
	g.Update(press(13))
	if g.scene != Home {
		t.Fatal("return to menu")
	}
	g.path = filepath.Join(t.TempDir(), "dir", "pilot.json")
	g.save()
	g.save()
	if _, err := os.Stat(g.path); err != nil || g.saveError {
		t.Fatal("save")
	}
	for _, h := range []bool{false, true} {
		g.HD = h
		for i := Intro; i <= Result; i++ {
			g.enter(i)
			im := g.Draw()
			if im == nil {
				t.Fatalf("scene %d failed", i)
			}
			if i > Intro && im.Bounds().Dy() != map[bool]int{false: 720, true: 1080}[h] {
				t.Fatalf("wrong resolution")
			}
		}
	}
}
func TestDamage(t *testing.T) {
	r := newRun(Profile{})
	r.hurt()
	r.hurt()
	if r.HP != 7 {
		t.Fatal("invul")
	}
	r.Invul = 0
	r.Shield = 5
	r.hurt()
	if r.HP != 7 {
		t.Fatal("shield")
	}
}
func TestExport(t *testing.T) {
	dir := os.Getenv("RENDER_DIR")
	if dir == "" {
		t.Skip("set RENDER_DIR to export scenes")
	}
	g := newTestGame()
	g.HD = os.Getenv("HD") != ""
	save := func(name string) {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, g.Draw()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
	g.age = 410
	save("intro")
	g.clock = 3
	for _, i := range []int{Home, Choose, Settings, Guide, Stats, Pause} {
		g.enter(i)
		save(fmt.Sprintf("screen%d", i))
	}
	for i := 0; i < 6; i++ {
		g.Level = i
		g.start()
		for n := 0; g.scene == Flight && n < 5000; n++ {
			g.Update(pilot(&g.run))
			if n == 120 || n == 235 || n == 552 || n == 907 || (i == 2 && n == 2602) {
				save(fmt.Sprintf("stage%d-%04d", i, n))
			}
		}
		save(fmt.Sprintf("report%d", i))
	}
}
func BenchmarkFlight(b *testing.B) {
	g := newTestGame()
	g.HD = os.Getenv("HD") != ""
	g.Level = 2
	g.start()
	for i := 0; i < 518; i++ {
		g.Update(pilot(&g.run))
	}
	g.Draw()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.Draw()
	}
}
func BenchmarkHome(b *testing.B) {
	g := newTestGame()
	g.HD = os.Getenv("HD") != ""
	g.enter(Home)
	g.Draw()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.clock++
		g.Draw()
	}
}
func BenchmarkIntro(b *testing.B) {
	g := newTestGame()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		g.age = (i % 300) * 2
		g.Draw()
	}
}
