package main

import (
	"bytes"
	_ "embed"
	"golang.org/x/image/draw"
	"image"
	"image/jpeg"
	"math"
)

//go:embed assets/intro.mjpg
var movie []byte

//go:embed assets/sky0.jpg
var coast []byte

//go:embed assets/sky1.jpg
var dusk []byte

//go:embed assets/sky2.jpg
var night []byte

//go:embed assets/sky3.jpg
var glacierSky []byte

//go:embed assets/sky4.jpg
var solarSky []byte

//go:embed assets/sky5.jpg
var auroraSky []byte

func splitIntro() [][]byte {
	var frames [][]byte
	for data := movie; len(data) > 0; {
		n := bytes.Index(data, []byte{0xff, 0xd9})
		if n < 0 {
			break
		}
		frames = append(frames, data[:n+2])
		data = data[n+2:]
	}
	return frames
}
func (g *Game) intro() *image.RGBA {
	index := min(len(g.frames)-1, g.age/2)
	if index == g.lastIntro && g.introFrame != nil {
		return g.introFrame
	}
	if g.introFrame == nil {
		g.introFrame = image.NewRGBA(image.Rect(0, 0, 910, 512))
	}
	if index >= 0 {
		im, err := jpeg.Decode(bytes.NewReader(g.frames[index]))
		if err == nil {
			draw.Draw(g.introFrame, g.introFrame.Bounds(), im, image.Point{}, draw.Src)
		}
	}
	g.lastIntro = index
	return g.introFrame
}

type Art struct {
	skies                            [6]*image.RGBA
	fleet                            [fleetCount][paintCount]Mesh
	drone, stone, ring, health, boss Mesh
	radius                           float64
}

func (a *Art) sky(i, h int) *image.RGBA {
	if a.skies[i] == nil || a.skies[i].Bounds().Dy() != h {
		src, err := jpeg.Decode(bytes.NewReader([6][]byte{coast, dusk, night, glacierSky, solarSky, auroraSky}[i]))
		if err != nil {
			panic(err)
		}
		img := image.NewRGBA(image.Rect(0, 0, h*16/9, h))
		if src.Bounds() == img.Bounds() {
			draw.Draw(img, img.Bounds(), src, image.Point{}, draw.Src)
		} else {
			draw.BiLinear.Scale(img, img.Bounds(), src, src.Bounds(), draw.Src, nil)
		}
		a.skies[i] = img
	}
	return a.skies[i]
}
func (a *Art) prepare(p Profile) {
	if len(a.drone) == 0 {
		a.drone = sentinel()
		a.boss = flagshipMesh()
		a.stone = rock()

		a.health.box(V{}, V{1.42, .42, .38}, emit+0x44ff9e)
		a.health.box(V{}, V{.42, 1.42, .39}, emit+0x44ff9e)
	}
	a.prepareFleet(p.Plane, p.Paint)
	if a.radius != p.radius() {
		a.radius = p.radius()
		a.ring = hoop(a.radius, emit+0xa8ffff, emit+0x08ccff)
	}
}
func (a *Art) prepareFleet(plane, paint int) {
	if len(a.fleet[plane][paint]) == 0 {
		a.fleet[plane][paint] = dressedModel(plane, paint)
	}
}

func hash(n int) float64 {
	x := uint32(n)
	x = (x ^ (x >> 16)) * 0x45d9f3b
	x = (x ^ (x >> 16)) * 0x45d9f3b
	x ^= x >> 16
	return float64(x%65536) / 65536
}

// 以飞行距离为索引生成可重复的城市街区和灯带。
func (e *Engine) city(z float64, level int, menu bool) {
	if level >= 3 {
		e.expedition(z, level, menu)
		return
	}
	glow := [3]uint32{0x23dffc, 0xff5f3a, 0xb848ff}[level]
	for _, sign := range []float64{-1, 1} {
		start := int(z / 14)
		for j := start - 1; j <= start+23; j++ {
			for lane := 0; lane < 3; lane++ {
				n := j*713 + 133*lane + int(sign)*92 + 53*level
				w := 3.4 + hash(n+1)*7
				d := w * .83
				x := sign * (21 + float64(lane)*18 + hash(n)*14)
				Z := float64(j)*14 + hash(n+3)*7
				if menu {
					x += sign * 8
				}
				if math.Abs(x-e.cam.pos.X) > 1.12*(Z-e.cam.pos.Z)+w {
					continue
				}
				under := -15.
				h := hash(n + 4)
				y := -8 + h*h*(21+float64(lane)*15)
				if menu {
					y = -9 + h*h*26 + float64(lane)*3
				}
				if level == 1 && (lane != 1 || j%4 != 0) {
					e.crag(V{x, under, Z + 3}, w*.93+3, 17+(h*h+.05)*(23+float64(lane)*14), n)
					continue
				}
				color := mix(0x0c1534, 0x354066, hash(n+2))
				if level == 1 {
					color = mix(color, 0x631e31, .56)
				}
				if level == 2 {
					color = mix(color, 0x321d57, .53)
				}
				face := func(x0, x1, y0, y1, z float64, c uint32) {
					e.quad(V{x0, y0, z}, V{x0, y1, z}, V{x1, y1, z}, V{x1, y0, z}, c)
				}
				face(x-w/2, x+w/2, under, y, Z, color)
				at := x - w/2*sign
				e.quad(V{at, under, Z}, V{at, y, Z}, V{at, y, Z + d}, V{at, under, Z + d}, mix(color, 0x426297, .24))
				e.quad(V{x - w/2, y, Z}, V{x + w/2, y, Z}, V{x + w/2, y, Z + d}, V{x - w/2, y, Z + d}, mix(color, 0x899bd7, .42))
				if Z-z > 220 {
					continue
				}
				neon := glow
				if hash(n+6) > .65 {
					neon = 0xff9245
				}
				if lane == 0 && Z-z < 128 {
					face(x-w*.448, x-w*.416, under, y-.4, Z-.03, mix(color, neon, .39))
					face(x+w*.36, x+w*.424, under, y-.15, Z-.03, mix(color, 0x10142c, .6))
					for j := 0; j < 8; j++ {
						q := Z + d*float64(j)/8
						t := at - sign*.017
						e.quad(V{t, under, q}, V{t, y, q}, V{t, y, q + .1}, V{t, under, q + .1}, mix(color, 0x739bf6, .35))
					}
					if h > .5 {
						face(x-w*.36, x+w*.36, y, y+w*.19, Z+.56, mix(color, 0x6986ae, .14))
						face(x-w*.17, x+w*.23, y+w*.19, y+w*.33, Z+1.2, color)
						face(x-w*.17, x+w*.23, y+w*.31, y+w*.33, Z+1.12, neon)
					}
				}
				if h > .6 {
					a := x + w*.15
					face(a-.18, a+.18, y, y+3, Z+1, color)
					face(a-.14, a+.14, y+3, y+3.32, Z+1, emit+0xff493b)
					e.glow(V{a, y + 3.35, Z + 1}, 1.25, .9, 1, 0xff4740)
					face(x-w*.5, x+w*.5, y-1.13, y-.99, Z-.02, emit+neon)
					face(x-w*.39, x-w*.364, y-6, y-1.38, Z-.02, emit+neon)
				}
				for l := 0; l < 9; l++ {
					yy := y - 1.87 - float64(l)*1.4
					if yy < under {
						break
					}
					cx := x - w*.29 + hash(n*9+l)*w*.33
					face(cx, cx+w*.241, yy, yy+.18, Z-.05, emit+mix(color, neon, hash(n*10+l)))
				}
			}
		}
		if !menu {
			for n := start - 2; n <= start+21; n++ {
				x := sign * 14.
				zz := float64(n) * 14
				for k := 0; k < 3; k++ {
					left, right := x+float64(k)*sign*.41, x+(float64(k)*.41+.21)*sign
					col := uint32(emit + glow)
					if k == 1 {
						col = 0x0c1731
					}
					e.quad(V{left, -8, zz}, V{right, -8, zz}, V{right, -8, zz + 14}, V{left, -8, zz + 14}, col)
				}
				e.quad(V{x, -8, zz}, V{x, -11, zz}, V{x, -11, zz + 14}, V{x, -8, zz + 14}, 0x1a2547)
				if n%2 == 0 {
					e.quad(V{x, -8, zz}, V{x + sign*.38, -8, zz}, V{x + sign*.38, -1, zz}, V{x, -1, zz}, emit+glow)
					e.glow(V{x, -1, zz}, 2, 1, .62, glow)
				}
			}
		}
	}
}
func (g *Game) hangar() {
	e := &g.e
	t := float64(g.clock) / 60
	z := t * 4.7
	level := g.Level
	if g.scene == Choose && g.selected < 3 {
		level = g.routeIndex()
	}
	e.begin(g.art.sky(level, e.h), pose(V{0, 6, z}, 0, 0, 0), 712, 640, 371, level)
	e.city(z, level, true)
	e.cx = 906 * e.s
	e.cy = (400 + 7*sin(t*1.7)) * e.s
	ship := pose(V{0, 6, z + 9.44}, .936+.117*sin(t*.51), .29+.048*sin(t*.883), -.287+.084*cos(t*.83))
	if g.scene == Hangar {
		// 绕竖轴缓慢转动，便于检查翼面条纹、机腹与机头。锚点同时沿机身局部坐标转动。
		spin := float64(g.age) / 60 * .345
		turn := pose(V{}, .93+spin, 0, -.085)
		tilt := pose(V{0, 6.61, z + 10.91}, 0, .365+.083*sin(t*.64), -.105)
		ship = Pose{tilt.pos, tilt.vector(turn.x), tilt.vector(turn.y), tilt.vector(turn.z)}
	}
	for _, s := range []float64{-1, 1} {
		q := ship.world(V{s, 0, -2.55})
		v := ship.z.mul(-3.75)
		end := q.add(v)
		e.tri(q.add(V{0, .12, 0}), q.sub(V{0, .12, 0}), end, emit+0x55dcff)
		for j := 0; j < 14; j++ {
			k := float64(j) / 14
			e.glow(q.add(v.mul(k)), .53-.26*k, .65*(1-k), .65, 0x008dff)
		}
	}
	g.art.prepareFleet(g.displayPlane(), g.displayPaint())
	e.ship(g.art.fleet[g.displayPlane()][g.displayPaint()], ship, .52+.07*sin(t*31))
	e.finish()
	e.polish(455, 200, 1210, 680)
}
func (r *Run) nextGate() *Object {
	for i := range r.Objects {
		o := &r.Objects[i]
		if o.Kind == Gate && !o.Dead {
			return o
		}
	}
	return nil
}
func (e *Engine) beam(a, b V, w float64, c uint32) {
	dir := b.sub(a)
	v := dir.cross(e.cam.pos.sub(a)).norm().mul(w)
	e.quad(a.add(v), a.sub(v), b.sub(v), b.add(v), emit+c)
}
func (g *Game) fly() {
	level := g.currentMap()
	r := &g.run
	e := &g.e
	v := r.Player
	t := float64(r.Tick) / 60
	kick := float64(r.Flash) * .022
	cam := pose(V{v.X*.76 + kick*sin(t*189), v.Y*.74 + 3.75 + kick*cos(t*37), r.Distance - 16.5}, 0, 0, 0)
	e.begin(g.art.sky(level, e.h), cam, 678, 640, 343, level)
	e.city(r.Distance, level, false)
	if level == 2 {
		e.arches(r.Distance)
	}
	e.speedLines(r.Distance, level)
	g.renderExtraWorld()
	if g.netRace != nil {
		g.renderRivals()
	}
	g.drawBoss()
	for i := range r.Objects {
		o := &r.Objects[i]
		d := o.Pos.Z - r.Distance
		if (o.Dead && (o.Kind != Gate || d < -16.4)) || d > 211 {
			continue
		}
		p := o.Pos
		switch o.Kind {
		case Gate:
			ang := t*.48 + o.Spin
			e.mesh(g.art.ring, pose(p, 0, 0, ang), 1)
			for j := 0; j < 16; j++ {
				a := float64(j)*pi/8 + ang
				q := p.add(V{cos(a) * (o.Size + .05), sin(a) * (o.Size + .05), -.51})
				e.glow(q, 1.45, .53, 1, 0x0bdaff)
			}
		case Rock:
			e.mesh(g.art.stone, pose(p, o.Spin+t*.63, t*.37, -t*.55), o.Size)
		case Drone:
			e.mesh(g.art.drone, pose(p, 0, 0, .35*sin(t*3+p.Z)), 1.13)
			e.glow(p.add(V{0, 0, -1.25}), 2.62, 1.56, .75, 0xff2919)
		case Pulse:
			e.glow(p, 1.97, 1.72, .9, 0xff3a0f)
			e.glow(p, .79, 3, 1, 0xffce89)
		case Wall:
			a, b := p.add(V{-15, 0, 0}), p.add(V{15, 0, 0})
			e.beam(a, b, .195, 0xff1631)
			e.beam(a.add(V{0, .01, -.04}), b.add(V{0, .01, -.04}), .073, 0xffeee6)
			for j := -12; j <= 12; j += 2 {
				e.glow(p.add(V{float64(j), 0, -.1}), 4, 1.03, .21, 0xff0020)
			}
		case Core:
			e.mesh(g.art.health, pose(p, 0, 0, sin(t*2)*.15), 1.22)
			e.glow(p, 2.45, 1.2, 1, 0x09ff82)
		}
	}
	for _, s := range r.Shots {
		e.beam(s.from, s.to, .022*float64(s.life), 0xffd54e)
	}
	for _, s := range r.Sparks {
		if s.p.Z < r.Distance-10 {
			continue
		}
		e.beam(s.p, s.p.add(s.v.mul(2.5)), .043, s.c)
		e.glow(s.p, .54, float64(s.life)/31, 1, s.c)
	}
	p := pose(v, .31*r.Velo.X, .55*r.Velo.Y+.018*sin(t*4), -1.97*r.Velo.X)
	if r.Invul == 0 || r.Invul%8 < 6 {
		e.ship(g.art.fleet[g.Plane][g.Paint], p, .97+.18*sin(t*41))
	}
	if r.Shield > 0 {
		for j := 0; j < 48; j++ {
			a := float64(j)/24*pi + t*2
			q := p.world(V{3.98 * cos(a), 1.89 * sin(a), -.3})
			e.glow(q, 1.04, .68, 1, 0x06ebff)
		}
	}
	e.finish()
	e.polish(310, 300, 970, 678)
}
func (g *Game) Draw() *image.RGBA {
	if g.scene == Intro {
		return g.intro()
	}
	h := 720
	if g.HD {
		h = 1080
	}
	g.e.resize(h)
	g.art.prepare(g.Profile)
	if g.scene == Ending {
		g.cinema()
	} else if g.scene == Flight || g.scene == Pause || g.scene == Result {
		g.fly()
	} else {
		g.hangar()
	}
	g.paintUI()
	return g.e.out
}
