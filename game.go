package main

import (
	"encoding/json"
	"fmt"
	"image"
	"math"
	"math/rand"
	"os"
	"path/filepath"
)

const (
	Intro = iota
	Home
	Choose
	Guide
	Settings
	Stats
	Flight
	Pause
	Result
	Hangar
	Credits
	Archive
	Ending
	Network
)

type Input struct {
	Chars       []uint16
	Down, Press [256]bool
	X, Y        int
	Held, Click bool
}
type Game struct {
	desk                         cloudDesk
	netRace                      *openRace
	firstVisit                   bool
	mode, peek, tint, page, film int
	notice                       string
	noticeTime                   int
	replay                       bool
	Race

	Profile
	run                                 Run
	scene, clock, age, selected, mx, my int
	Quit, ToggleFull, saveError         bool
	path                                string
	art                                 Art
	frames                              [][]byte
	introFrame                          *image.RGBA
	lastIntro                           int
	e                                   Engine
	ui                                  UI
	music                               string
	suspended                           bool
}

func newGame() *Game {
	g := &Game{Profile: Profile{Difficulty: 1, Format: 2}, mx: -1, my: -1, lastIntro: -1}
	if dir, err := os.UserConfigDir(); err == nil {
		g.path = filepath.Join(dir, "MC1271", "OrbitRush", "pilot.json")
		if b, err := os.ReadFile(g.path); err == nil {
			decodeProfile(b, &g.Profile)
		}
	}
	g.setupDesk()
	g.firstVisit = true
	g.frames = splitIntro()
	g.scene = Intro
	return g
}
func (g *Game) save() {
	if g.logged() {
		g.queueCloud()
		return
	}
	if g.path == "" {
		return
	}
	g.saveError = true
	if os.MkdirAll(filepath.Dir(g.path), 0700) != nil {
		return
	}
	b, err := json.MarshalIndent(g.Profile, "", "  ")
	if err != nil {
		return
	}
	tmp := g.path + ".tmp"
	if os.WriteFile(tmp, b, 0600) == nil && os.Rename(tmp, g.path) == nil {
		g.saveError = false
	}
}
func (g *Game) audio() {
	if g.Mute || g.suspended {
		soundMode("silent")
	} else {
		soundMode(g.music)
	}
}
func (g *Game) enter(next int) {
	g.scene = next
	g.age = 0
	g.selected = 0
	g.noticeTime = 0
	g.music = "menu"
	switch next {
	case Intro:
		g.music = "intro"
		g.lastIntro = -1
	case Choose:
		g.page = g.Level / 3
		g.selected = g.Level % 3
	case Hangar:
		g.peek = g.Plane
		g.tint = g.Paint
	case Home:
		g.closeOnline()
		g.disconnect()
		g.mode = Campaign
	case Ending:
		g.music = "win"
		soundEffect("level")
	case Flight:
		g.music = "game"
	case Pause:
		g.music = "pause"
	case Result:
		g.music = "lose"
		if g.run.Win {
			g.music = "win"
		}
	}
	g.audio()
}
func (g *Game) Blur() {
	g.suspended = true
	g.desk.showUntil = 0
	if g.scene == Flight {
		g.enter(Pause)
	}
	g.audio()
}
func (g *Game) Update(in Input) {
	g.clock++
	g.pollCloud()
	if g.netRace != nil {
		g.pollOnline()
	}
	g.noticeTime = max(0, g.noticeTime-1)
	g.age++
	if g.suspended {
		g.suspended = false
		if g.scene == Intro {
			g.age = 1
		}
		g.audio()
	}
	if g.scene == Intro {
		if g.age == 1 {
			g.music = "intro"
			g.audio()
		}
		g.mx, g.my = in.X, in.Y
		if g.age >= len(g.frames)*2 || in.Click || in.Press[13] || in.Press[27] || in.Press[32] {
			g.introFrame = nil
			if g.firstVisit {
				g.firstVisit = false
				g.enterDesk(Welcome)
				g.resumeRememberedSession()
			} else {
				g.enter(Home)
			}
		}
		return
	}
	if g.link != nil {
		g.pollRace()
	}
	if g.scene == Ending {
		if g.age > 650 || in.Click || in.Press[27] || in.Press[13] || in.Press[32] {
			if g.replay {
				g.enter(Archive)
			} else {
				g.enter(Result)
			}
		}
		return
	}
	if g.scene >= Welcome {
		g.deskInput(in)
		return
	}
	if g.scene == Network && g.lobbyInput(in) {
		return
	}
	if in.Press['M'] {
		g.Mute = !g.Mute
		g.audio()
		g.save()
	}
	if g.scene == Flight {
		if in.Click && in.X >= 990 && in.X <= 1248 && in.Y >= 620 && in.Y <= 690 {
			in.Press['E'] = true
			in.Held = false
		}
		if in.Press[27] || in.Press['P'] || in.Click && in.X >= 1190 && in.Y <= 80 {
			g.enter(Pause)
			soundEffect("pause")
			return
		}
		if g.mode == Duel && g.clock%6 == 0 {
			g.sendRace()
		}
		if g.run.step(in, g.Profile) {
			g.finish()
		}
		return
	}
	g.menuInput(in)
}

const (
	Gate = iota
	Drone
	Rock
	Pulse
	Wall
	Core
	Shard
)

type Object struct {
	Target     V
	Fired      bool
	Pos        V
	Kind       int
	Size, Spin float64
	HP, Timer  int
	Dead       bool
}
type Spark struct {
	p, v V
	life int
	c    uint32
}
type Shot struct {
	from, to V
	life     int
}
type Run struct {
	Reward, Generated, Lang, Cadence int
	Endless, Found                   bool
	Last                             V

	Boss                                                             Flagship
	Player, Velo                                                     V
	Objects                                                          []Object
	Sparks                                                           []Spark
	Shots                                                            []Shot
	Distance, Length, Speed                                          float64
	HP, Hits, Passed, Combo, HighCombo, Score, Kills, Damage, Medals int
	Tick, Invul, Shield, Energy, Cooldown, Flash, Toast, Intro       int
	Message                                                          string
	Win, Record                                                      bool
	rng                                                              *rand.Rand
}

func newRun(p Profile) Run {
	r := Run{Lang: p.Lang, Cadence: p.cadence(), HP: p.maxHP(), Speed: p.speed(), Intro: 120, Energy: 50, rng: rand.New(rand.NewSource(301 + int64(p.Level)))}
	// 每条航线使用可复现的路线。不同难度改变速度、门径、容错和通关目标。
	last := V{}
	for i := 0; i < p.count(); i++ {
		a := float64(i)
		x, y := 7.8*sin(a*1.43+.38)*sin(a*.34+1.1), 4.8*sin(a*1.62)
		if i == 0 {
			x = 0
			y = 0
		}
		if i == 1 {
			x = 5
			y = 2.3
		}
		if i > 1 && p.Level >= 3 {
			theta := a*(1.33+float64(p.Level-3)*.147) + float64(p.Level)
			x = 8.05 * sin(theta)
			y = 4.47 * cos(theta*.74)
		}
		z := 95 + float64(i)*[]float64{77, 73, 69, 75, 71, 73}[p.Level]
		pos := V{x, y, z}
		r.Objects = append(r.Objects, Object{Kind: Gate, Pos: pos, Size: p.radius(), Spin: a * 2})
		if i >= 2 {
			sign := 1.
			if i%2 == 0 {
				sign = -1
			}
			mid := last.lerp(pos, .52)
			off := V{sign * 1.3, .44, 0}
			if i%3 == 0 || p.Level == 2 || p.Level == 5 {
				r.Objects = append(r.Objects, Object{Kind: Rock, Pos: mid.add(off), Size: 1.45 + .27*sin(a), HP: 3, Spin: a})
			}
			if i%3 != 0 || p.Level > 0 {
				r.Objects = append(r.Objects, Object{Kind: Drone, Pos: V{x - sign*2, y, z - 20}, Size: 1.32, HP: 2, Spin: a})
			}
			if p.Level > 0 && i%4 == 0 || (p.Level == 4 && i%5 == 3) {
				r.Objects = append(r.Objects, Object{Kind: Wall, Pos: V{0, mid.Y - sign*1.62, z - 48}, Size: 1.05})
			}
			if i%5 == 4 {
				r.Objects = append(r.Objects, Object{Kind: Core, Pos: pos.add(V{0, 0, 8}), Size: 2.2})
			}
		}
		if i == p.count()/2 {
			// 金色记忆晶片略微偏离主航线。
			r.Objects = append(r.Objects, Object{Kind: Shard, Pos: pos.add(V{-math.Copysign(1.85, pos.X), .3, 9}), Size: 2.65})
		}
		last = pos
	}
	r.Length = last.Z + 44
	if p.Level == 2 || p.Level == 5 {
		hp := []int{22, 30, 39}[p.Difficulty]
		if p.Level == 5 {
			hp += 9
		}
		r.Boss = Flagship{MaxHP: hp, HP: hp, Start: last.Z + 26}
		r.Length = r.Boss.Start + r.Speed*14
	}
	return r
}
func (r *Run) say(s string) { r.Message = s; r.Toast = 54 }
func (r *Run) burst(p V, c uint32, n int) {
	for i := 0; i < n; i++ {
		a := r.rng.Float64() * 2 * pi
		d := .06 + .21*r.rng.Float64()
		r.Sparks = append(r.Sparks, Spark{p, V{cos(a) * d, sin(a) * d, r.rng.Float64() * .32}, 18 + r.rng.Intn(24), c})
	}
}
func (r *Run) hurt() {
	if r.Invul > 0 || r.Shield > 0 {
		return
	}
	r.HP--
	r.Damage++
	r.Invul = 90
	r.Flash = 18
	r.Combo = 0
	r.say(tr(r.Lang, "damage"))
	soundEffect("hit")
	r.burst(r.Player, 0xff561e, 22)
}
func (r *Run) shoot() {
	// 在飞船正前方的辅助瞄准锥内选最近目标，以射线完成即时命中判定。
	best := -1
	dist := 119.
	for i := range r.Objects {
		o := &r.Objects[i]
		if o.Dead || o.Kind != Drone && o.Kind != Rock {
			continue
		}
		d := o.Pos.sub(r.Player)
		if d.Z > 0 && d.Z < dist && sq(d.X)+sq(d.Y) < sq(o.Size+1.4+d.Z*.046) {
			best = i
			dist = d.Z
		}
	}
	aim := r.Player.add(V{0, 0, 108})
	if best < 0 {
		if hit, ok := r.bossHit(); ok {
			aim = hit
		}
	}
	if best >= 0 {
		o := &r.Objects[best]
		aim = o.Pos
		o.HP--
		r.burst(aim, 0x60eaff, 4)
		if o.HP == 0 {
			o.Dead = true
			r.Score += 225
			r.Kills++
			r.Energy = min(100, r.Energy+8)
			r.burst(aim, 0xff8832, 35)
			soundEffect("explode")
		}
	}
	for _, s := range []float64{-1, 1} {
		r.Shots = append(r.Shots, Shot{r.Player.add(V{s * 1.8, 0, 1}), aim, 6})
	}
	r.Cooldown = r.Cadence
	soundEffect("shoot")
}
func (r *Run) step(in Input, p Profile) bool {
	if r.Intro > 0 {
		r.Intro--
		return false
	}
	r.Tick++
	if r.Endless {
		r.extend(p)
		r.Speed = 26 + float64(p.Difficulty)*5 + min(23., float64(r.Passed)*.48)
	}
	r.Toast = max(0, r.Toast-1)
	r.Invul = max(0, r.Invul-1)
	r.Shield = max(0, r.Shield-1)
	r.Cooldown = max(0, r.Cooldown-1)
	r.Flash = max(0, r.Flash-1)
	if (in.Press[16] || in.Press['E']) && r.Energy >= 100 && r.Shield == 0 {
		r.Shield = p.shieldTicks()
		r.Energy = 0
		r.say(tr(r.Lang, "shieldOn"))
		soundEffect("shield")
	}
	var x, y float64
	if in.Down['A'] || in.Down[37] {
		x--
	}
	if in.Down['D'] || in.Down[39] {
		x++
	}
	if in.Down['S'] || in.Down[40] {
		y--
	}
	if in.Down['W'] || in.Down[38] {
		y++
	}
	if in.Held && in.X >= 0 && !(in.X >= 990 && in.Y >= 620) && x == 0 && y == 0 {
		x = clamp(((float64(in.X)-640)/45-r.Player.X)*.55, -1, 1)
		y = clamp(((360-float64(in.Y))/43-r.Player.Y)*.55, -1, 1)
	}
	s := .285 * p.handling()
	r.Velo = r.Velo.lerp(V{x * s, y * s * .83, 0}, .24)
	r.Player.X = clamp(r.Player.X+r.Velo.X, -10.6, 10.6)
	r.Player.Y = clamp(r.Player.Y+r.Velo.Y, -6.1, 6.1)
	r.Distance += r.Speed / 60
	r.Player.Z = r.Distance
	r.bossStep()
	if (p.Auto || in.Down[32] || in.Press[32] || in.Held) && r.Cooldown == 0 {
		r.shoot()
	}
	n := len(r.Objects)
	for i := 0; i < n; i++ {
		o := &r.Objects[i]
		if o.Dead {
			continue
		}
		d := o.Pos.sub(r.Player)
		if d.Z > 182 {
			continue
		}
		o.Timer++
		if o.Kind == Drone {
			o.Pos.X += .044 * sin(float64(o.Timer)*.054+o.Spin)
			if d.Z < 64 && o.HP > 0 && !o.Fired {
				o.Fired = true
				r.Objects = append(r.Objects, Object{Kind: Pulse, Pos: o.Pos, Size: 1.09, Target: r.Player})
			}
		}
		if o.Kind == Pulse {
			o.Pos.Z -= .42
			o.Pos.X += (o.Target.X - o.Pos.X) * .07
			o.Pos.Y += (o.Target.Y - o.Pos.Y) * .07
		}
		d = o.Pos.sub(r.Player)
		if d.Z > 0 {
			continue
		}
		o.Dead = true
		dist := math.Hypot(d.X, d.Y)
		switch o.Kind {
		case Gate:
			r.Passed++
			if dist <= o.Size {
				r.Hits++
				r.Combo++
				r.HighCombo = max(r.HighCombo, r.Combo)
				pts := 100 + min(10, r.Combo-1)*25
				r.Score += pts
				r.Energy = min(100, r.Energy+23)
				r.say(fmt.Sprintf(tr(r.Lang, "combo"), pts, r.Combo))
				soundEffect("ring")
				r.burst(r.Player, 0x20f3ff, 20)
			} else {
				r.Combo = 0
				r.say(tr(r.Lang, "miss"))
				if r.Endless {
					r.hurt()
				}
			}
		case Shard:
			if dist < o.Size {
				r.Found = true
				r.Score += 500
				r.say(tr(r.Lang, "acquired"))
				soundEffect("star")
				r.burst(r.Player, 0xffc533, 28)
			}
		case Core:
			if dist < o.Size {
				if r.HP < p.maxHP() {
					r.HP++
					r.say(tr(r.Lang, "repair"))
				} else {
					r.Score += 300
					r.say(tr(r.Lang, "bonus"))
				}
				soundEffect("package")
			}
		case Wall:
			if math.Abs(d.Y) < o.Size {
				r.hurt()
			}
		default:
			if dist < o.Size+.52 {
				r.hurt()
				r.burst(o.Pos, 0xff582a, 16)
			}
		}
	}
	alive := r.Sparks[:0]
	for _, b := range r.Sparks {
		b.life--
		b.p = b.p.add(b.v)
		if b.life > 0 {
			alive = append(alive, b)
		}
	}
	r.Sparks = alive
	shots := r.Shots[:0]
	for _, s := range r.Shots {
		s.life--
		if s.life > 0 {
			shots = append(shots, s)
		}
	}
	r.Shots = shots
	return r.HP <= 0 || !r.Endless && r.Distance >= r.Length
}
