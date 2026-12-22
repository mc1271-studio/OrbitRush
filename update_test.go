package main

import (
	"encoding/json"
	"fmt"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveUpgrade(t *testing.T) {
	old := []byte(`{"Record":[[{"Runs":2,"Wins":1,"Best":7020,"Medals":2}],[{},{"Medals":3}],[{},{},{"Medals":1}]],"HD":true,"Difficulty":2,"Paint":2,"Level":2}`)
	var a, b Profile
	if !decodeProfile(old, &a) || a.stars() != 6 || a.CreditsG != 150 || !a.HD || a.Difficulty != 2 || a.Paint != 2 || a.Record[0][0].Best != 7020 {
		t.Fatalf("migration: %+v", a)
	}
	a.CreditsG = 2
	data, _ := json.Marshal(a)
	if !decodeProfile(data, &b) || a != b {
		t.Fatal("repeat migration")
	}
}
func TestEconomy(t *testing.T) {
	g := newTestGame()
	g.peek = 1
	g.CreditsG = 500
	g.shop(0)
	if g.Plane != 0 || g.CreditsG != 500 {
		t.Fatal("paid before unlock")
	}
	for i := 0; i < 4; i++ {
		g.Record[1][i].Medals = 3
	}
	g.shop(0)
	g.shop(0)
	if g.Plane != 1 || g.CreditsG != 425 {
		t.Fatal("ship double charge")
	}
	for i := 0; i < 4; i++ {
		g.shop(1)
	}
	if g.Rank[1] != 3 || g.stars() != 12 || g.maxHP() != 6 || g.cadence() != 9 {
		t.Fatal("upgrade")
	}
	g.tint = 5
	g.shop(2)
	g.shop(2)
	if g.Paint != 5 || g.CreditsG != 365 || !g.Colors[5] {
		t.Fatal("livery")
	}
}
func TestSurvival(t *testing.T) {
	for d := range 3 {
		g := newTestGame()
		g.mode = Infinite
		g.Difficulty = d
		g.start()
		for n := 0; n < 10000 && g.scene == Flight; n++ {
			g.Update(Input{})
		}
		if g.scene != Result || g.run.Win || g.stats().Runs != 0 {
			t.Fatal("expected endless loss")
		}
		g.start()
		var visited [6]bool
		for n := 0; n < 23000 && g.scene == Flight; n++ {
			g.Update(pilot(&g.run))
			visited[g.currentMap()] = true
			if len(g.run.Objects) > 100 {
				t.Fatal("unbounded growth")
			}
		}
		if g.run.Passed < 65 {
			t.Fatalf("endless ended after %d rings", g.run.Passed)
		}
		for _, v := range visited {
			if !v {
				t.Fatal("not all sectors visited")
			}
		}
		if g.scene == Flight {
			g.Update(press('P'))
			g.Update(press(40))
			g.Update(press(13))
		}
		if g.scene != Result || g.InfiniteRecord[d].Best == 0 || g.InfiniteRecord[d].Runs != 2 {
			t.Fatal("cashout")
		}
	}
}
func TestThreeEndings(t *testing.T) {
	for id := 0; id <= 2; id++ {
		g := newTestGame()
		g.Level = 5
		if id == 1 {
			g.Level = 2
		}
		if id == 2 {
			g.Fragments = 31
		}
		g.start()
		g.run.Hits = g.count()
		g.run.Found = true
		g.run.Boss.Down = id != 1
		g.finish()
		if g.scene != Ending || g.film != id || g.Films != 1<<id {
			t.Fatal("wrong cinematic")
		}
		for _, age := range []int{60, 280, 410, 599} {
			g.age = age
			g.Draw()
		}
		g.Update(press(13))
		if g.scene != Result {
			t.Fatal("skip film")
		}
		old := g.CreditsG
		g.enter(Archive)
		g.act(id, 1)
		g.Update(press(13))
		if g.scene != Archive || g.CreditsG != old {
			t.Fatal("film replay")
		}
	}
}
func TestUITranslations(t *testing.T) {
	for _, row := range strings.Split(strings.TrimSpace(dictionary), "\n") {
		s := strings.Split(row, "\t")
		if len(s) != len(languages)+1 {
			t.Fatalf("translations %v", s)
		}
		for lang := range languages {
			if tr(lang, s[0]) == "" || strings.Count(s[lang+1], "%") != strings.Count(s[1], "%") {
				t.Fatal(row)
			}
		}
	}
}
func TestUpdateScreens(t *testing.T) {
	dir := os.Getenv("EXTRA_RENDER")
	if dir == "" {
		t.Skip("EXTRA_RENDER names the optional JPEG inspection folder")
	}
	g := newTestGame()
	g.CreditsG = 1271
	for i := 0; i < 3; i++ {
		g.Record[1][i] = Record{4, 3, 8300, 3 - i}
	}
	for lang := range languages {
		g.Lang = lang
		g.Level = 0
		g.Plane = 0
		g.Paint = 0
		g.HD = os.Getenv("HD") != ""
		save := func(k string) {
			out, err := os.Create(filepath.Join(dir, fmt.Sprintf("%d-%s.jpg", lang, k)))
			if err != nil {
				t.Fatal(err)
			}
			if err = jpeg.Encode(out, g.Draw(), &jpeg.Options{Quality: 94}); err != nil {
				t.Fatal(err)
			}
			out.Close()
		}
		g.enter(Home)
		save("home")
		g.enter(Choose)
		g.page = 1
		save("choose")
		g.enter(Hangar)
		g.peek = 5
		g.tint = 4
		save("garage")
		g.enter(Guide)
		save("guide")
		g.enter(Stats)
		save("stats")
		g.enter(Settings)
		save("settings")
		g.enter(Credits)
		save("credits")
		g.openLobby()
		save("lan")
		g.enter(Home)
		g.mode = Infinite
		g.Level = 3
		g.start()
		for i := 0; i < 540; i++ {
			g.Update(pilot(&g.run))
		}
		save("endless")
		g.mode = Campaign
		g.film = 1
		g.enter(Ending)
		g.age = 333
		save("film")
	}
}

// 通过普通按键实际飞完 6 条航线，验证隐藏结局所需晶片可以带回。
func TestEndingRoutesWithPilot(t *testing.T) {
	g := newTestGame()
	g.Difficulty = 0
	for i := 0; i < 6; i++ {
		g.Level = i
		g.start()
		for n := 0; n < 7500 && g.scene == Flight; n++ {
			r := &g.run
			in := pilot(r)
			for _, o := range r.Objects {
				if o.Dead || o.Kind != Shard || o.Pos.Z-r.Distance > 9.6 {
					continue
				}
				d := o.Pos.sub(r.Player).sub(r.Velo.mul(3))
				in.Down['A'] = d.X < -.14
				in.Down['D'] = d.X > .14
				in.Down['W'] = d.Y > .14
				in.Down['S'] = d.Y < -.14
			}
			if i == 2 && r.Boss.active() {
				in.Down[32] = false
			}
			g.Update(in)
		}
		t.Logf("route %d: win=%v shards=%06b film=%d", i+1, g.run.Win, g.Fragments, g.film)
		if !g.run.Win || !g.run.Found {
			t.Fatal("route or shard unreachable by the pilot")
		}
	}
	if g.Films&6 != 6 {
		t.Fatalf("missing secret films: %d", g.Films)
	}
}
