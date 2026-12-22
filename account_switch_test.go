package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSwitchAccountsIsolation(t *testing.T) {
	signedOut := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/logout" {
			signedOut <- r.Header.Get("Authorization")
			w.Write([]byte("{}"))
			return
		}
		t.Errorf("unexpected API request %s", r.URL.Path)
		w.WriteHeader(503)
	}))
	defer server.Close()
	old := serviceOrigin
	serviceOrigin = server.URL
	defer func() { serviceOrigin = old }()
	g := newTestGame()
	g.path = filepath.Join(t.TempDir(), "pilot.json")
	g.Profile = Profile{Format: 2, Difficulty: 1, CreditsG: 900, Lang: 2, Mute: true}
	g.setupDesk()
	g.save()
	guest := g.Profile
	profileA := Profile{Format: 2, Difficulty: 2, CreditsG: 81, Lang: 1, HD: true}
	a, _ := json.Marshal(profileA)
	g.attachUser(CloudReply{PilotInfo: PilotInfo{ID: "account-A", Name: "Same Name"}, Token: "test-token-A", Revision: 4, Save: a})
	if g.Profile != profileA || !g.logged() {
		t.Fatal("A did not restore")
	}
	g.enterDesk(PilotHub)
	g.deskAction(7, 1)
	if g.scene != SwitchPage {
		t.Fatal("missing switch confirmation")
	}
	g.deskAction(1, 1)
	if g.scene != PilotHub || !g.logged() {
		t.Fatal("cancel switched account")
	}
	g.deskAction(7, 1)
	g.deskAction(0, 1)
	if g.scene != Welcome || g.logged() || g.Profile != guest {
		t.Fatal("guest not restored")
	}
	select {
	case v := <-signedOut:
		if v != "Bearer test-token-A" {
			t.Fatal("wrong logout token")
		}
	case <-time.After(time.Second):
		t.Fatal("no logout")
	}
	g.attachUser(CloudReply{PilotInfo: PilotInfo{ID: "account-B", Name: "Same Name"}, Token: "test-token-B", Save: json.RawMessage("null")})
	if !g.logged() || g.CreditsG != 0 || g.Mute || g.HD || g.Difficulty != 1 {
		t.Fatal("new B inherited old progress or preferences")
	}
	g.CreditsG = 75
	g.Lang = 3
	g.desk.conflict = true
	g.desk.dirty = true
	g.cachePilot()
	g.enterDesk(SwitchPage)
	g.deskAction(0, 1)
	if g.logged() || g.Profile != guest {
		t.Fatal("B switch did not restore guest")
	}
	select {
	case v := <-signedOut:
		if v != "Bearer test-token-B" {
			t.Fatal("wrong second token")
		}
	case <-time.After(time.Second):
		t.Fatal("no second logout")
	}
	for _, id := range []string{"account-A", "account-B"} {
		b, err := os.ReadFile(filepath.Join(filepath.Dir(g.path), "accounts", id+".json"))
		if err != nil || strings.Contains(string(b), "test-token") {
			t.Fatal("cache absent or token persisted", id)
		}
		var f pilotFile
		if json.Unmarshal(b, &f) != nil {
			t.Fatal("bad cache", id)
		}
		if id == "account-A" && f.Profile != profileA || id == "account-B" && (f.Profile.CreditsG != 75 || f.Profile.Lang != 3 || !f.Dirty) {
			t.Fatal("cross-account state", id)
		}
	}
	g.attachUser(CloudReply{PilotInfo: PilotInfo{ID: "account-A", Name: "Same Name"}, Token: "test-token-A2", Revision: 4, Save: a})
	if g.Profile != profileA || g.desk.user.ID != "account-A" {
		t.Fatal("A re-login not isolated")
	}
	g.attachUser(CloudReply{PilotInfo: PilotInfo{ID: "account-B", Name: "Same Name"}, Token: "test-token-B2", Save: json.RawMessage("null")})
	if g.Profile != profileA || g.desk.user.ID != "account-A" {
		t.Fatal("late login replaced active account")
	}
}

func TestSwitchSaveFailureKeepsAccount(t *testing.T) {
	g := newTestGame()
	g.path = filepath.Join(t.TempDir(), "pilot.json")
	g.setupDesk()
	g.attachUser(CloudReply{PilotInfo: PilotInfo{ID: "one", Name: "Pilot"}, Token: "test", Save: json.RawMessage("null")})
	g.desk.conflict = true
	g.desk.cachePath = filepath.Join(g.path, "invalid.json")
	if err := os.WriteFile(g.path, []byte("blocking parent"), 0600); err != nil {
		t.Fatal(err)
	}
	g.enterDesk(SwitchPage)
	g.deskAction(0, 1)
	if !g.logged() || g.scene != SwitchPage || !g.saveError {
		t.Fatal("switch lost unsaved profile")
	}
}
