package main

import (
	"fmt"
	"math"
)

// 仪表始终使用逻辑分辨率。所有动态文字都预留宽度，避免长译文盖住数值。
func (g *Game) hud() {
	r, u := &g.run, &g.ui
	if r.Flash > 0 {
		for i := 0; i < 60; i++ {
			a := (60 - i) * r.Flash / 10
			u.box(i, 0, 1, 720, 0xff1527, a)
			u.box(1279-i, 0, 1, 720, 0xff1527, a)
			u.box(0, i, 1280, 1, 0xff1527, a)
			u.box(0, 719-i, 1280, 1, 0xff1527, a)
		}
	}
	g.hudScoreboard()
	g.hudMeters()

	if r.Intro > 0 {
		u.tile(316, 188, 648, 122, 14, ink, 225)
		title := g.route(g.currentMap())
		goal := fmt.Sprintf(g.t("hudGoal"), g.target())
		if r.Endless {
			title = g.t("hudEndless")
			goal = g.t("hudEndGoal")
		}
		if g.mode == Duel {
			key := "hudDuel"
			if g.netRace != nil {
				key = "public"
			}
			title = g.t(key) + "   /   " + title
		}
		u.fit(640, 226, 30, 590, white, title+"  ·  "+g.difficulty(), 0)
		u.fit(640, 274, 19, 588, cyan, goal, 0)
		u.tile(602, 326, 76, 68, 12, ink, 214)
		u.center(640, 359, 43, white, fmt.Sprint((r.Intro+59)/60))
		return
	}
	g.hudAim()
	var tip string
	if b := &r.Boss; b.active() {
		u.tile(431, 91, 418, 35, 6, ink, 225)
		u.fit(447, 108, 15, 92, white, g.t("hudBoss"), -1)
		u.box(550, 104, 278, 9, 0x4d2140, 250)
		u.box(550, 104, 278*b.HP/max(1, b.MaxHP), 9, 0xff4c6a, 256)
		tip = g.t("hudBossTip")
	} else if r.Tick < 390 {
		if r.Endless {
			tip = g.t("hudEndTip")
		} else if g.Level == 0 {
			tip = g.t("hudGuide")
		}
	}
	if tip != "" {
		u.tile(341, 624, 598, 43, 7, ink, 215)
		u.fit(640, 645, 16, 561, white, tip, 0)
	}
	if r.Toast > 0 {
		u.tile(468, 136, 344, 39, 7, ink, 221)
		u.fit(640, 155, 18, 315, white, r.Message, 0)
	}
}

func (g *Game) hudScoreboard() {
	r, u := &g.run, &g.ui
	level := g.currentMap()
	accent := themes[level]
	u.tile(32, 28, 246, 75, 10, ink, 222)
	u.box(32, 47, 4, 39, accent, 256)
	u.fit(52, 49, 14, 155, accent, g.t("hudScore"), -1)
	u.fit(52, 78, 29, 139, white, fmt.Sprintf("%06d", r.Score), -1)
	if r.Combo >= 2 {
		u.fit(259, 77, 20, 62, amber, fmt.Sprintf("×%d", r.Combo), 1)
	}
	if r.Found {
		u.hudDiamond(248, 48, 7, amber)
	}
	if g.mode == Duel && g.netRace == nil {
		u.tile(32, 111, 246, 54, 8, ink, 225)
		u.fit(52, 127, 13, 206, 0xff92c7, g.t("hudDuel"), -1)
		status := g.t("hudWaiting")
		if g.lost {
			status = g.t("hudDisconnected")
		} else if g.peerReady {
			status = fmt.Sprintf("%s    %06d", g.t("hudPeer"), g.peer.Score)
		}
		u.fit(52, 149, 16, 206, white, status, -1)
	}

	u.tile(998, 28, 183, 75, 10, ink, 222)
	target, label := g.target(), g.t("hudTarget")
	c := uint32(white)
	if r.Endless {
		target, label = r.Passed, g.t("hudThrough")
	} else if r.Hits >= target {
		c = 0x7effb4
	}
	u.fit(1017, 49, 14, 147, accent, label, -1)
	u.fit(1017, 78, 25, 147, c, fmt.Sprintf("%02d / %02d", r.Hits, target), -1)
	u.tile(1194, 28, 54, 52, 7, ink, 223)
	u.box(1211, 44, 6, 20, white, 256)
	u.box(1224, 44, 6, 20, white, 256)
	u.tile(408, 28, 464, 54, 11, ink, 214)
	// 无限模式没有终点，十格进度条只表示当前区域已经经过的环。
	title := fmt.Sprintf("%02d    %s", level+1, g.route(level))
	distance := max(0, int(r.Length-r.Distance))
	if r.Endless {
		title = fmt.Sprintf(g.t("hudSector"), r.Passed/10+1) + "    " + g.route(level)
		distance = int(r.Distance)
		for j := 0; j < 10; j++ {
			col := uint32(0x476380)
			if j < r.Passed%10 {
				col = accent
			}
			u.box(428+j*43, 66, 38, 5, col, 256)
		}
	} else {
		u.box(428, 66, 424, 5, 0x476380, 225)
		u.box(428, 66, int(424*sat(r.Distance/max(1., r.Length))), 5, accent, 256)
	}
	u.fit(428, 49, 16, 295, white, title, -1)
	u.fit(851, 49, 16, 119, white, fmt.Sprintf("%d m", distance), 1)
}
func (g *Game) hudMeters() {
	r, u := &g.run, &g.ui
	hull := g.maxHP()
	u.tile(32, 620, 258, 58, 10, ink, 225)
	u.fit(53, 639, 16, 139, white, g.t("hudHull"), -1)
	u.fit(268, 639, 15, 73, white, fmt.Sprintf("%d / %d", r.HP, hull), 1)
	for i := 0; i < hull; i++ {
		c := uint32(0x314d68)
		if i < r.HP {
			c = 0x49f4ce
			if r.HP < 3 {
				c = 0xff574a
			}
		}
		x := 53 + i*220/hull
		u.tile(x, 657, 53+(i+1)*220/hull-x-4, 10, 3, c, 256)
	}
	u.tile(990, 620, 258, 58, 10, ink, 222)
	c := uint32(cyan)
	label := g.t("hudEnergy")
	value := fmt.Sprintf("%d%%", r.Energy)
	fill := r.Energy * 214 / 100
	if r.Shield > 0 {
		c = 0x68ffba
		label = g.t("hudActive")
		value = fmt.Sprintf("%.1f s", math.Ceil(float64(r.Shield)/6)/10)
		fill = 214 * r.Shield / g.shieldTicks()
	} else if r.Energy >= 100 {
		c = amber
		value = "SHIFT"
		label = g.t("hudReady")
	}
	u.fit(1012, 639, 16, 146, c, label, -1)
	u.fit(1225, 639, 17, 62, c, value, 1)
	u.box(1012, 657, 214, 10, 0x344966, 256)
	u.box(1012, 657, min(214, fill), 10, c, 256)
}

// 金色晶片使用偏置标签和短引线，不覆盖星环中心与瞄准点。
func (u *UI) hudDiamond(x, y, r float64, c uint32) {
	for _, s := range []float64{-1, 1} {
		u.line(x, y-r, x+s*r, y, 2, c, 256)
		u.line(x, y+r, x+s*r, y, 2, c, 256)
	}
}
func (g *Game) hudAim() {
	u, r := &g.ui, &g.run
	if o := r.nextGate(); o != nil {
		d := o.Pos.sub(r.Player)
		x, y, _ := u.project(o.Pos)
		align := math.Hypot(d.X, d.Y) <= o.Size
		tint := uint32(amber)
		if align {
			tint = 0x66ffca
		}
		// 在同一个 Z 平面上投影当前航向和星环中心。
		xx, yy, _ := u.project(V{r.Player.X, r.Player.Y, o.Pos.Z})
		u.line(x, y, xx, yy, 1.8, tint, 184)
		u.circle(x, y, 8.5, 2, tint, 255)
		u.circle(xx, yy, 3.5, 4, white, 256)
		if !align {
			a := math.Atan2(y-yy, x-xx)
			for _, s := range []float64{-1, 1} {
				u.line(x, y, x-11*cos(a+s*.57), y-11*sin(a+s*.57), 2.5, tint, 256)
			}
		}
		my := max(198, int(y-o.Size*u.f/u.s/(d.Z+16.5))-23)
		if d.Z >= 4 && x > 60 && x < 1220 && my < 590 {
			u.tile(int(x)-35, my-13, 70, 26, 4, ink, 202)
			u.center(int(x), my, 15, tint, fmt.Sprintf("%d m", int(d.Z)))
		}
	}
	if r.Found || r.Endless {
		return
	}
	for i := range r.Objects {
		o := &r.Objects[i]
		if o.Kind != Shard || o.Dead {
			continue
		}
		dz := o.Pos.Z - r.Distance
		if dz < 1 || dz > 94 {
			continue
		}
		x, y, _ := u.project(o.Pos)
		if x < 52 || x > 1228 || y < 168 || y > 631 {
			return
		}
		dir := 1.
		if x < 640 {
			dir = -1
		}
		cx := clamp(x+dir*143, 118, 1162)
		cy := clamp(y-57, 194, 575)
		u.line(x, y-9, cx-dir*73, cy, 1.6, amber, 229)
		u.tile(int(cx)-74, int(cy)-14, 148, 28, 6, ink, 224)
		u.hudDiamond(cx-58, cy, 5, amber)
		u.fit(int(cx)+7, int(cy), 14, 119, amber, g.t("hudShard"), 0)
		break
	}
}

func (g *Game) report() {
	r, u := &g.run, &g.ui
	heading, col := g.t("hudFailed"), uint32(0xff946f)
	sub := fmt.Sprintf(g.t("hudGoalMissed"), g.target())
	best, total := g.stats().Best, g.count()
	if r.Endless {
		heading, col = g.t("hudEndReport"), cyan
		sub = fmt.Sprintf("%s    ·    %d m", fmt.Sprintf(g.t("hudSector"), r.Passed/10+1), int(r.Distance))
		best, total = g.InfiniteRecord[g.Difficulty].Best, r.Passed
	} else if r.Win {
		heading, col = g.t("hudComplete"), cyan
		if g.Level == routeCount-1 {
			heading = g.t("hudFinal")
		}
		sub = fmt.Sprintf(g.t("hudMedal"), r.Medals)
		if r.Boss.Down {
			sub += "    ·    " + g.t("hudBossDown")
		}
		if r.Found {
			sub += "    ·    " + g.t("hudShard")
		}
	} else if r.HP <= 0 {
		sub = g.t("hudDestroyed")
	}
	record := fmt.Sprintf("%s   %d", g.t("hudBest"), best)
	if r.Record {
		record = g.t("hudNew")
	}
	if g.mode == Duel {
		heading, col = g.t("hudRaceReport"), cyan
		sub = g.duelResult()
		record = g.t("hudWaiting")
		if g.peerReady {
			record = fmt.Sprintf("%s   %d", g.t("hudPeer"), g.peer.Score)
		} else if g.lost {
			record = g.t("hudDisconnected")
		}
	}
	u.tile(273, 112, 734, 488, 24, ink, 233)
	u.box(355, 112, 570, 3, col, 222)
	title := g.route(g.currentMap()) + "   /   " + g.difficulty()
	if r.Endless {
		title = g.t("hudEndless") + "   /   " + title
	}
	u.fit(640, 158, 17, 629, muted, title, 0)
	u.fit(640, 220, 43, 651, col, heading, 0)
	u.fit(640, 278, 19, 654, white, sub, 0)
	u.box(322, 311, 636, 1, muted, 109)
	labels := []string{"hudTotal", "hudRings", "hudCombo", "hudKills"}
	values := []string{fmt.Sprint(r.Score), fmt.Sprintf("%d / %d", r.Hits, total), fmt.Sprint(r.HighCombo), fmt.Sprint(r.Kills)}
	for i, key := range labels {
		x := 391 + i*166
		u.fit(x, 347, 16, 146, muted, g.t(key), 0)
		u.fit(x, 386, 26, 149, white, values[i], 0)
	}
	u.tile(320, 429, 640, 47, 7, 0x182e49, 219)
	u.fit(338, 452, 17, 286, cyan, record, -1)
	u.fit(942, 452, 18, 291, amber, fmt.Sprintf("%s   +%d G", g.t("hudReward"), r.Reward), 1)
}
