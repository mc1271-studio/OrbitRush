package main

// 仅在用户点击创建或连接后申请套接字，离开房间时关闭。
// 飞行逻辑各自执行，不把对手的数据写入自己的奖励和记录。
type Race struct {
	addresses       []string
	adapter         int
	link            *Link
	peer            RaceState
	peerReady, lost bool
	room            int
	ip, pin         string
}

func (g *Game) disconnect() {
	if g.link != nil {
		g.link.Close()
	}
	g.Race = Race{ip: g.ip}
}
func (g *Game) openLobby() {
	g.disconnect()
	g.mode = Duel
	g.addresses = localRoomIPs()
	g.enter(Network)
}
func (g *Game) pollRace() {
	for g.link != nil {
		select {
		case ev := <-g.link.Events:
			switch ev.Kind {
			case "start":
				if g.scene != Network {
					continue
				}
				g.Level, g.Difficulty = ev.Config.Level, ev.Config.Difficulty
				g.start()
				g.sendRace()
			case "peer":
				g.peer = ev.State
				g.peerReady = true
			case "error":
				g.link.Close()
				g.link = nil
				if g.scene == Network {
					g.room = 0
					g.selected = 0
					g.notify("netFail")
				} else if !g.peer.Done {
					g.lost = true
					g.notify("lost")
				}
			}
		default:
			return
		}
	}
}
func (g *Game) sendRace() {
	if g.netRace != nil {
		g.sendOnline()
		return
	}
	if g.link == nil {
		return
	}
	r := &g.run
	g.link.Send(RaceState{X: r.Player.X, Y: r.Player.Y, Distance: r.Distance, HP: max(0, r.HP), Hits: r.Hits, Score: r.Score, Plane: g.Plane, Paint: g.Paint, Done: g.scene == Result, Win: r.Win})
}
func (g *Game) duelResult() string {
	if g.lost {
		return g.t("lost")
	}
	if !g.peer.Done {
		return g.t("peerWait")
	}
	if g.run.Win == g.peer.Win && g.run.Score == g.peer.Score {
		return g.t("draw")
	}
	if g.run.Win && !g.peer.Win || g.run.Win == g.peer.Win && g.run.Score > g.peer.Score {
		return g.t("won")
	}
	return g.t("lostRace")
}
func (g *Game) networkAction(i, d int) {
	switch g.room {
	case 0:
		switch i {
		case 0:
			g.Level = (g.Level + d + 6) % 6
		case 1:
			g.Difficulty = (g.Difficulty + d + 3) % 3
		case 2:
			l, err := hostAt(g.addresses[g.adapter], RaceConfig{g.Level, g.Difficulty})
			if err != nil {
				g.notify("hostFail")
				return
			}
			g.link = l
			g.room = 1
			g.selected = 0
			g.noticeTime = 0
		case 3:
			g.room = 2
			g.pin = ""
			g.selected = 0
			g.noticeTime = 0
		case 4:
			g.adapter = (g.adapter + len(g.addresses) + d) % len(g.addresses)
		case 5:
			g.enter(Home)
		}
	case 2:
		if i == 2 {
			l, err := joinLink(g.ip, g.pin)
			if err != nil {
				g.notify("badAddress")
				return
			}
			g.link = l
			g.room = 3
			g.selected = 0
			g.noticeTime = 0
		} else if i == 3 {
			g.openLobby()
		}
	default:
		g.openLobby()
	}
}
func (g *Game) lobbyInput(in Input) bool {
	if g.room != 2 || g.selected > 1 {
		return false
	}
	s := &g.ip
	maxN := 15
	if g.selected == 1 {
		s = &g.pin
		maxN = 4
	}
	if in.Press[13] {
		g.selected++
		return true
	}
	if in.Press[8] && len(*s) > 0 {
		*s = (*s)[:len(*s)-1]
		return true
	}
	if in.Press[46] {
		*s = ""
		return true
	}
	for i := 0; i < 10; i++ {
		if (in.Press['0'+i] || in.Press[96+i]) && len(*s) < maxN {
			*s += string(rune('0' + i))
			return true
		}
	}
	if g.selected == 0 && (in.Press[190] || in.Press[110]) && len(*s) < 15 {
		*s += "."
		return true
	}
	return false
}
func (g *Game) networkButtons() []Button {
	t := g.t
	switch g.room {
	case 0:
		ip := "127.0.0.1"
		if len(g.addresses) > g.adapter {
			ip = g.addresses[g.adapter]
		}
		return []Button{{373, 206, 534, 49, t("route") + "|" + g.route(g.Level)}, {373, 266, 534, 49, t("diff") + "|" + g.difficulty()}, {373, 403, 260, 52, t("host")}, {647, 403, 260, 52, t("join")}, {373, 326, 534, 49, "IPv4    /    TCP 31271|" + ip}, {505, 502, 270, 49, t("back")}}
	case 2:
		fields := []string{g.ip, g.pin}
		if g.selected < 2 && g.clock/30%2 == 0 {
			fields[g.selected] += "_"
		}
		return []Button{{355, 235, 570, 57, "IPv4|" + fields[0]}, {355, 308, 570, 57, t("pin") + "|" + fields[1]}, {355, 410, 275, 55, t("connect")}, {650, 410, 275, 55, t("back")}}
	default:
		return []Button{{507, 477, 266, 52, t("cancel")}}
	}
}
func (g *Game) lobby() {
	u := &g.ui
	g.heading("LOCAL   DUEL", g.t("lan"))
	switch g.room {
	case 0:
		u.fit(640, 171, 18, 1040, muted, g.t("sameWifi"), 0)
		u.fit(640, 609, 17, 1010, white, g.t("lanRule"), 0)
	case 2:
		u.fit(640, 174, 18, 1000, muted, g.t("enterCode"), 0)
		u.fit(640, 527, 16, 970, muted, g.t("fieldTip"), 0)
	case 1:
		u.tile(342, 187, 596, 248, 18, ink, 211)
		u.center(640, 231, 20, muted, g.t("waiting"))
		if g.link != nil {
			u.center(640, 295, 39, white, g.link.Address)
			u.center(640, 374, 28, amber, g.t("pin")+"    "+g.link.Code)
			if g.link.Address == "127.0.0.1" {
				u.center(640, 575, 17, amber, g.t("noLAN"))
			}
		}
	case 3:
		u.center(640, 323, 27, white, g.t("connecting"))
	}
}
