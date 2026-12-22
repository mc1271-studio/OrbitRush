package main

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// An Orbit account belongs to the person holding the recovery key. Neither
// player names nor emails act as credentials. The key is never a profile field.
var orbitKeyRE = regexp.MustCompile("^[0-9a-f]{64}$")

func (g *Game) keyPath() string {
	if g.path == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(g.path), "orbit-key.bin")
}
func (g *Game) openPass() {
	d := &g.desk
	d.importKey = ""
	d.showUntil = 0
	if !g.logged() {
		d.recovery = ""
		saved, e := loadOrbitKey(g.keyPath())
		if e == nil && orbitKeyRE.MatchString(saved) {
			d.recovery = saved
		}
	}
	g.enterDesk(OrbitPage)
}
func (g *Game) passAction(i int) {
	d := &g.desk
	if g.logged() {
		if i == 0 {
			if d.showUntil > g.clock {
				d.showUntil = 0
			} else {
				d.showUntil = g.clock + 60*18
			}
		} else {
			d.showUntil = 0
			g.enterDesk(PilotHub)
		}
		return
	}
	switch i {
	case 0:
		if orbitKeyRE.MatchString(d.recovery) {
			g.request("orbit-login", "POST", "orbit/login", map[string]string{"key": d.recovery})
		} else {
			g.request("orbit-create", "POST", "orbit/register", struct{}{})
		}
	case 1:
		d.importKey = ""
		g.enterDesk(ImportPage)
	case 2:
		g.enterDesk(Welcome)
	}
}
func (g *Game) importPass(i int) {
	d := &g.desk
	switch i {
	case 1:
		text := readOrbitClipboard()
		if !orbitKeyRE.MatchString(text) {
			g.notify("orbitInvalid")
			return
		}
		d.importKey = text
	case 2:
		d.importKey = strings.ToLower(strings.TrimSpace(d.importKey))
		if !orbitKeyRE.MatchString(d.importKey) {
			g.notify("orbitInvalid")
			return
		}
		g.request("orbit-import", "POST", "orbit/login", map[string]string{"key": d.importKey})
	case 3:
		g.openPass()
	}
}
func (g *Game) passButtons() []Button {
	t, d := g.t, &g.desk
	if g.scene == ImportPage {
		return []Button{{351, 225, 578, 55, fmt.Sprintf("%s    %02d / 64", t("orbitKey"), len(d.importKey))}, {351, 302, 578, 51, t("orbitPaste")}, {351, 414, 279, 52, t("login")}, {650, 414, 279, 52, t("back")}}
	}
	if g.logged() {
		label := t("orbitShow")
		if d.showUntil > g.clock {
			label = t("cancel")
		}
		return []Button{{363, 400, 554, 50, label}, {363, 469, 554, 50, t("back")}}
	}
	key := "orbitNew"
	if d.recovery != "" {
		key = "orbitExisting"
	}
	return []Button{{366, 239, 548, 56, t(key)}, {366, 310, 548, 53, t("orbitOther")}, {366, 404, 548, 49, t("back")}}
}
func (g *Game) drawPass() {
	d, u, t := &g.desk, &g.ui, g.t
	if !g.logged() {
		u.fit(640, 185, 18, 600, cyan, t("orbitInfo"), 0)
		u.fit(640, 541, 17, 604, amber, t("orbitKeep"), 0)
		return
	}
	hint := "orbitKeep"
	if d.keyUnsaved {
		hint = "localKeyError"
	}
	u.fit(640, 205, 18, 576, amber, t(hint), 0)
	if g.clock < d.showUntil && orbitKeyRE.MatchString(d.recovery) {
		// The normal UI caches strings. Render the secret one character at a time.
		for i, r := range d.recovery {
			u.center(377+17*(i%32), 282+43*(i/32), 23, white, string(r))
		}
	} else {
		u.fit(640, 305, 19, 540, muted, "**** **** **** ****    /    **** **** **** ****", 0)
	}
}
