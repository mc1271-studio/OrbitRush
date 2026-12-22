package main

import "fmt"

func (g *Game) menuInput(in Input) {
	if in.Press[27] {
		switch g.scene {
		case Home:
			g.selected = 8
		case Pause:
			g.enter(Flight)
			soundEffect("resume")
		case Network:
			if g.room == 0 {
				g.enter(Home)
			} else {
				g.openLobby()
			}
		case Archive:
			g.enter(Stats)
		default:
			g.enter(Home)
		}
		return
	}
	if in.Press['L'] && g.scene != Network {
		g.language(1)
		return
	}
	if g.scene == Pause && in.Press['P'] {
		g.enter(Flight)
		soundEffect("resume")
		return
	}
	if g.scene == Result && in.Press['R'] && g.mode != Duel {
		g.start()
		return
	}
	if g.scene == Hangar && in.Click {
		for j := 0; j < paintCount; j++ {
			if paintSwatch(j).hit(in.X, in.Y) {
				g.selected, g.tint, g.noticeTime = 4, j, 0
				soundEffect("click")
				return
			}
		}
	}
	buttons := g.buttons()
	n := len(buttons)
	if n == 0 {
		return
	}
	if g.mx != in.X || g.my != in.Y || in.Click {
		g.mx, g.my = in.X, in.Y
		for i, b := range buttons {
			if b.hit(in.X, in.Y) {
				g.selected = i
				if in.Click {
					g.act(i, 1)
					return
				}
			}
		}
	}
	if in.Press[38] || in.Press['W'] {
		g.selected = (g.selected + n - 1) % n
	}
	if in.Press[40] || in.Press['S'] || in.Press[9] {
		g.selected = (g.selected + 1) % n
	}
	d := 0
	if in.Press[37] || in.Press['A'] {
		d = -1
	}
	if in.Press[39] || in.Press['D'] {
		d = 1
	}
	if d != 0 {
		switch {
		case g.scene == Choose && g.selected < 3:
			v := (g.routeIndex() + d + 6) % 6
			g.page = v / 3
			g.selected = v % 3
		case g.scene == Hangar:
			if g.selected == 4 || g.selected == 5 {
				g.tint = (g.tint + d + paintCount) % paintCount
			} else {
				g.peek = (g.peek + d + fleetCount) % fleetCount
			}
			g.noticeTime = 0
		case g.scene == Settings && g.selected < 6 || g.scene == Stats && g.selected == 0 || g.scene == Choose && g.selected == 3 || g.scene == Network && g.room == 0 && g.selected < 2:
			g.act(g.selected, d)
			return
		default:
			g.selected = (g.selected + d + n) % n
		}
	}
	if in.Press[13] || in.Press[32] {
		g.act(g.selected, 1)
	}
}
func (g *Game) language(d int) {
	g.Lang = (g.Lang + d + len(languages)) % len(languages)
	g.save()
	soundEffect("click")
}
func (g *Game) act(i, d int) {
	soundEffect("click")
	g.noticeTime = 0
	switch g.scene {
	case Home:
		switch i {
		case 0, 1:
			g.mode = i
			g.enter(Choose)
		case 2:
			g.openLobby()
		case 3:
			g.enter(Hangar)
			g.selected = 2
		case 4:
			g.enter(Stats)
		case 5:
			g.enter(Guide)
		case 6:
			g.enter(Settings)
		case 7:
			g.enter(Credits)
		case 8:
			g.Quit = true
		case 9:
			g.openLanguages()
		case 10:
			g.openHub()
		case 11:
			if g.logged() {
				g.enterDesk(WorldPage)
			} else {
				g.enterDesk(Welcome)
				g.notify("needLogin")
			}
		}
	case Choose:
		if i < 3 {
			g.Level = g.page*3 + i
			g.start()
		} else if i == 3 {
			g.Difficulty = (g.Difficulty + d + 3) % 3
			g.save()
		} else if i == 4 {
			g.page = 1 - g.page
			g.selected = 0
		} else {
			g.enter(Home)
		}
	case Guide, Credits:
		g.enter(Home)
	case Network:
		g.networkAction(i, d)
	case Hangar:
		switch i {
		case 0:
			g.peek = (g.peek + fleetCount - 1) % fleetCount
		case 1:
			g.peek = (g.peek + 1) % fleetCount
		case 2, 3:
			g.shop(i - 2)
		case 4:
			g.tint = (g.tint + d + paintCount) % paintCount
		case 5:
			g.shop(2)
		case 6:
			g.enter(Home)
		}
	case Stats:
		switch i {
		case 0:
			g.Difficulty = (g.Difficulty + d + 3) % 3
			g.save()
		case 1:
			g.enter(Archive)
		case 2:
			g.enter(Home)
		}
	case Archive:
		if i >= 3 {
			g.enter(Stats)
		} else if g.Films&(1<<i) != 0 {
			g.film = i
			g.replay = true
			g.enter(Ending)
		} else {
			g.notify("secret")
		}
	case Settings:
		switch i {
		case 0:
			g.language(d)
			return
		case 1:
			g.HD = !g.HD
		case 2:
			g.ToggleFull = true
		case 3:
			g.Auto = !g.Auto
		case 4:
			g.Mute = !g.Mute
			g.audio()
		case 5:
			for k := 0; k < paintCount; k++ {
				g.Paint = (g.Paint + d + paintCount) % paintCount
				if g.hasPaint(g.Paint) {
					break
				}
			}
		case 6:
			g.enter(Intro)
		case 7:
			g.enter(Home)
		}
		g.save()
	case Pause:
		switch i {
		case 0:
			g.enter(Flight)
			soundEffect("resume")
		case 1:
			if g.mode == Duel {
				g.enter(Home)
			} else if g.mode == Infinite {
				g.finish()
			} else {
				g.start()
			}
		case 2:
			g.enter(Home)
		}
	case Result:
		if g.mode == Duel {
			if g.netRace != nil {
				g.closeOnline()
				if i == 0 {
					g.enterDesk(WorldPage)
				} else if i == 2 {
					g.enterDesk(PlayersPage)
				} else {
					g.enter(Home)
				}
				return
			}
			if i == 0 {
				g.openLobby()
			} else {
				g.enter(Home)
			}
			return
		}
		switch i {
		case 0:
			if g.run.Win && g.Level < 5 {
				g.Level++
			}
			g.start()
		case 1:
			g.enter(Choose)
		case 2:
			g.enter(Home)
		}
	}
}
func (g *Game) buttons() []Button {
	if g.scene >= Welcome {
		return g.deskButtons()
	}
	t := g.t
	switch g.scene {
	case Home:
		var b []Button
		for i, k := range []string{"campaign", "infinite", "lan", "hangar"} {
			b = append(b, Button{78, 282 + 59*i, 349, 49, t(k)})
		}
		for i, k := range []string{"log", "guide", "settings", "credits"} {
			b = append(b, Button{78 + 178*(i%2), 530 + 45*(i/2), 171, 37, t(k)})
		}
		return append(b, Button{78, 624, 169, 32, t("quit")}, Button{1027, 38, 193, 41, languages[g.Lang]}, Button{486, 38, 270, 41, g.desk.user.Name}, Button{878, 581, 340, 55, t("public")})
	case Choose:
		var b []Button
		for i := 0; i < 3; i++ {
			b = append(b, Button{111 + i*361, 187, 336, 287, g.route(g.page*3 + i)})
		}
		return append(b, Button{235, 513, 319, 51, t("diff") + "    " + g.difficulty()}, Button{574, 513, 253, 51, fmt.Sprintf("%s   %d / 2", t("mapPage"), g.page+1)}, Button{847, 513, 189, 51, t("back")})
	case Hangar:
		equip := t("equip")
		if g.peek == g.Plane {
			equip = t("active")
		} else if !g.has(g.peek) {
			equip = fmt.Sprintf("%s    %d G", t("buy"), prices[g.peek])
		}
		upgrade := t("max")
		if g.Rank[g.peek] < 3 {
			upgrade = fmt.Sprintf("%s   %d %s", t("upgrade"), g.upgradeCost(g.peek), t("stars"))
		}
		color := t("apply")
		if !g.hasPaint(g.tint) {
			color = t("buy") + "   60 G"
		} else if g.Paint == g.tint {
			color = t("active")
		}
		return []Button{{73, 165, 51, 49, "<"}, {412, 165, 51, 49, ">"}, {73, 382, 390, 50, equip}, {73, 444, 390, 44, upgrade}, {73, 503, 200, 45, g.paint(g.tint)}, {283, 503, 180, 45, color}, {73, 573, 390, 44, t("back")}}
	case Network:
		return g.networkButtons()
	case Settings:
		mode := "1280 × 720"
		if g.HD {
			mode = "1920 × 1080"
		}
		on := func(ok bool) string {
			if ok {
				return t("on")
			}
			return t("off")
		}
		list := []string{t("language") + "|" + languages[g.Lang], t("resolution") + "|" + mode, t("screen") + "|" + t("full") + "   F11", t("auto") + "|" + on(g.Auto), t("audio") + "|" + on(!g.Mute), t("paint") + "|" + g.paint(g.Paint), t("intro") + "|" + t("play"), t("menu")}
		var b []Button
		for i, v := range list {
			b = append(b, Button{343, 169 + i*58, 594, 47, v})
		}
		return b
	case Stats:
		return []Button{{249, 560, 290, 50, t("diff") + "    " + g.difficulty()}, {555, 560, 255, 50, t("archive")}, {826, 560, 190, 50, t("back")}}
	case Archive:
		var b []Button
		for i := 0; i < 3; i++ {
			label := "???"
			if g.Films&(1<<i) != 0 {
				label = t(fmt.Sprintf("end%d", i))
			}
			b = append(b, Button{333, 250 + i*78, 614, 61, fmt.Sprintf("0%d    /    %s", i+1, label)})
		}
		return append(b, Button{512, 542, 256, 51, t("back")})
	case Guide:
		return []Button{{505, 590, 270, 50, t("menu")}}
	case Credits:
		return []Button{{505, 592, 270, 50, t("menu")}}
	case Pause:
		b := []Button{{468, 302, 344, 55, t("resume")}, {468, 372, 344, 55, t("retry")}, {468, 442, 344, 55, t("menu")}}
		if g.mode == Infinite {
			b[1].label = t("cashout")
		}
		if g.mode == Duel {
			b[1].label = t("leave")
			return b[:2]
		}
		return b
	case Result:
		if g.mode == Duel {
			if g.netRace != nil {
				return []Button{{320, 509, 203, 52, t("lobby")}, {538, 509, 204, 52, t("menu")}, {757, 509, 202, 52, t("report")}}
			}
			return []Button{{360, 506, 264, 54, t("lobby")}, {657, 506, 264, 54, t("menu")}}
		}
		next := t("retry")
		if g.run.Win && g.Level < 5 {
			next = t("next")
		}
		return []Button{{303, 506, 212, 53, next}, {534, 506, 212, 53, t("choose")}, {765, 506, 212, 53, t("menu")}}
	}
	return nil
}
