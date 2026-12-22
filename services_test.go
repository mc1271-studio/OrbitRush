package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestOptionalProviders(t *testing.T) {
	var requests, posts atomic.Int32
	var ready atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/health" {
			if r.Method != "GET" || r.ContentLength > 0 || r.Header.Get("Authorization") != "" || r.URL.RawQuery != "" {
				t.Error("health must not transmit session or draft")
			}
			fmt.Fprintf(w, `{"ok":true,"orbit":true,"email":%t,"feedback":%t}`, ready.Load(), ready.Load())
			return
		}
		posts.Add(1)
		if r.URL.Path != "/v1/feedback" || !ready.Load() {
			t.Error("disabled provider was contacted")
		}
		fmt.Fprint(w, `{"ok":true}`)
	}))
	old := serviceOrigin
	serviceOrigin = server.URL
	defer func() { server.Close(); serviceOrigin = old }()
	g := newTestGame()
	g.setupDesk()
	g.enterDesk(Welcome)
	g.deskAction(0, 1)
	if g.scene != Home || requests.Load() != 0 || g.desk.job != nil {
		t.Fatal("guest boot should not connect")
	}
	wait := func() {
		deadline := time.Now().Add(3 * time.Second)
		for g.desk.job != nil {
			if time.Now().After(deadline) {
				t.Fatal("health check did not settle")
			}
			g.pollCloud()
			time.Sleep(time.Millisecond)
		}
	}
	g.enterDesk(Welcome)
	g.deskAction(8, 1)
	wait()
	if g.scene != ServicePage || !g.desk.services.Orbit || g.desk.services.Email {
		t.Fatal("incorrect service display")
	}
	g.deskInput(press(27))
	if g.scene != Welcome {
		t.Fatal("escape")
	}
	for _, k := range []int{2, 3} {
		g.deskAction(k, 1)
		wait()
		if g.notice != g.t("providerOff") || g.logged() {
			t.Fatal("sign-in should be disabled")
		}
	}
	g.deskAction(1, 1)
	g.desk.email = "pilot@example.test"
	g.desk.code = "012345"
	for _, k := range []int{1, 3} {
		g.deskAction(k, 1)
		wait()
		if g.notice != g.t("providerOff") {
			t.Fatal("disabled mail")
		}
	}
	g.deskInput(press(27))
	if g.desk.email != "" || g.desk.code != "" {
		t.Fatal("leaving form must clear code and address")
	}
	g.desk.token = "local-session"
	g.enterDesk(PilotHub)
	g.deskAction(3, 1)
	g.desk.message = "Keep this local"
	g.deskAction(1, 1)
	wait()
	if posts.Load() != 0 || g.desk.message == "" || g.scene != LetterPage {
		t.Fatal("disabled provider must preserve draft without upload")
	}
	ready.Store(true)
	g.deskAction(1, 1)
	wait()
	if posts.Load() != 1 || g.desk.message != "" || g.scene != PilotHub {
		t.Fatal("live enablement did not work")
	}
}

func TestServiceCheckFailure(t *testing.T) {
	for _, body := range []string{`{"ok":false}`, `{broken`} {
		func() {
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, body) }))
			old := serviceOrigin
			serviceOrigin = s.URL
			defer func() { s.Close(); serviceOrigin = old }()
			if _, fail := checkServices(context.Background()); fail != "unavailable" {
				t.Error("invalid service response")
			}
		}()
	}
}
