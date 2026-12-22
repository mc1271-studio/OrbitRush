package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

// Every instance has a distinct, initially empty account directory. In
// particular, tests never read the real Windows user's encrypted pass.
func newPassTestClient(t *testing.T, credits int) *Game {
	t.Helper()
	g := newTestGame()
	g.path = filepath.Join(t.TempDir(), "pilot.json")
	g.Format, g.CreditsG = 2, credits
	g.setupDesk()
	g.enterDesk(Welcome)
	g.deskAction(7, 1)
	if g.scene != OrbitPage || g.desk.recovery != "" || g.logged() {
		t.Fatal("expected independent guest")
	}
	return g
}

func TestOrbitPassInputCancel(t *testing.T) {
	g := newPassTestClient(t, 31)
	g.deskAction(1, 1)
	g.deskInput(Input{Chars: utf16.Encode([]rune("Aa1- |g!"))})
	if g.scene != ImportPage || g.desk.importKey != "aa1" {
		t.Fatal("hex input normalization")
	}
	g.deskInput(press(13))
	if g.desk.job != nil || g.notice != g.t("orbitInvalid") || g.logged() {
		t.Fatal("invalid input must be rejected locally")
	}
	// Deliver an artificial late reply after Escape. It must not attach an
	// account, write a recovery key or change the active guest.
	job := make(chan cloudResult, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	g.desk.job, g.desk.cancel, g.desk.jobLabel = job, cancel, "busy"
	g.desk.importKey = strings.Repeat("a", 64)
	g.deskInput(press(27))
	if ctx.Err() == nil || g.desk.job != nil || g.desk.jobLabel != "" {
		t.Fatal("Escape did not cancel pending import")
	}
	job <- cloudResult{kind: "orbit-import", data: CloudReply{
		PilotInfo: PilotInfo{ID: "late", Name: "Delayed"}, Token: "late-session", Save: json.RawMessage("null"),
	}}
	g.pollCloud()
	if g.logged() || g.CreditsG != 31 || g.desk.cachePath != "" || g.desk.recovery != "" {
		t.Fatal("late reply replaced the guest")
	}
	if _, e := os.Stat(g.keyPath()); !os.IsNotExist(e) {
		t.Fatal("canceled login wrote a key")
	}
	if g.scene == ImportPage {
		g.deskInput(press(27))
	}
	if g.desk.importKey != "" {
		t.Fatal("leaving the import form retained a key")
	}
}

// Run against the same isolated loopback Worker as TestWorkerClients.
// No third-party login, clipboard, real email, or production URL is used.
func TestWorkerOrbitPass(t *testing.T) {
	if os.Getenv("ORBIT_FIXTURE_LOG") == "" {
		t.Skip("local Miniflare not requested")
	}
	old := serviceOrigin
	serviceOrigin = "http://127.0.0.1:18771"
	defer func() { serviceOrigin = old }()
	settle := func(g *Game) {
		t.Helper()
		deadline := time.Now().Add(16 * time.Second)
		for g.desk.job != nil || g.desk.syncOut != nil || (g.desk.dirty && !g.desk.conflict) {
			if time.Now().After(deadline) {
				t.Fatalf("worker timeout: scene %d, status %s", g.scene, g.desk.syncStatus)
			}
			g.pollCloud()
			time.Sleep(4 * time.Millisecond)
		}
	}
	a := newPassTestClient(t, 347)
	a.deskAction(0, 1)
	settle(a)
	key := a.desk.recovery
	if !a.logged() || !orbitKeyRE.MatchString(key) || key == a.desk.token || a.desk.revision != 1 {
		t.Fatal("account creation or first guest upload failed")
	}
	a.openPass()
	if a.desk.showUntil != 0 {
		t.Fatal("pass revealed by default")
	}
	a.deskAction(0, 1)
	if a.desk.showUntil <= a.clock {
		t.Fatal("reveal action failed")
	}
	a.deskInput(press(27))
	if a.desk.showUntil != 0 {
		t.Fatal("pass still visible after Escape")
	}
	a.enterDesk(ProfilePage)
	a.desk.name, a.desk.avatar = "Test Pilot", 11
	a.deskAction(2, 1)
	settle(a)
	b := newPassTestClient(t, 3)
	b.deskAction(1, 1)
	b.desk.importKey = strings.Repeat("0", 64)
	b.deskAction(2, 1)
	settle(b)
	if b.logged() || b.notice != b.t("orbitInvalid") || b.CreditsG != 3 {
		t.Fatal("unregistered key was accepted or guest was changed")
	}
	b.desk.importKey = " " + strings.ToUpper(key) + " "
	b.deskAction(2, 1)
	settle(b)
	if !b.logged() || b.desk.token == a.desk.token || b.desk.recovery != key || b.desk.importKey != "" ||
		b.desk.user != a.desk.user || b.desk.user.Name != "Test Pilot" || b.desk.user.Avatar != 11 ||
		b.CreditsG != 347 || b.desk.guestProfile.CreditsG != 3 || b.desk.revision != a.desk.revision {
		t.Fatal("fresh client did not recover the original profile and progress independently")
	}
	for _, g := range []*Game{a, b} {
		cache, err := os.ReadFile(g.desk.cachePath)
		if err != nil || bytes.Contains(cache, []byte(key)) || bytes.Contains(cache, []byte(g.desk.token)) {
			t.Fatal("missing or unsafe profile cache")
		}
	}
	// Two clients intentionally commit against the same revision.
	a.CreditsG = 501
	a.save()
	settle(a)
	b.CreditsG = 710
	b.save()
	settle(b)
	if !b.desk.conflict || b.CreditsG != 710 || b.desk.remote.CreditsG != 501 {
		t.Fatal("concurrent save silently discarded progress")
	}
	b.enterDesk(ConflictPage)
	b.deskAction(1, 1)
	if b.desk.conflict || b.desk.dirty || b.CreditsG != 501 || b.scene != PilotHub {
		t.Fatal("cloud choice failed")
	}
	backups, err := filepath.Glob(b.desk.cachePath + ".*.bak")
	if err != nil || len(backups) != 1 {
		t.Fatal("expected a local backup")
	}
	raw, err := os.ReadFile(backups[0])
	saved, valid := decodeCloud(raw)
	if err != nil || !valid || saved.CreditsG != 710 {
		t.Fatal("discarded local progress not preserved")
	}
	t.Log("Orbit ID created, recovered on a separate client, stale write preserved and resolved")
}
