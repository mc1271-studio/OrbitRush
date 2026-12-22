package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func TestGuestFlow(t *testing.T) {
	g := newTestGame()
	g.path = filepath.Join(t.TempDir(), "pilot.json")
	g.setupDesk()
	g.firstVisit = true
	g.Update(press(13))
	if g.scene != Welcome {
		t.Fatal("startup")
	}
	g.deskAction(4, 1)
	g.Update(press(46))
	g.Update(Input{Chars: utf16.Encode([]rune("Pilot MC 王"))})
	if g.desk.name != "Pilot MC 王" {
		t.Fatal(g.desk.name)
	}
	g.Update(press(13))
	if g.logged() || g.desk.user.Name != "Pilot MC 王" {
		t.Fatal(g.desk.user)
	}
	g.Update(press(13))
	if g.scene != Home {
		t.Fatal("offline")
	}
	g.act(2, 1)
	if g.scene != Network || g.desk.job != nil {
		t.Fatal("offline must allow LAN without logging in")
	}
	g.enter(Home)
	g.act(11, 1)
	if g.scene != Welcome || g.netRace != nil {
		t.Fatal("public requires sign-in")
	}
}
func TestSaveChoice(t *testing.T) {
	for _, local := range []bool{true, false} {
		g := newTestGame()
		g.path = filepath.Join(t.TempDir(), "pilot.json")
		g.setupDesk()
		g.CreditsG = 100
		cache := filepath.Join(filepath.Dir(g.path), "accounts", "test.json")
		if !writePrivate(cache, pilotFile{1, true, Profile{Format: 2, CreditsG: 42}}) {
			t.Fatal("local")
		}
		b, _ := json.Marshal(Profile{Format: 2, CreditsG: 687})
		g.attachUser(CloudReply{PilotInfo: PilotInfo{"test", "Demo", 5}, Token: "not-live", Revision: 2, Save: b})
		if !g.desk.conflict || g.scene != ConflictPage || g.CreditsG != 42 {
			t.Fatal("conflict")
		}
		g.resolveSave(local)
		if g.desk.dirty != local || g.CreditsG != map[bool]int{true: 42, false: 687}[local] {
			t.Fatal("choice")
		}
		files, _ := filepath.Glob(cache + ".*.bak")
		if len(files) != 1 {
			t.Fatal("backup")
		}
		if _, err := os.Stat(g.path); !os.IsNotExist(err) {
			t.Fatal("overwrite guest")
		}
	}
}
func TestNetworkScreens(t *testing.T) {
	g := newTestGame()
	g.setupDesk()
	for _, lang := range []int{0, 2, 5} {
		if lang >= len(languages) {
			continue
		}
		g.Lang = lang
		for _, scene := range []int{Welcome, Home, EmailPage, ProfilePage, PilotHub, LanguagePage, WorldPage, LetterPage, ConflictPage, PlayersPage, OrbitPage, ImportPage, ServicePage, SwitchPage} {
			g.enterDesk(scene)
			g.clock = 32
			g.desk.services = ServiceFlags{OK: true, Orbit: true}
			g.desk.syncStatus = "synced"
			im := g.Draw()
			if p := os.Getenv("SCREEN_DIR"); p != "" {
				f, e := os.Create(filepath.Join(p, fmt.Sprintf("s%02d-%02d.jpg", lang, scene)))
				if e != nil {
					t.Fatal(e)
				}
				if jpeg.Encode(f, im, &jpeg.Options{Quality: 93}) != nil {
					t.Fatal("save")
				}
				f.Close()
			}
		}
	}
}

// This test uses an isolated Worker fixture. No headers, emails, or player data are
// transmitted outside the loopback adapter. See cloud/test-client.sh.
func TestWorkerClients(t *testing.T) {
	log := os.Getenv("ORBIT_FIXTURE_LOG")
	if log == "" {
		t.Skip("local Miniflare not requested")
	}
	old := serviceOrigin
	serviceOrigin = "http://127.0.0.1:18771"
	defer func() { serviceOrigin = old }()
	var pilots []*Game
	wait := func(ok func() bool) {
		until := time.Now().Add(16 * time.Second)
		for !ok() {
			if time.Now().After(until) {
				for _, g := range pilots {
					t.Log(g.scene, g.notice, g.status(), g.desk.jobLabel)
				}
				t.Fatal("fixture timeout")
			}
			for _, g := range pilots {
				g.pollCloud()
				if g.netRace != nil {
					g.pollOnline()
				}
			}
			time.Sleep(4 * time.Millisecond)
		}
	}
	for i := 0; i < 8; i++ {
		g := newTestGame()
		g.Format = 2
		g.CreditsG = i * 10
		g.path = filepath.Join(t.TempDir(), "pilot.json")
		g.setupDesk()
		pilots = append(pilots, g)
		g.enterDesk(EmailPage)
		email := fmt.Sprintf("player%d@example.test", i)
		g.desk.email = email
		g.deskAction(1, 1)
		wait(func() bool { return g.desk.job == nil })
		data, _ := os.ReadFile(log)
		hit := regexp.MustCompile("TEST OTP " + regexp.QuoteMeta(email) + " ([0-9]{6})").FindStringSubmatch(string(data))
		if len(hit) != 2 {
			t.Fatal("mail", i, g.notice)
		}
		g.desk.code = hit[1]
		g.deskAction(3, 1)
		wait(func() bool { return g.desk.job == nil })
		if !g.logged() {
			t.Fatal("login failed", i, g.notice)
		}
		g.desk.name = fmt.Sprintf("Orbit %d", i)
		g.desk.avatar = i
		g.deskAction(2, 1)
		wait(func() bool { return g.desk.job == nil && !g.desk.dirty })
		if g.desk.user.Name != g.desk.name {
			t.Fatal("profile")
		}
		b, err := os.ReadFile(g.desk.cachePath)
		if err != nil || strings.Contains(string(b), g.desk.token) {
			t.Fatal("cache")
		}
		g.enterDesk(WorldPage)
		g.desk.region = 1
		defer g.closeOnline()
	}
	for _, g := range pilots {
		g.findRace()
	}
	wait(func() bool {
		for _, g := range pilots {
			if g.scene != Flight || len(g.desk.recent) != 7 {
				return false
			}
		}
		return true
	})
	for i, g := range pilots {
		g.run.Score = 100 + i
		g.Paint = 17
		g.Plane = 9
		g.sendOnline()
	}
	wait(func() bool {
		for _, g := range pilots {
			for _, p := range g.netRace.roster {
				if !p.seen || p.show.Score < 100 {
					return false
				}
			}
		}
		return true
	})
	t.Log("8 clients, every cockpit received all seven opponents")
	for _, g := range pilots {
		g.Draw()
		g.run.Hits = g.count()
		g.finish()
	}
	wait(func() bool {
		for _, g := range pilots {
			for _, p := range g.netRace.roster {
				if !p.show.Done {
					return false
				}
			}
			if g.desk.dirty {
				return false
			}
		}
		return true
	})
	for _, g := range pilots {
		g.Draw()
		g.closeOnline()
	}
	g := pilots[0]
	g.act(2, 1)
	g.enterDesk(PlayersPage)
	g.deskAction(0, 1)
	g.desk.message = "Example report"
	g.deskAction(1, 1)
	wait(func() bool { return g.desk.job == nil })
	if g.notice != g.t("doneOK") {
		t.Fatal("report", g.notice)
	}
	g.enterDesk(PilotHub)
	g.deskAction(3, 1)
	g.desk.message = "Example feedback"
	g.deskAction(1, 1)
	wait(func() bool { return g.desk.job == nil })
	if g.notice != g.t("doneOK") {
		t.Fatal("feedback", g.notice)
	}
	token := g.desk.token
	r, fail := cloudRequest(context.Background(), "GET", "save", token, nil)
	if fail != "" {
		t.Fatal(fail)
	}
	p, ok := decodeCloud(r.Save)
	if !ok || p.CreditsG != g.CreditsG {
		t.Fatal("save restore")
	}
	p.CreditsG = 3000
	_, fail = cloudRequest(context.Background(), "PUT", "save", token, map[string]any{"revision": r.Revision, "save": p})
	if fail != "" {
		t.Fatal(fail)
	}
	g.CreditsG = 250
	g.save()
	wait(func() bool { return g.desk.conflict })
	g.resolveSave(false)
	if g.CreditsG != 3000 {
		t.Fatal("revision conflict")
	}
	t.Log("feedback captured, report saved, conflict recovered")
}
