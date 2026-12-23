package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	Welcome = Network + 1 + iota
	EmailPage
	PilotHub
	ProfilePage
	WorldPage
	SearchPage
	LetterPage
	ConflictPage
	PlayersPage
	LanguagePage
	OrbitPage
	ImportPage
	ServicePage
	SwitchPage
)

var regions = []string{"auto", "apac", "weur", "enam"}

func validName(name string) bool {
	if strings.TrimSpace(name) == "" || utf8.RuneCountInString(name) > 24 {
		return false
	}
	hasLetter := false
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			hasLetter = true
		}
		if !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsNumber(r) && !strings.ContainsRune(" _.-'’·", r) {
			return false
		}
	}
	return hasLetter
}
func (g *Game) field() (*string, int) {
	d := &g.desk
	switch g.scene {
	case ImportPage:
		if g.selected == 0 {
			return &d.importKey, 64
		}
	case EmailPage:
		if g.selected == 0 {
			return &d.email, 180
		}
		if g.selected == 2 {
			return &d.code, 6
		}
	case ProfilePage:
		if g.selected == 0 {
			return &d.name, 24
		}
	case LetterPage:
		if g.selected == 0 {
			return &d.message, 240
		}
	}
	return nil, 0
}
func (g *Game) deskInput(in Input) {
	d := &g.desk
	if in.Click {
		d.pulseX = in.X
		d.pulseY = in.Y
		d.pulseAt = g.clock
	}
	if d.job != nil {
		if in.Press[27] || in.Click && in.X >= 493 && in.X <= 787 && in.Y >= 492 && in.Y <= 548 {
			g.cancelDeskRequest()
		}
		return
	}
	if in.Press[27] {
		switch g.scene {
		case OrbitPage:
			d.showUntil = 0
			g.openHub()
		case ImportPage:
			g.openPass()
		case EmailPage, ServicePage:
			d.code = ""
			d.email = ""
			g.enterDesk(Welcome)
		case LetterPage:
			g.enterDesk(d.backScene)
		case ProfilePage:
			if g.logged() {
				g.enterDesk(PilotHub)
			} else {
				g.enterDesk(Welcome)
			}
		case SearchPage:
			g.closeOnline()
			g.enterDesk(WorldPage)
		case LanguagePage:
			g.enterDesk(d.backScene)
		case ConflictPage:
			g.enterDesk(PilotHub)
		case PlayersPage, SwitchPage:
			g.enterDesk(PilotHub)
		default:
			g.enter(Home)
		}
		return
	}
	list := g.deskButtons()
	n := len(list)
	if n == 0 {
		return
	}
	if g.selected >= n {
		g.selected = 0
	}
	field, limit := g.field()
	if in.Click || (field == nil && (g.mx != in.X || g.my != in.Y)) {
		g.mx, g.my = in.X, in.Y
		for i, b := range list {
			if b.hit(in.X, in.Y) {
				g.selected = i
				if in.Click {
					if field, _ := g.field(); field == nil {
						g.deskAction(i, 1)
					}
					return
				}
			}
		}
	}
	if in.Press[38] {
		g.selected = (g.selected + n - 1) % n
		return
	}
	if in.Press[40] || in.Press[9] {
		g.selected = (g.selected + 1) % n
		return
	}
	if field, limit = g.field(); field != nil {
		s := []rune(*field)
		if in.Press[46] {
			s = nil
		}
		if in.Press[8] && len(s) > 0 {
			s = s[:len(s)-1]
		}
		for _, r := range utf16.Decode(in.Chars) {
			if len(s) >= limit || !unicode.IsPrint(r) || r == '|' || r == utf8.RuneError {
				continue
			}
			if field == &d.importKey {
				r = unicode.ToLower(r)
				if !strings.ContainsRune("0123456789abcdef", r) {
					continue
				}
			}
			if field == &d.code && (r < '0' || r > '9') {
				continue
			}
			s = append(s, r)
		}
		*field = string(s)
		if in.Press[13] {
			g.selected++
			if g.scene == ProfilePage || g.scene == ImportPage {
				g.selected = 2
			}
			g.deskAction(g.selected, 1)
		}
		return
	}
	if in.Press['L'] && (g.scene == Welcome || g.scene == PilotHub) {
		g.language(1)
		return
	}
	delta := 0
	if in.Press[37] {
		delta = -1
	}
	if in.Press[39] {
		delta = 1
	}
	if delta != 0 {
		if g.scene == WorldPage && g.selected < 3 || g.scene == ProfilePage && g.selected == 1 {
			g.deskAction(g.selected, delta)
		} else {
			g.selected = (g.selected + delta + n) % n
		}
	} else if in.Press[13] || in.Press[32] {
		g.deskAction(g.selected, 1)
	}
}
func (g *Game) openHub() {
	if g.logged() {
		g.enterDesk(PilotHub)
	} else {
		g.enterDesk(Welcome)
		g.resumeRememberedSession()
	}
}
func (g *Game) deskAction(i, dir int) {
	soundEffect("click")
	d := &g.desk
	switch g.scene {
	case Welcome:
		switch i {
		case 0:
			g.enter(Home)
		case 1:
			g.enterDesk(EmailPage)
		case 2, 3:
			g.request("oauth", "POST", "oauth/start", map[string]string{"provider": []string{"google", "microsoft"}[i-2]})
		case 4:
			g.enterDesk(ProfilePage)
		case 5:
			g.openLanguages()
		case 6:
			g.openLobby()
		case 8:
			g.checkConnection()
		case 7:
			g.openPass()
		}
	case LanguagePage:
		if i < len(languages) {
			g.Lang = i
			g.save()
		}
		g.enterDesk(d.backScene)
	case ServicePage:
		if i == 0 {
			g.checkConnection()
		} else {
			g.enterDesk(Welcome)
		}
	case EmailPage:
		switch i {
		case 1:
			if !strings.Contains(d.email, "@") {
				g.notify("invalid")
				return
			}
			g.request("sendCode", "POST", "email/start", map[string]string{"email": strings.TrimSpace(d.email)})
		case 3:
			if len(d.code) != 6 {
				g.notify("invalid")
				return
			}
			g.request("login", "POST", "email/verify", map[string]string{"email": strings.TrimSpace(d.email), "code": d.code})
		case 4:
			d.email = ""
			d.code = ""
			g.enterDesk(Welcome)
		}
	case ProfilePage:
		switch i {
		case 1:
			d.avatar = (d.avatar + dir + 12) % 12
		case 2:
			d.name = strings.TrimSpace(d.name)
			if !validName(d.name) {
				g.notify("invalid")
				return
			}
			if g.logged() {
				g.request("profile", "PUT", "me", map[string]any{"name": d.name, "avatar": d.avatar})
			} else {
				d.user = PilotInfo{Name: d.name, Avatar: d.avatar}
				if g.path != "" {
					g.saveError = !writePrivate(filepath.Join(filepath.Dir(g.path), "guest.json"), d.user)
				}
				g.enterDesk(Welcome)
			}
		case 3:
			g.openHub()
		}
	case PilotHub:
		switch i {
		case 0:
			g.enterDesk(WorldPage)
		case 1:
			g.enterDesk(ProfilePage)
		case 2:
			if d.conflict {
				g.enterDesk(ConflictPage)
			} else if d.dirty {
				d.later = 0
			} else {
				g.notify("synced")
			}
		case 3:
			d.target = PilotInfo{}
			d.message = ""
			d.backScene = PilotHub
			g.enterDesk(LetterPage)
		case 4:
			g.enterDesk(PlayersPage)
		case 5:
			g.flushProgress()
			g.signOut()
		case 6:
			g.enter(Home)
		case 7:
			g.enterDesk(SwitchPage)
		case 8:
			g.openPass()
		}
	case SwitchPage:
		if i == 0 {
			g.switchAccount()
		} else {
			g.enterDesk(PilotHub)
		}
	case OrbitPage:
		g.passAction(i)
	case ImportPage:
		g.importPass(i)
	case WorldPage:
		switch i {
		case 0:
			g.Level = (g.Level + dir + 6) % 6
		case 1:
			g.Difficulty = (g.Difficulty + dir + 3) % 3
		case 2:
			d.region = (d.region + dir + 4) % 4
		case 3:
			g.findRace()
		case 4:
			g.openHub()
		}
	case SearchPage:
		g.closeOnline()
		g.enterDesk(WorldPage)
	case LetterPage:
		if i == 1 {
			msg := strings.TrimSpace(d.message)
			if utf8.RuneCountInString(msg) < 3 {
				g.notify("invalid")
				return
			}
			if d.target.ID != "" {
				g.request("report", "POST", "report", map[string]string{"target": d.target.ID, "reason": msg})
			} else {
				g.request("feedback", "POST", "feedback", map[string]string{"message": msg})
			}
		} else if i == 2 {
			g.enterDesk(d.backScene)
		}
	case ConflictPage:
		if i == 2 {
			g.enterDesk(PilotHub)
		} else {
			g.resolveSave(i == 0)
		}
	case PlayersPage:
		if i < len(d.recent) {
			d.target = d.recent[i]
			d.message = ""
			d.backScene = PlayersPage
			g.enterDesk(LetterPage)
		} else {
			g.openHub()
		}
	}
}
func (g *Game) openLanguages() {
	g.desk.backScene = g.scene
	g.enterDesk(LanguagePage)
	g.selected = g.Lang
}
func (g *Game) deskButtons() []Button {
	d, t := &g.desk, g.t
	var a []Button
	row := func(y int, s string) { a = append(a, Button{365, y, 550, 48, s}) }
	half := func(y int, l, r string) { a = append(a, Button{365, y, 267, 48, l}, Button{648, y, 267, 48, r}) }
	input := func(i int, label, v string) string {
		if g.selected == i && g.clock/28%2 == 0 {
			v += "_"
		}
		if utf8.RuneCountInString(v) > 32 {
			v = "..." + string([]rune(v)[utf8.RuneCountInString(v)-30:])
		}
		if v == "" {
			return t(label)
		}
		return v
	}
	switch g.scene {
	case Welcome:
		a = []Button{{83, 307, 430, 57, t("enterNow")}, {305, 378, 208, 48, t("signup")}, {83, 439, 208, 47, "Google"}, {305, 439, 208, 47, "Microsoft"}, {83, 500, 430, 47, t("pilot") + "  /  " + d.user.Name}, {1025, 40, 190, 43, languages[g.Lang]}, {83, 560, 430, 44, t("lan")}, {83, 378, 208, 48, "Orbit ID"}, {83, 616, 430, 44, t("networkRetry")}}
	case ServicePage:
		half(535, t("networkRetry"), t("back"))
	case OrbitPage, ImportPage:
		return g.passButtons()
	case LanguagePage:
		for j, v := range languages {
			a = append(a, Button{81 + (j%5)*226, 170 + (j/5)*74, 214, 57, v})
		}
		row(598, t("back"))
	case EmailPage:
		row(228, input(0, "email", d.email))
		row(290, t("sendCode"))
		row(379, input(2, "verify", d.code))
		half(455, t("login"), t("back"))
	case ProfilePage:
		row(309, input(0, "display", d.name))
		row(370, fmt.Sprintf("<      %s    %02d / 12       >", t("avatar"), d.avatar+1))
		half(445, t("savePilot"), t("back"))
	case PilotHub:
		row(293, t("public"))
		half(355, t("pilot"), t("retrySync"))
		half(416, t("feedback"), t("report"))
		half(482, t("logout"), t("menu"))
		if d.recovery != "" {
			half(542, t("switchAccount"), t("orbitKey"))
		} else {
			row(542, t("switchAccount"))
		}
	case SwitchPage:
		half(455, t("switchAccount"), t("cancel"))
	case WorldPage:
		row(225, t("route")+"|"+g.route(g.Level))
		row(287, t("diff")+"|"+g.difficulty())
		row(349, t("region")+"|"+t([]string{"global", "asia", "europe", "america"}[d.region]))
		half(440, t("match"), t("back"))
	case SearchPage:
		row(582, t("cancel"))
	case LetterPage:
		row(244, input(0, "feedback", d.message))
		half(500, t("send"), t("back"))
	case ConflictPage:
		row(265, t("localCopy")+"|"+summary(g.Profile))
		row(338, t("remoteCopy")+"|"+summary(d.remote))
		row(465, t("back"))
	case PlayersPage:
		for i, p := range d.recent {
			row(160+i*55, p.Name+"|"+t("report"))
		}
		row(570, t("back"))
	}
	return a
}
func summary(p Profile) string { return fmt.Sprintf("%d *   /   %d G", p.stars(), p.CreditsG) }
func (u *UI) pilotIcon(x, y, r, id int) {
	c := []uint32{0x55ecff, 0xffa236, 0x57ffae, 0xb296ff, 0xff578f, 0xebdb40}[id%6]
	X, Y, R := float64(x), float64(y), float64(r)
	u.circle(X, Y, R+3, R+4, ink, 240)
	u.circle(X, Y, R, 1.7, c, 246)
	// Twelve helmet patches in two silhouettes with distinct visor colors.
	u.circle(X, Y, R*.70, R*.78, c, 240)
	u.tile(x-r*3/5, y-r/4, r*6/5, r*3/5, r/5, ink, 256)
	u.line(X-.36*R, Y-.08*R, X+.05*R, Y-.08*R, 2, white, 230)
	u.line(X-.23*R, Y+.52*R, X+.23*R, Y+.52*R, 2, ink, 240)
	if id >= 6 {
		for _, s := range []float64{-1, 1} {
			u.line(X+s*.46*R, Y-.42*R, X+s*.74*R, Y-.8*R, R*.18, c, 256)
			u.line(X+s*.2*R, Y-.57*R, X+s*.33*R, Y-.26*R, R*.13, white, 240)
		}
	}
}
func (g *Game) drawDesk() {
	d, t, u := &g.desk, g.t, &g.ui
	if g.scene == Welcome {
		shadeLeft(u.px, u.w, u.h, int(845*u.s))
		u.logo(83, 60)
		u.typeAt(80, 150, 78, white, 0x9feaff, "ORBIT", -1, .19)
		u.typeAt(80, 223, 78, cyan, 0x1999fc, "RUSH", -1, .19)
		u.text(326, 240, 16, white, "1.2    /    WORLD")
		u.fit(85, 275, 17, 445, white, t("guestHint"), -1)
		u.pilotIcon(958, 61, 22, d.user.Avatar)
		u.fit(916, 61, 18, 235, white, d.user.Name, 1)
		u.fit(1195, 645, 17, 504, white, "L   /   "+t("language")+"       F11   /   "+t("full"), 1)
	} else {
		u.darken()
		key := map[int]string{PilotHub: "account", EmailPage: "signup", ProfilePage: "pilot", WorldPage: "public", SearchPage: "pendingRace", LetterPage: "feedback", ConflictPage: "conflict", PlayersPage: "players", LanguagePage: "language", ServicePage: "accountMethod", SwitchPage: "switchAccount"}[g.scene]
		if g.scene == LetterPage && d.target.ID != "" {
			key = "report"
		}
		if g.scene == OrbitPage || g.scene == ImportPage {
			g.heading("ORBIT    /    WORLD", "Orbit ID")
		} else {
			g.heading("ORBIT    /    WORLD", t(key))
		}
		if g.scene != LanguagePage && g.scene != SearchPage {
			u.tile(300, 145, 680, 490, 17, ink, 182)
		}
		switch g.scene {
		case ServicePage:
			g.drawServices()
		case OrbitPage, ImportPage:
			g.drawPass()
		case EmailPage:
			u.center(640, 193, 18, cyan, t("email"))
			u.center(640, 355, 16, muted, t("verify"))
		case ProfilePage:
			u.pilotIcon(640, 209, 44, d.avatar)
			u.fit(640, 281, 18, 600, white, t("display"), 0)
			label := "guestHint"
			if g.logged() {
				label = "publicHint"
			}
			u.fit(640, 550, 17, 602, amber, t(label), 0)
		case PilotHub:
			u.pilotIcon(413, 212, 42, d.user.Avatar)
			u.fit(486, 196, 26, 402, white, d.user.Name, -1)
			u.fit(486, 239, 17, 404, cyan, g.status(), -1)
			u.fit(640, 612, 16, 580, amber, t("publicHint"), 0)
		case SwitchPage:
			u.fit(640, 202, 23, 580, white, d.user.Name, 0)
			u.fit(640, 275, 18, 580, cyan, t("switchHint"), 0)
			u.fit(640, 315, 17, 580, amber, t("switchSeparate"), 0)
		case WorldPage:
			u.fit(640, 179, 18, 590, cyan, "02 - 08     /     "+t("publicHint"), 0)
			u.fit(640, 536, 16, 588, muted, t("lanRule"), 0)
		case SearchPage:
			g.drawRoom()
		case LetterPage:
			tag := t("feedback")
			if d.target.ID != "" {
				tag = t("reason") + "    /    " + d.target.Name
			}
			u.fit(640, 192, 20, 580, white, tag, 0)
			s := []rune(d.message)
			for i := 0; i < len(s); i += 30 {
				u.fit(367, 315+i/30*21, 16, 546, muted, string(s[i:min(i+30, len(s))]), -1)
			}
			u.right(911, 575, 16, cyan, fmt.Sprintf("%d / 240", len(s)))
		case PlayersPage:
			if len(d.recent) == 0 {
				u.fit(640, 295, 22, 554, muted, t("pendingRace"), 0)
			}
		case ConflictPage:
			u.center(640, 194, 19, amber, t("cloud"))
		}
	}
	g.commonButtons()
	if d.job != nil {
		u.darken()
		u.tile(335, 192, 610, 389, 18, ink, 248)
		for i := 0; i < 16; i++ {
			a := float64(g.clock)*.09 + float64(i)*pi/8
			u.circle(640+46*cos(a), 326+46*sin(a), 4, 5, cyan, 32+14*i)
		}
		u.fit(640, 432, 24, 556, white, t(d.jobLabel), 0)
		u.tile(493, 492, 294, 56, 10, 0x284975, 250)
		u.center(640, 520, 18, white, t("cancel"))
	}
}
