package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"path/filepath"
	"regexp"
	"time"
)

type rememberedSession struct {
	Version                              int
	Origin, PilotID, Token, OrbitKeyHash string
}

var sessionID = regexp.MustCompile("^[0-9a-f]{32}$")
var errSessionRecord = errors.New("invalid remembered session")

func (r rememberedSession) valid() bool {
	u, e := url.Parse(r.Origin)
	if e != nil || u == nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	return r.Version == 1 && r.Origin == serviceOrigin &&
		(u.Scheme == "https" || (u.Scheme == "http" && u.Hostname() == "127.0.0.1")) &&
		sessionID.MatchString(r.PilotID) && orbitKeyRE.MatchString(r.Token) &&
		(r.OrbitKeyHash == "" || orbitKeyRE.MatchString(r.OrbitKeyHash))
}
func (g *Game) sessionPath() string {
	if g.path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(g.path), "session.bin")
}
func sessionFingerprint(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}
func (g *Game) rememberSession() {
	d := &g.desk
	if g.sessionPath() == "" || !g.logged() {
		return
	}
	r := rememberedSession{Version: 1, Origin: serviceOrigin, PilotID: d.user.ID, Token: d.token}
	if orbitKeyRE.MatchString(d.recovery) {
		r.OrbitKeyHash = sessionFingerprint(d.recovery)
	}
	if !r.valid() {
		return
	}
	if err := storeSavedSession(g.sessionPath(), r); err != nil {
		g.notify("saveError")
	}
}
func (g *Game) resumeRememberedSession() {
	d := &g.desk
	if g.sessionPath() == "" || d.job != nil || g.logged() || g.scene != Welcome {
		return
	}
	r, e := loadSavedSession(g.sessionPath())
	if e != nil || !r.valid() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	ch := make(chan cloudResult, 1)
	d.job, d.cancel, d.jobLabel = ch, cancel, "busy"
	go func() {
		defer cancel()
		x, f := cloudRequest(ctx, "GET", "me", r.Token, nil)
		if f == "" && (x.ID != r.PilotID || !validName(x.Name) || x.Avatar < 0 || x.Avatar >= 12) {
			f = "invalid"
		}
		if f == "" {
			var v CloudReply
			v, f = cloudRequest(ctx, "GET", "save", r.Token, nil)
			x.Revision, x.Save = v.Revision, v.Save
		}
		x.Token = r.Token
		ch <- cloudResult{kind: "resume", data: x, fail: f, sessionHash: r.OrbitKeyHash}
	}()
}
func (g *Game) finishRememberedSession(ev cloudResult) {
	if g.logged() || g.scene != Welcome {
		return
	}
	if ev.fail != "" {
		if ev.fail == "banned" || ev.fail == "expired" || ev.fail == "invalid" {
			_ = forgetSavedSession(g.sessionPath(), ev.data.Token)
		}
		g.notify(ev.fail)
		return
	}
	g.attachUser(ev.data)
	if !g.logged() {
		return
	}
	if ev.sessionHash != "" {
		if key, e := loadOrbitKey(g.keyPath()); e == nil && orbitKeyRE.MatchString(key) && sessionFingerprint(key) == ev.sessionHash {
			g.desk.recovery = key
		}
	}
	if g.scene != ConflictPage {
		g.enter(Home)
	}
}
