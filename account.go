package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Override only at build time with -X main.serviceOrigin=... . No API keys or
// provider secrets belong in the public binary.
var serviceOrigin = "https://play.mc1271.dpdns.org"
var validID = regexp.MustCompile("^[A-Za-z0-9_-]{1,96}$")

type PilotInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Avatar int    `json:"avatar"`
}
type CloudReply struct {
	ServiceFlags
	PilotInfo
	Token, URL, Device, Error, Key string
	Pending                        bool
	Revision                       int64
	Save                           json.RawMessage
}
type cloudResult struct {
	services    ServiceFlags
	kind, fail  string
	sessionHash string
	data        CloudReply
	profile     Profile
}
type pilotFile struct {
	Revision int64
	Dirty    bool
	Profile  Profile
}
type cloudDesk struct {
	services                          ServiceFlags
	keyUnsaved                        bool
	recovery, importKey               string
	showUntil                         int
	user                              PilotInfo
	token, email, code, name, message string
	avatar, region                    int
	guestPath                         string
	guestProfile                      Profile
	guestInfo                         PilotInfo
	cachePath                         string
	revision                          int64
	dirty, conflict                   bool
	remote                            Profile
	syncStatus                        string
	later                             int
	syncOut                           chan cloudResult
	job                               chan cloudResult
	cancel                            context.CancelFunc
	jobLabel                          string
	target                            PilotInfo
	recent                            []PilotInfo
	backScene                         int
	pulseX, pulseY, pulseAt           int
}

func (g *Game) logged() bool { return g.desk.token != "" }
func (g *Game) enterDesk(s int) {
	g.enter(s)
	if s == ProfilePage {
		g.desk.name = g.desk.user.Name
		g.desk.avatar = g.desk.user.Avatar
	}
}
func (g *Game) setupDesk() {
	d := &g.desk
	d.guestPath = g.path
	if d.guestPath != "" {
		b, err := os.ReadFile(filepath.Join(filepath.Dir(g.path), "guest.json"))
		var p PilotInfo
		if err == nil && json.Unmarshal(b, &p) == nil && p.Avatar >= 0 && p.Avatar < 12 && validName(p.Name) {
			d.user = PilotInfo{Name: p.Name, Avatar: p.Avatar}
		}
	}
	if d.user.Name == "" {
		d.user.Name = "Pilot"
	}
}
func writePrivate(path string, obj any) bool {
	if path == "" {
		return false
	}
	if os.MkdirAll(filepath.Dir(path), 0700) != nil {
		return false
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return false
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".orbit-*.tmp")
	if err != nil {
		return false
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	return f.Close() == nil && err == nil && os.Rename(f.Name(), path) == nil
}
func (g *Game) cachePilot() {
	d := &g.desk
	if d.cachePath != "" {
		revision := d.revision
		// Never silently accept the cloud version while a choice is pending.
		if d.conflict {
			revision = -1
		}
		g.saveError = !writePrivate(d.cachePath, pilotFile{revision, d.dirty, g.Profile})
	}
}
func (g *Game) queueCloud() {
	d := &g.desk
	d.dirty = true
	d.later = 25
	if !d.conflict {
		d.syncStatus = "syncing"
	}
	g.cachePilot()
}
func cloudRequest(ctx context.Context, method, path, token string, body any) (CloudReply, string) {
	var x CloudReply
	var b []byte
	if body != nil {
		var err error
		b, err = json.Marshal(body)
		if err != nil {
			return x, "invalid"
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, serviceOrigin+"/v1/"+path, bytes.NewReader(b))
	if err != nil {
		return x, "unavailable"
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	client := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return x, "unavailable"
	}
	defer resp.Body.Close()
	if resp.StatusCode == 409 {
		return x, "conflict"
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, 128<<10))
	// A report receipt has a numeric row id. Pilot identifiers are strings.
	if path == "report" && resp.StatusCode/100 == 2 {
		var receipt struct {
			OK bool
			ID int64
		}
		if dec.Decode(&receipt) != nil || !receipt.OK || receipt.ID <= 0 {
			return x, "unavailable"
		}
		return x, ""
	}
	err = dec.Decode(&x)
	switch {
	case resp.StatusCode == 503 && (x.Error == "provider_unavailable" || x.Error == "email_unavailable"):
		return x, "providerOff"
	case resp.StatusCode == 401 && path == "oauth/poll":
		return x, "expired"
	case resp.StatusCode == 403 && x.Error == "banned":
		return x, "banned"
	case resp.StatusCode == 429 && strings.HasPrefix(path, "orbit/"):
		return x, "orbitLimit"
	case resp.StatusCode == 401 && strings.HasPrefix(path, "orbit/"):
		return x, "orbitInvalid"
	case resp.StatusCode == 401 && token != "":
		return x, "expired"
	case resp.StatusCode == 400 || resp.StatusCode == 422 || resp.StatusCode == 401:
		return x, "invalid"
	case resp.StatusCode < 200 || resp.StatusCode > 299 || err != nil || x.Error != "":
		return x, "unavailable"
	}
	return x, ""
}
func (g *Game) stopJob() {
	if g.desk.cancel != nil {
		g.desk.cancel()
	}
	g.desk.job = nil
	g.desk.cancel = nil
	g.desk.jobLabel = ""
}
func (g *Game) request(kind, method, path string, body any) {
	d := &g.desk
	if d.job != nil || g.logged() && (kind == "oauth" || kind == "login" || kind == "sendCode" || strings.HasPrefix(kind, "orbit-")) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	ch := make(chan cloudResult, 2)
	d.job = ch
	d.cancel = cancel
	d.jobLabel = "busy"
	token := d.token
	go func() {
		defer cancel()
		services, fail := checkProvider(ctx, kind, body)
		if fail != "" || kind == "health" {
			ch <- cloudResult{kind: kind, fail: fail, services: services}
			return
		}
		x, fail := cloudRequest(ctx, method, path, token, body)
		if fail == "" && kind == "oauth" {
			u, e := url.Parse(x.URL)
			if e != nil || u.Scheme != "https" || u.Scheme+"://"+u.Host != serviceOrigin || u.User != nil || u.Path != "/v1/oauth/browser" || x.Device == "" || !openLoginURL(x.URL) {
				fail = "unavailable"
			} else {
				device := x.Device
				ch <- cloudResult{kind: "browser"}
				for {
					select {
					case <-ctx.Done():
						ch <- cloudResult{fail: "expired"}
						return
					case <-time.After(3 * time.Second):
					}
					x, fail = cloudRequest(ctx, "POST", "oauth/poll", "", map[string]string{"device": device})
					if fail != "" || !x.Pending {
						break
					}
				}
			}
		}
		if fail == "" && (kind == "oauth" || kind == "login" || strings.HasPrefix(kind, "orbit-")) {
			if x.Token == "" || !validID.MatchString(x.ID) || x.Avatar < 0 || x.Avatar >= 12 || !validName(x.Name) {
				fail = "invalid"
			} else {
				var r CloudReply
				if kind == "orbit-create" {
					if !orbitKeyRE.MatchString(x.Key) {
						fail = "orbitInvalid"
					}
					x.Save = json.RawMessage("null")
				} else {
					r, fail = cloudRequest(ctx, "GET", "save", x.Token, nil)
					x.Revision, x.Save = r.Revision, r.Save
				}
			}
		}
		ch <- cloudResult{kind: kind, data: x, fail: fail, services: services}
	}()
}
func decodeCloud(b json.RawMessage) (Profile, bool) {
	var p Profile
	if !decodeProfile(b, &p) || string(b) == "null" {
		return Profile{}, false
	}
	return p, true
}
func (g *Game) attachUser(x CloudReply) {
	d := &g.desk
	if g.logged() || x.Token == "" || !validID.MatchString(x.ID) || !validName(x.Name) || x.Avatar < 0 || x.Avatar >= 12 {
		g.notify("invalid")
		return
	}
	var local pilotFile
	path := ""
	if g.path != "" {
		path = filepath.Join(filepath.Dir(g.path), "accounts", x.ID+".json")
	}
	b, err := os.ReadFile(path)
	has := err == nil && json.Unmarshal(b, &local) == nil
	if has {
		buf, _ := json.Marshal(local.Profile)
		local.Profile, has = decodeCloud(buf)
	}
	remote, ok := decodeCloud(x.Save)
	if x.Revision < 0 || !ok && (x.Revision != 0 || string(x.Save) != "null") {
		g.notify("invalid")
		return
	}
	d.guestProfile = g.Profile
	d.guestInfo = d.user
	d.cachePath = path
	d.token = x.Token
	d.user = x.PilotInfo
	d.code = ""
	d.email = ""
	d.revision = x.Revision
	d.syncStatus = "synced"
	switch {
	case has && local.Dirty:
		g.Profile = local.Profile
		d.dirty = true
		if ok && local.Revision != x.Revision && local.Profile != remote {
			d.conflict = true
			d.remote = remote
			d.syncStatus = "conflict"
		}
	case ok:
		g.Profile = remote
	case has:
		g.Profile = local.Profile
		d.dirty = true
	default:
		g.Profile = Profile{Difficulty: 1, Format: 2, Lang: d.guestProfile.Lang}
		d.dirty = true
	}
	if d.conflict {
		g.enterDesk(ConflictPage)
		return
	}
	if d.dirty {
		g.queueCloud()
	} else {
		g.cachePilot()
	}
	g.enterDesk(ProfilePage)
}
func (g *Game) signOut() bool {
	d := &g.desk
	if !g.logged() {
		return true
	}
	g.stopJob()
	g.closeOnline()
	if d.dirty || d.conflict {
		g.cachePilot()
	}
	token := d.token
	clearOK := forgetSavedSession(g.sessionPath(), token) == nil
	go func() { _, _ = cloudRequest(context.Background(), "POST", "logout", token, struct{}{}) }()
	g.Profile = d.guestProfile
	*d = cloudDesk{user: d.guestInfo, guestPath: d.guestPath}
	g.enterDesk(Welcome)
	if !clearOK {
		g.notify("sessionClearError")
	}
	return clearOK
}
func (g *Game) switchAccount() {
	if !g.logged() {
		g.enterDesk(Welcome)
		return
	}
	g.flushProgress()
	if g.logged() && (g.desk.dirty || g.desk.conflict) {
		g.cachePilot()
		if g.saveError || g.desk.cachePath == "" {
			g.notify("switchSaveError")
			return
		}
	}
	if g.logged() && !g.signOut() {
		return
	}
	g.notify("switchChoose")
}
func (g *Game) cancelDeskRequest() {
	g.stopJob()
	g.desk.importKey = ""
	g.desk.code = ""
	g.notify("cancel")
}
func (g *Game) pollCloud() {
	d := &g.desk
	select {
	case ev := <-d.job:
		if ev.kind == "browser" {
			d.jobLabel = "browserHint"
			return
		}
		g.stopJob()
		if ev.kind == "resume" {
			g.finishRememberedSession(ev)
			return
		}
		if ev.services.OK || ev.kind == "health" {
			d.services = ev.services
		}
		if ev.kind == "health" {
			g.enterDesk(ServicePage)
			if ev.fail != "" {
				g.notify(ev.fail)
			}
			return
		}
		if ev.fail != "" {
			if ev.fail == "expired" {
				d.code = ""
				d.importKey = ""
			}
			if g.logged() && (ev.fail == "expired" || ev.fail == "banned") {
				g.signOut()
			}
			g.notify(ev.fail)
			return
		}
		switch ev.kind {
		case "login", "oauth":
			d.recovery = ""
			d.importKey = ""
			g.attachUser(ev.data)
			if g.logged() {
				g.rememberSession()
			}
		case "orbit-login", "orbit-import", "orbit-create":
			secret := d.recovery
			if ev.kind == "orbit-create" {
				secret = ev.data.Key
			}
			if ev.kind == "orbit-import" {
				secret = d.importKey
			}
			if !orbitKeyRE.MatchString(secret) {
				g.notify("orbitInvalid")
				return
			}
			g.attachUser(ev.data)
			d.importKey = ""
			if !g.logged() {
				return
			}
			d.recovery = secret
			if ev.kind != "orbit-login" {
				if err := storeOrbitKey(g.keyPath(), secret); err != nil {
					d.keyUnsaved = true
					g.enterDesk(OrbitPage)
					g.notify("localKeyError")
				}
			}
			g.rememberSession()
		case "sendCode":
			d.code = ""
			g.selected = 2
			g.notify("doneOK")
		case "profile":
			if ev.data.ID != d.user.ID || ev.data.Avatar < 0 || ev.data.Avatar > 11 || !validName(ev.data.Name) {
				g.notify("invalid")
				return
			}
			d.user = ev.data.PilotInfo
			g.enterDesk(PilotHub)
			g.notify("doneOK")
		case "feedback", "report":
			d.message = ""
			g.enterDesk(d.backScene)
			g.notify("doneOK")
		}
	default:
	}
	if !g.logged() {
		return
	}
	select {
	case ev := <-d.syncOut:
		d.syncOut = nil
		switch ev.fail {
		case "":
			d.revision = ev.data.Revision
			d.dirty = ev.profile != g.Profile
			d.syncStatus = "synced"
			if d.dirty {
				d.syncStatus = "syncing"
			}
			g.cachePilot()
		case "conflict":
			remote, ok := decodeCloud(ev.data.Save)
			if !ok {
				d.syncStatus = "unavailable"
				d.later = 1800
				return
			}
			d.revision = ev.data.Revision
			if remote == g.Profile {
				d.dirty = false
				d.syncStatus = "synced"
				g.cachePilot()
				return
			}
			d.remote = remote
			d.conflict = true
			d.syncStatus = "conflict"
			g.notify("conflict")
		case "banned", "expired":
			// Do not switch profiles under a running simulation.
			if g.scene == Flight || g.scene == Pause || g.scene == Ending || g.scene == Result {
				d.syncStatus = ev.fail
				d.later = 300
				return
			}
			g.signOut()
			g.notify(ev.fail)
			return
		default:
			d.syncStatus = ev.fail
			d.later = 1800
		}
	default:
	}
	if d.conflict || d.syncOut != nil || !d.dirty {
		return
	}
	if d.later > 0 {
		d.later--
		return
	}
	token, rev, p := d.token, d.revision, g.Profile
	ch := make(chan cloudResult, 1)
	d.syncOut = ch
	d.syncStatus = "syncing"
	go func() {
		x, f := cloudRequest(context.Background(), "PUT", "save", token, map[string]any{"save": p, "revision": rev})
		if f == "conflict" {
			var e string
			x, e = cloudRequest(context.Background(), "GET", "save", token, nil)
			if e != "" {
				f = e
			}
		}
		if f == "" && x.Revision <= rev {
			f = "unavailable"
		}
		ch <- cloudResult{data: x, fail: f, profile: p}
	}()
}
func (g *Game) resolveSave(local bool) {
	d := &g.desk
	if !d.conflict {
		return
	}
	if d.cachePath != "" {
		backup := d.remote
		if !local {
			backup = g.Profile
		}
		if !writePrivate(fmt.Sprintf("%s.%d.bak", d.cachePath, time.Now().UnixNano()), backup) {
			g.saveError = true
			return
		}
	}
	d.conflict = false
	if local {
		g.queueCloud()
	} else {
		g.Profile = d.remote
		d.dirty = false
		d.syncStatus = "synced"
		g.cachePilot()
	}
	g.enterDesk(PilotHub)
}
func (g *Game) status() string {
	if !g.logged() {
		return g.t("guest")
	}
	return strings.Join([]string{g.t("cloud"), g.t(g.desk.syncStatus)}, "   /   ")
}

// Wait briefly on a deliberate exit, never on a gameplay frame. A network
// outage leaves a revisioned dirty snapshot for the next sign-in.
func (g *Game) flushProgress() {
	d := &g.desk
	if !g.logged() || !d.dirty || d.conflict {
		return
	}
	until := time.Now().Add(1650 * time.Millisecond)
	d.later = 0
	for g.logged() && d.dirty && !d.conflict && time.Now().Before(until) {
		g.pollCloud()
		if d.syncOut == nil && d.later > 0 {
			break
		}
		time.Sleep(8 * time.Millisecond)
	}
}
