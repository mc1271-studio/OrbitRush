package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func waitResume(t *testing.T, g *Game) {
	t.Helper()
	end := time.Now().Add(4 * time.Second)
	for g.desk.job != nil && time.Now().Before(end) {
		g.pollCloud()
		time.Sleep(5 * time.Millisecond)
	}
	if g.desk.job != nil {
		t.Fatal("resume timed out")
	}
}
func sessionGame(path string) *Game {
	g := newTestGame()
	g.path = path
	g.setupDesk()
	g.enterDesk(Welcome)
	return g
}
func TestRememberedSessionStorage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.bin")
	token := strings.Repeat("a", 64)
	r := rememberedSession{Version: 1, Origin: serviceOrigin, PilotID: strings.Repeat("b", 32), Token: token}
	if runtime.GOOS != "windows" {
		if storeSavedSession(path, r) == nil {
			t.Fatal("unprotected store")
		}
		return
	}
	if e := storeSavedSession(path, r); e != nil {
		t.Fatal("encrypted store failed", e)
	}
	sealed, e := os.ReadFile(path)
	if e != nil || bytes.Contains(sealed, []byte(token)) || bytes.Contains(sealed, []byte(r.PilotID)) {
		t.Fatal("plaintext or missing record")
	}
	got, e := loadSavedSession(path)
	if e != nil || got != r {
		t.Fatal("round trip failed")
	}
	if _, e := loadOrbitKey(path); e == nil {
		t.Fatal("wrong DPAPI purpose accepted")
	}
	other := r
	other.Token = strings.Repeat("c", 64)
	if e := storeSavedSession(path, other); e != nil {
		t.Fatal("replacement failed")
	}
	if e := forgetSavedSession(path, token); e != nil {
		t.Fatal("older instance clear failed")
	}
	if got, e := loadSavedSession(path); e != nil || got != other {
		t.Fatal("older token cleared newer login")
	}
	if e := forgetSavedSession(path, other.Token); e != nil {
		t.Fatal("logout failed")
	}
	if _, e := os.Stat(path); !os.IsNotExist(e) {
		t.Fatal("login record retained")
	}
	if _, e := os.Stat(path + ".bak"); !os.IsNotExist(e) {
		t.Fatal("session backup retained")
	}
	if e := os.WriteFile(path, []byte("corrupt"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := loadSavedSession(path); e == nil {
		t.Fatal("corrupt record accepted")
	}
}
func TestAutoLoginRestoresOnlyValidatedAccount(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows DPAPI only")
	}
	token := strings.Repeat("a", 64)
	id := strings.Repeat("b", 32)
	loggedOut := make(chan bool, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			w.WriteHeader(401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/me":
			json.NewEncoder(w).Encode(PilotInfo{ID: id, Name: "Pilot", Avatar: 1})
		case "/v1/save":
			json.NewEncoder(w).Encode(map[string]any{"revision": 4, "save": Profile{Format: 2, Difficulty: 1, CreditsG: 321}})
		case "/v1/logout":
			loggedOut <- true
			w.Write([]byte("{}"))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	old := serviceOrigin
	serviceOrigin = srv.URL
	defer func() { serviceOrigin = old }()
	path := filepath.Join(t.TempDir(), "pilot.json")
	g := sessionGame(path)
	g.Profile = Profile{Format: 2, Difficulty: 1, CreditsG: 50}
	save, _ := json.Marshal(Profile{Format: 2, Difficulty: 1, CreditsG: 321})
	g.desk.job = make(chan cloudResult, 1)
	g.desk.job <- cloudResult{kind: "login", data: CloudReply{PilotInfo: PilotInfo{ID: id, Name: "Pilot", Avatar: 1}, Token: token, Revision: 4, Save: save}}
	g.pollCloud()
	if !g.logged() {
		t.Fatal("initial sign-in failed")
	}
	if _, e := loadSavedSession(g.sessionPath()); e != nil {
		t.Fatal("login did not persist")
	}
	next := sessionGame(path)
	next.Profile = Profile{Format: 2, Difficulty: 1, CreditsG: 50}
	next.scene = Intro
	next.firstVisit = true
	next.Update(press(13))
	waitResume(t, next)
	if !next.logged() || next.desk.user.ID != id || next.CreditsG != 321 || next.scene != Home {
		t.Fatal("wrong resumed identity or save")
	}
	next.switchAccount()
	if next.logged() || next.CreditsG != 50 {
		t.Fatal("guest not restored")
	}
	if _, e := os.Stat(next.sessionPath()); !os.IsNotExist(e) {
		t.Fatal("switch retained session")
	}
	select {
	case <-loggedOut:
	case <-time.After(2 * time.Second):
		t.Fatal("logout was not requested")
	}
	third := sessionGame(path)
	third.resumeRememberedSession()
	if third.desk.job != nil || third.logged() {
		t.Fatal("logged out session resumed")
	}
}
func TestAutoLoginRejectionAndOffline(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows DPAPI only")
	}
	for _, status := range []int{401, 403, 503, 200} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if status == 200 {
					json.NewEncoder(w).Encode(PilotInfo{ID: strings.Repeat("c", 32), Name: "Different Pilot", Avatar: 1})
					return
				}
				w.WriteHeader(status)
				if status == 403 {
					w.Write([]byte("{\"error\":\"banned\"}"))
				} else {
					w.Write([]byte("{\"error\":\"unavailable\"}"))
				}
			}))
			defer srv.Close()
			old := serviceOrigin
			serviceOrigin = srv.URL
			defer func() { serviceOrigin = old }()
			g := sessionGame(filepath.Join(t.TempDir(), "pilot.json"))
			r := rememberedSession{Version: 1, Origin: serviceOrigin, PilotID: strings.Repeat("b", 32), Token: strings.Repeat("a", 64)}
			if e := storeSavedSession(g.sessionPath(), r); e != nil {
				t.Fatal(e)
			}
			g.resumeRememberedSession()
			waitResume(t, g)
			if g.logged() || g.scene != Welcome {
				t.Fatal("unvalidated login")
			}
			_, e := os.Stat(g.sessionPath())
			if status == 503 && e != nil {
				t.Fatal("outage discarded stored login")
			}
			if status != 503 && !os.IsNotExist(e) {
				t.Fatal("invalid login retained")
			}
		})
	}
}
func TestCancelledResumeNeverReplacesGuest(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows DPAPI only")
	}
	token := strings.Repeat("a", 64)
	id := strings.Repeat("b", 32)
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/me" {
			started <- struct{}{}
			<-release
		}
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/me" {
			json.NewEncoder(w).Encode(PilotInfo{ID: id, Name: "Pilot", Avatar: 1})
		} else {
			json.NewEncoder(w).Encode(map[string]any{"revision": 0, "save": nil})
		}
	}))
	defer srv.Close()
	old := serviceOrigin
	serviceOrigin = srv.URL
	defer func() { serviceOrigin = old }()
	g := sessionGame(filepath.Join(t.TempDir(), "pilot.json"))
	if e := storeSavedSession(g.sessionPath(), rememberedSession{Version: 1, Origin: serviceOrigin, PilotID: id, Token: token}); e != nil {
		t.Fatal(e)
	}
	g.resumeRememberedSession()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("attempt not started")
	}
	g.cancelDeskRequest()
	g.enter(Home)
	close(release)
	time.Sleep(60 * time.Millisecond)
	g.pollCloud()
	if g.logged() || g.scene != Home {
		t.Fatal("cancelled login overwrote guest")
	}
}
