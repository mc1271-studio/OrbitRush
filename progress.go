package main

import (
	"encoding/json"
	"fmt"
	"math"
)

const (
	Campaign = iota
	Infinite
	Duel
)
const routeCount = 6
const fleetCount = 10
const paintCount = 18

type Record struct{ Runs, Wins, Best, Medals int }
type Survival struct{ Runs, Best, Distance, Rings int }
type Profile struct {
	Record                                [3][routeCount]Record
	InfiniteRecord                        [3]Survival
	Mute, Auto, HD                        bool
	Level, Difficulty, Paint, Plane, Lang int
	CreditsG                              int
	Unlocked                              [fleetCount]bool
	Colors                                [paintCount]bool
	Rank                                  [fleetCount]int
	Fragments, Films                      uint8
	Format                                int
}

var reqStars = [fleetCount]int{0, 1, 2, 3, 5, 8, 2, 5, 7, 10}
var prices = [fleetCount]int{0, 75, 130, 200, 300, 475, 125, 280, 425, 580}
var pigments = [paintCount]uint32{
	0x0865db, 0xff5321, 0x9032eb, 0x00be9d, 0xe81758, 0xffbc23,
	0x83d9ff, 0x502593, 0xff95c0, 0xea3011, 0x00baa1, 0xffcc09,
	0xff635b, 0x114f8f, 0xb429ed, 0xffb98d, 0x242a3e, 0xf0fdff,
}
var themes = []uint32{0x41e7ff, 0xff9161, 0xd298ff, 0x87fff1, 0xffce66, 0x77ffba}

func (p Profile) target() int {
	return [3][6]int{{5, 7, 10, 9, 11, 12}, {7, 10, 14, 12, 15, 17}, {9, 14, 19, 16, 19, 22}}[p.Difficulty][p.Level]
}
func (p Profile) count() int      { return []int{12, 16, 21, 18, 21, 24}[p.Level] }
func (p Profile) radius() float64 { return []float64{4.25, 3.55, 3.15}[p.Difficulty] }
func (p Profile) maxHP() int {
	return []int{8, 5, 3}[p.Difficulty] + [fleetCount]int{0, 0, 2, 0, 0, 1, 0, 3, 0, 1}[p.Plane] + p.Rank[p.Plane]/2
}
func (p Profile) speed() float64 {
	return []float64{26, 32, 37, 34, 37, 39}[p.Level] * []float64{.82, 1, 1.17}[p.Difficulty]
}
func (p *Profile) stats() *Record { return &p.Record[p.Difficulty][p.Level] }
func (p Profile) stars() int {
	total := 0
	for _, row := range p.Record {
		for _, rec := range row {
			total += rec.Medals
		}
	}
	return total
}
func (p Profile) has(i int) bool      { return i == 0 || p.Unlocked[i] }
func (p Profile) hasPaint(i int) bool { return i < 3 || p.Colors[i] }
func (p Profile) cadence() int {
	return [fleetCount]int{10, 10, 12, 7, 10, 8, 11, 13, 6, 9}[p.Plane] - p.Rank[p.Plane]/3
}
func (p Profile) shieldTicks() int {
	return [fleetCount]int{240, 240, 240, 240, 350, 300, 230, 275, 228, 360}[p.Plane] + p.Rank[p.Plane]*15
}
func (p Profile) handling() float64 {
	return [fleetCount]float64{1, 1.27, .9, 1, 1.14, 1.17, 1.36, .88, 1.07, 1.1}[p.Plane]
}
func (p Profile) upgradeCost(i int) int { return reqStars[i] + [4]int{2, 5, 9, 0}[p.Rank[i]] }
func (p Profile) route(i int) string    { return p.t(fmt.Sprintf("map%d", i)) }
func (p Profile) plane(i int) string    { return p.t(fmt.Sprintf("jet%d", i)) }
func (p Profile) difficulty() string    { return p.t(fmt.Sprintf("diff%d", p.Difficulty)) }
func (p Profile) paint(i int) string    { return p.t(fmt.Sprintf("paint%d", i)) }
func decodeProfile(data []byte, p *Profile) bool {
	var x Profile
	if json.Unmarshal(data, &x) != nil || x.Format > 2 {
		return false
	}
	x.Level = min(5, max(0, x.Level))
	x.Difficulty = min(2, max(0, x.Difficulty))
	if x.Lang < 0 || x.Lang >= len(languages) {
		x.Lang = 0
	}
	if x.Plane < 0 || x.Plane >= fleetCount || !x.has(x.Plane) {
		x.Plane = 0
	}
	if x.Paint < 0 || x.Paint >= paintCount || !x.hasPaint(x.Paint) {
		x.Paint = 0
	}
	for i := range x.Rank {
		x.Rank[i] = min(3, max(0, x.Rank[i]))
	}
	for d := range x.Record {
		for i := range x.Record[d] {
			rec := &x.Record[d][i]
			rec.Medals = min(3, max(0, rec.Medals))
		}
	}
	// 1.0 的 3×3 记录会自动装入每行前 3 列。按历史星级补发一次 G 币。
	if x.Format < 2 {
		x.CreditsG = 25 * x.stars()
	}
	x.CreditsG = max(0, x.CreditsG)
	x.Format = 2
	*p = x
	return true
}
func (g *Game) routeIndex() int { return g.page*3 + min(2, g.selected) }
func (g *Game) displayPlane() int {
	if g.scene == Hangar {
		return g.peek
	}
	return g.Plane
}
func (g *Game) displayPaint() int {
	if g.scene == Hangar {
		return g.tint
	}
	return g.Paint
}
func (g *Game) currentMap() int {
	if g.mode == Infinite {
		return (g.Level + g.run.Passed/10) % routeCount
	}
	return g.Level
}
func (g *Game) notify(key string) { g.notice = g.t(key); g.noticeTime = 130 }
func (g *Game) shop(action int) {
	i := g.peek
	switch action {
	case 0:
		if !g.has(i) {
			if g.stars() < reqStars[i] {
				g.notify("starsLow")
				return
			}
			if g.CreditsG < prices[i] {
				g.notify("poor")
				return
			}
			g.CreditsG -= prices[i]
			g.Unlocked[i] = true
		}
		g.Plane = i
		g.notify("equipped")
	case 1:
		if !g.has(i) {
			g.notify("lockFirst")
			return
		}
		if g.Rank[i] == 3 {
			g.notify("max")
			return
		}
		if g.stars() < g.upgradeCost(i) {
			g.notify("starsLow")
			return
		}
		g.Rank[i]++
		g.notify("rankUp")
	case 2:
		if !g.hasPaint(g.tint) {
			if g.CreditsG < 60 {
				g.notify("poor")
				return
			}
			g.CreditsG -= 60
			g.Colors[g.tint] = true
		}
		g.Paint = g.tint
		g.notify("painted")
	}
	soundEffect("level")
	g.save()
}
func (g *Game) start() {
	g.run = newRun(g.Profile)
	r := &g.run
	if g.mode == Infinite {
		r.Objects = nil
		r.Boss = Flagship{}
		r.Length = 0
		r.Endless = true
		r.Speed = (26 + float64(g.Difficulty)*5)
		r.rng.Seed(1327 + int64(g.InfiniteRecord[g.Difficulty].Runs*101+g.Level*77))
		r.extend(g.Profile)
		g.InfiniteRecord[g.Difficulty].Runs++
	} else if g.mode == Campaign {
		g.Record[g.Difficulty][g.Level].Runs++
	}
	if g.mode == Duel {
		r.Intro = 180
	}
	g.save()
	g.enter(Flight)
	soundEffect("start")
}
func (g *Game) finish() {
	r := &g.run
	r.Win = !r.Endless && r.HP > 0 && r.Hits >= g.target()
	if r.Win {
		r.Medals = 1
		if r.Hits >= g.count()-2 {
			r.Medals++
		}
		if r.Hits == g.count() && r.Damage == 0 {
			r.Medals++
		}
		r.Score += r.HP*150 + 1000*r.Medals
	}
	g.film = -1
	switch g.mode {
	case Campaign:
		rec := g.stats()
		if r.Win {
			rec.Wins++
			rec.Medals = max(rec.Medals, r.Medals)
			if r.Found {
				g.Fragments |= 1 << g.Level
			}
			if g.Level == 2 && !r.Boss.Down {
				g.film = 1
			}
			if g.Level == 5 {
				g.film = 0
				if g.Fragments == 63 && r.Boss.Down {
					g.film = 2
				}
			}
			if g.film >= 0 {
				g.Films |= 1 << g.film
			}
		}
		r.Record = r.Score > rec.Best
		rec.Best = max(rec.Best, r.Score)
	case Infinite:
		rec := &g.InfiniteRecord[g.Difficulty]
		r.Record = r.Score > rec.Best
		rec.Distance = max(rec.Distance, int(r.Distance))
		rec.Rings = max(rec.Rings, r.Hits)
		rec.Best = max(rec.Best, r.Score)
	}
	r.Reward = r.Hits*3 + r.Kills*2 + r.Medals*25
	if r.Win && r.Found {
		r.Reward += 30
	}
	g.CreditsG += r.Reward
	g.save()
	g.enter(Result)
	soundEffect(g.music)
	if g.mode == Duel {
		g.sendRace()
	}
	if g.film >= 0 {
		g.replay = false
		g.enter(Ending)
	}
}
func (r *Run) extend(p Profile) {
	// 按需产生前方路段。丢弃经过的物体，避免长时间游玩时切片无限增长。
	if r.Length-r.Distance > 260 {
		return
	}
	live := r.Objects[:0]
	for _, o := range r.Objects {
		if !o.Dead || o.Pos.Z > r.Distance-18 {
			live = append(live, o)
		}
	}
	r.Objects = live
	for r.Length-r.Distance < 520 {
		n := r.Generated
		x, y := r.rng.Float64()*16-8, r.rng.Float64()*9-4.5
		gap := max(58., 80-float64(n)/2)
		if n == 0 {
			x = 0
			y = 0
			gap = 91
		}
		v := V{x, y, r.Length + gap}
		r.Length = v.Z
		r.Objects = append(r.Objects, Object{Kind: Gate, Pos: v, Size: p.radius(), Spin: float64(n)})
		mid := v.lerp(r.Last, .47)
		if n > 1 {
			if n%3 == 0 {
				r.Objects = append(r.Objects, Object{Kind: Rock, Pos: mid, Size: 1.52, HP: 3})
			} else {
				r.Objects = append(r.Objects, Object{Kind: Drone, Pos: mid, Size: 1.25, HP: 2})
			}
			if n >= 7 && n%4 == 3 {
				r.Objects = append(r.Objects, Object{Kind: Wall, Pos: V{0, mid.Y + 1.7, v.Z - 22}, Size: 1.15})
			}
			if n%10 == 9 {
				r.Objects = append(r.Objects, Object{Kind: Core, Pos: v.add(V{0, 0, 10}), Size: 2.1})
			}
		}
		r.Generated++
		r.Last = v
	}
}
func (g *Game) renderExtraWorld() {
	r := &g.run
	e := &g.e
	for i := range r.Objects {
		o := &r.Objects[i]
		if o.Kind != Shard || o.Dead || o.Pos.Z-r.Distance > 161 {
			continue
		}
		a := float64(r.Tick) * .036
		p := pose(o.Pos, a, .25, .1)
		for j := 0; j < 4; j++ {
			t := float64(j) * pi * .5
			s := t + pi*.5
			b, c := p.world(V{cos(t) * .95, 0, sin(t) * .95}), p.world(V{cos(s) * .95, 0, sin(s) * .95})
			for _, side := range []float64{-1, 1} {
				e.tri(b, c, p.world(V{0, side * 1.47, 0}), emit+[]uint32{0xff9a21, 0xffcc54, 0xffe582, 0xffee9d}[j])
			}
		}
		e.glow(o.Pos, 3.15, 1.04, 1, 0xff9211)
	}
	if g.mode == Duel && g.peerReady && !g.peer.Done {
		enemy := g.peer
		g.art.prepareFleet(enemy.Plane, enemy.Paint)
		d := clamp(enemy.Distance-r.Distance, -6, 90)
		// 对手以缩小的投影出现在相邻的虚拟航道上，不影响本机的碰撞体。
		place := V{enemy.X, enemy.Y + .7, r.Distance + 8 + d}
		if math.Abs(place.X-r.Player.X) < 1.7 && d < 8 {
			place.X += 2
		}
		e.mesh(g.art.fleet[enemy.Plane][enemy.Paint], pose(place, 0, .04, 0), .63)
		e.glow(place.add(V{0, .8, 0}), 2, 1, .45, 0xff43a3)
	}
}
