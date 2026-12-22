package main

import (
	"image"
	"math"
	"sync"
)

// 三段结局使用实时网格逐帧编排。所有镜头都由局部时间计算，
// 回放与跨帧更新不会改变实体位置，也不会消耗当前关卡的随机数。
func filmEase(v float64) float64 {
	v = sat(v)
	return v * v * (3 - 2*v)
}
func (g *Game) cinema() {
	e := &g.e
	age := g.age
	t := float64(age) / 60
	// 特写、并行跟拍和远景三个镜头。机位在轨道上匀速推进，镜头内单独缓动。
	cut, phase := 0, float64(age)/190
	if age >= 190 {
		cut = 1
		phase = float64(age-190) / 215
	}
	if age >= 405 {
		cut = 2
		phase = float64(age-405) / 245
	}
	u := filmEase(phase)
	film := min(2, max(0, g.film))
	level := [3]int{0, 2, 5}[film]
	focal := [3]float64{755, 685, 706}[cut]
	height := [3]float64{7, 5, 9}[cut] + (2*u - 1)
	cam := pose(V{1.3 * sin(.65*t), height, t * 17}, .038*sin(.71*t), .016*cos(.72*t), .022*sin(1.2*t))
	if g.film == 2 && cut == 2 {
		// 穿越星门后上升到行星轨道。
		height += 24 * u
		cam = pose(V{1.5 * sin(3*u), height, t * 44}, 0, 0, .15*sin(2*pi*u))
		focal = 608 + 120*u
	}
	sky := g.art.sky(level, e.h)
	if film == 2 && cut == 2 {
		sky = orbitSky(sky)
	}
	e.begin(sky, cam, focal, 640, 354, level)
	if cut != 2 || g.film != 2 {
		e.city(cam.pos.Z, level, true)
	}
	switch film {
	case 0:
		g.homecoming(cut, t, u)
	case 1:
		g.armistice(cut, t, u)
	case 2:
		g.beyondGate(cut, t, u)
	}
	e.finish()
	e.polish(192, 142, 1088, 590)
}

// 编队使用玩家实装的机体和涂装，尾迹固定在各自引擎的局部坐标。
func (g *Game) filmJet(index, paint int, p Pose, trail float64) {
	e := &g.e
	g.art.prepareFleet(index, paint)
	e.ship(g.art.fleet[index][paint], p, .82+.18*sin(float64(g.age)*.57))
	for _, x := range [2]float64{-1, 1} {
		a := p.world(V{x, 0, -2.79})
		b := p.world(V{x, 0, -2.79 - trail})
		e.tri(a.add(p.y.mul(.11)), a.sub(p.y.mul(.11)), b, emit+0x56deff)
		e.glow(a.lerp(b, .27), .78, .72, .6, 0x119bff)
	}
}

// 日出归航：僚机先后加入，三机沿港口散开，最后以礼花送行。
func (g *Game) homecoming(cut int, t, u float64) {
	e := &g.e
	at := e.cam.world
	x, y, z, tilt := .0, .0, .0, .0
	switch cut {
	case 0:
		x = -3.1 + 4.52*u
		y = -1.32 + .64*u
		z = 10.6 + 1.21*u
		tilt = .93 - .56*u
	case 1:
		x = 1.26 * cos(pi*u)
		y = -1.9 + .79*u
		z = 13.5 + 3.15*u
		tilt = -.22 * sin(pi*u)
		for j := 0; j < 2; j++ {
			s := float64(j*2 - 1)
			r := filmEase((u - float64(j)*.13) * 1.55)
			a := at(V{s * (14 - 6*r), -.15 - 1.15*r, 9 + 10*r})
			g.filmJet(1+j, 1+j, pose(a, -s*.36*(1-r), .05, s*(.55-.36*r)), 2.68)
		}
	case 2:
		y = -1.52 + 4.12*u
		z = 15 + 38*u
		for j := 0; j < 2; j++ {
			s := float64(j*2 - 1)
			a := at(V{s * (7.62 + 9*u), y + 1.12 + 3.3*u, z + 4*sin(u*pi) + 2.43})
			g.filmJet(1+j, 1+j, pose(a, s*.46*u, .15+.19*u, -s*(.24+.71*u)), 3.17+6*u)
		}
		for j := 0; j < 5; j++ {
			a := float64(j)
			p := at(V{-29 + float64(j)*14, 8.8 + 5*sin(a*4.16), 63 - a*3.5})
			e.salute(p, (t-6.85)-a*.45, [5]uint32{0xff8635, 0x46f1ff, 0xffcc55, 0xf38fff, 0xff8033}[j])
		}
	}
	g.filmJet(g.Plane, g.Paint, pose(at(V{x, y, z}), tilt, .127+.06*sin(2*t), -.21*cos(1.17*t)), 2.76+u*3)
	sun := at(V{8.2, 1.36, 54})
	e.glow(sun, 11.5, .54+.28*sin(t), .72, 0xffaa51)
	e.glow(sun, 19, .58, .024, 0xffce78)
}
func (e *Engine) salute(p V, sec float64, c uint32) {
	if sec < 0 || sec > 2.16 {
		return
	}
	rise := 1 - math.Exp(-2.23*sec)
	strength := sat(1 - sec/2.16)
	e.glow(p, 8, 1.5*strength*strength, .72, c)
	for i := 0; i < 26; i++ {
		a := float64(i) * (2 * pi / 26)
		r := (.5 + .5*hash(i*19)) * 8.5 * rise
		d := V{cos(a) * r, sin(a) * r, 3 * sin(5*a)}
		b := p.add(d).add(V{0, -1.86 * sec * sec, 0})
		if i%3 == 0 {
			e.glow(b, 1.94, strength, .91, c)
		}
		e.beam(b, b.sub(d.mul(.19)).add(V{0, sec * .42, 0}), .1*strength, c)
	}
}

// 停火：旗舰关闭红色炮口、亮起蓝色示意灯，转入并排护航队形。
func (g *Game) armistice(cut int, t, u float64) {
	e := &g.e
	at := e.cam.world
	var flag, player Pose
	switch cut {
	case 0:
		flag = pose(at(V{-1 + .9*u, .31, 15 + 6*u}), -.37+.31*u, .026, -.18+.2*u)
	case 1:
		flag = pose(at(V{6 - 1.5*u, 2.52, 30 - 5*u}), -.32+.49*u, 0, -.12*sin(3*u))
		player = pose(at(V{-8 + 5.42*u, -1.24, 9 + 4*u}), .8-.41*u, .12, .28*cos(3*u))
	case 2:
		flag = pose(at(V{6.34 + 5*u, 1.74 + 2.83*u, 21 + 11*u}), .29+.15*u, .04, .11)
		player = pose(at(V{-4.61 - 4*u, -1.36 + 1.86*u, 13 + 15*u}), -.14+.12*u, .12, -.22)
		// 三道分向航标与两艘友军信号以相同的蓝色回应。
		for i := 0; i < 3; i++ {
			for _, s := range [2]float64{-1, 1} {
				q := at(V{s * 17, -7, 74 + float64(i)*24 - u*64})
				e.beam(q, q.add(V{0, 24, 0}), .12, 0x4de6ff)
				e.glow(q.add(V{0, 20, 0}), 4, .68, .92, 0x00eaff)
			}
		}
	}
	if cut > 0 {
		g.filmJet(g.Plane, g.Paint, player, 2.48+2*u)
	}
	e.mesh(g.art.boss, flag, 1)
	treaty := filmEase((t - .84) / 1.5)
	hue := mix(0xff241f, 0x1deaff, treaty)
	q := flag.world(V{0, 0, -3.04})
	e.glow(q, 5.12, 1.7, .87, hue)
	e.glow(q, 9, 1.16, .055, hue)
	// 极薄的一层信标覆盖炮口，不更改战斗场景复用的旗舰网格。
	for j := 0; j < 3; j++ {
		x := float64(j-1) * 4.41
		radius := 1.25
		if j != 1 {
			radius = .69
		}
		p := flag.world(V{x, 0, -2.94})
		for k := 0; k < 16; k++ {
			ang := float64(k) * pi / 8
			a := flag.world(V{x + radius*cos(ang), radius * sin(ang), -2.94})
			b := flag.world(V{x + radius*cos(ang+pi/8), radius * sin(ang+pi/8), -2.94})
			e.tri(a, b, p, emit+hue)
		}
		e.glow(p, 2.92, 1.3, .71, hue)
	}
}

// 六枚晶体从编队轨迹收束到同心环，在镜头穿门后化作星雨。
func (g *Game) beyondGate(cut int, t, u float64) {
	e := &g.e
	at := e.cam.world
	switch cut {
	case 0:
		p := pose(at(V{.51 * cos(2.2*u), -.64, 12.5 + 2*u}), -.82+.42*u, .16, .32*cos(2*u))
		g.filmJet(g.Plane, g.Paint, p, 3.9)
		for j := 0; j < 6; j++ {
			th := float64(j)*pi/3 + t*1.02
			gem := at(V{(5.58 + u) * cos(th), (.99+u*2.56)*sin(th) - .55, 13.73 + 2.98*cos(th+.63) + u*6})
			e.goldGem(gem, t*2.4+th, .61)
		}
	case 1:
		// 门的中心固定，摄影机和机体先后加速越过门面。
		p := at(V{0, 0, 52 - 55*u})
		if u < .94 {
			for ring := 0; ring < 3; ring++ {
				r := 7.7 + float64(ring)*1.14
				c := [3]uint32{0x39fbd4, 0xffd056, 0x68acff}[ring]
				point := func(k int) V {
					th := float64(k)*pi/36 + (.49-.54*float64(ring))*t
					return p.add(V{r * cos(th), r * sin(th), float64(ring) * .83})
				}
				for i := 0; i < 72; i++ {
					if i%12 == 11 && ring > 0 {
						continue
					}
					a, b := point(i), point(i+1)
					e.beam(a, b, .132+.043*float64(ring), c)
					if i%6 == 0 {
						e.glow(a, 1.7, .68, .9, c)
					}
					if ring == 1 && i%12 == 0 {
						e.goldGem(a, t*2, .96)
					}
				}
			}
		}
		g.filmJet(g.Plane, g.Paint, pose(at(V{0, -1.76 + 1.87*u, 12.35 + 21*u}), .17*(1-u), .162, -.31*sin(pi*u)), 2.38+7*u)
		e.glow(at(V{0, 0, 37}), 22, u*1.2, .89, 0x62fff8)
	case 2:
		for i := 0; i < 94; i++ {
			th := float64(i) * 2.39996
			d := math.Mod(hash(i+12)*95+600-43*t, 95) + 5
			radius := 6 + 20*hash(i*8)
			p := V{cos(th) * radius, sin(th) * radius, d}
			c := [3]uint32{0xb9fff6, 0x98bcff, 0xffdf83}[i%3]
			e.beam(at(p), at(p.add(V{0, 0, 4*(1-u) + .58})), .026, c)
		}
		for i := 0; i < 5; i++ {
			e.salute(at(V{float64(i*14 - 28), 8 + 7*sin(float64(i*7)), 53}), t-7.19-float64(i)*.36, [3]uint32{0xffdc52, 0x38ffc2, 0xffffff}[i%3])
		}
		g.filmJet(g.Plane, g.Paint, pose(at(V{-1.62 + 6*u, -1.8 + 5*u, 12.06 + 23*u}), .66-.53*u, .158, -.45+.61*u), 3.23+5*u)
	}
}
func (e *Engine) goldGem(p V, angle, r float64) {
	high, low := p.add(V{0, r, 0}), p.add(V{0, -r, 0})
	for i := 0; i < 5; i++ {
		a := angle + float64(i)*pi*.4
		v := func(x float64) V { return p.add(V{r * .57 * cos(x), 0, r * .57 * sin(x)}) }
		b, c := v(a), v(a+pi*.4)
		e.tri(high, b, c, emit+mix(0xd47c12, 0xffffb4, .48+.44*cos(a)))
		e.tri(low, c, b, emit+mix(0xa54a12, 0xffd23b, .5+.49*sin(a)))
	}
	e.glow(p, r*3.29, .83, .92, 0xffb431)
}
func (g *Game) subtitles() {
	u := &g.ui
	age := g.age
	film := min(2, max(0, g.film))
	title := [3]string{"end0", "end1", "end2"}[film]
	a := [3]string{"line0a", "line1a", "line2a"}[film]
	b := [3]string{"line0b", "line1b", "line2b"}[film]
	col := [3]uint32{0xffdc94, 0x83eaff, 0x99ffdd}[film]
	// 宽银幕遮幅给字幕、跳过提示和版权信息留出各自的位置。
	u.box(0, 0, 1280, 51, 0x03091a, 256)
	u.box(0, 611, 1280, 109, 0x03091a, 256)
	u.right(1234, 26, 15, 0x9db5cc, g.t("skip"))
	if age < 191 {
		settle := filmEase(float64(age) / 40)
		y := 115 - int(11*settle)
		u.center(642, y+3, 36, 0x06101e, g.t(title))
		u.center(640, y, 36, col, g.t(title))
		w := int(85 * settle)
		u.box(640-w, y+33, 2*w, 2, col, 228)
	}
	if age >= 30 && age < 625 {
		text := a
		if age > 309 {
			text = b
		}
		opacity := filmEase(math.Abs(float64(age-319))/17) * filmEase(float64(age-30)/16) * filmEase(float64(625-age)/19)
		if age <= 309 || age >= 329 {
			u.center(640, 650, 22, mix(0x03091a, 0xf0faff, opacity), g.t(text))
		}
	}
	// 黑场进入和退出，过门时用短暂的青白光连接镜头。
	fade := max(1-filmEase(float64(age)/29), filmEase(float64(age-607)/43))
	if fade > 0 {
		u.box(0, 0, 1280, 720, 0x01040e, int(256*fade))
	}
	if g.film == 2 && age >= 343 && age <= 430 {
		strength := filmEase(float64(age-343)/43) * filmEase(float64(430-age)/25)
		u.box(0, 51, 1280, 560, 0xd5fffa, int(256*strength))
	}
}

// 星门另一侧呈现新的轨道视角。直接在天空的副本上生成大气层、
// 反光云层与星空，每种分辨率烘焙一次，不修改原航线的纹理。
var orbitViews sync.Map

func orbitSky(src *image.RGBA) *image.RGBA {
	w, h := src.Rect.Dx(), src.Rect.Dy()
	if v, ok := orbitViews.Load(h); ok {
		return v.(*image.RGBA)
	}
	dst := image.NewRGBA(src.Bounds())
	a, b := words(src.Pix), words(dst.Pix)
	copy(b, a)
	for y := h / 4; y < 9*h/10; y++ {
		alpha := int(256 * filmEase((float64(y)/float64(h)-.25)/.199))
		line := b[y*w : (y+1)*w]
		for j, pix := range line {
			line[j] = blend(pix, pack(0x040b23), alpha)
		}
	}
	for i := 0; i < 1450; i++ {
		y := int((.295 + .51*hash(i+523)) * float64(h))
		x := int(float64(w) * hash(i+22))
		p := y*w + x
		b[p] = blend(b[p], pack(0xdfffff), int(204*hash(i*63+13)))
	}
	rim := make([]int, w)
	for x := 0; x < w; x++ {
		rim[x] = int(float64(h) * (.56 + .76*sq(float64(x)/float64(w)-.275)))
	}
	for y := h * 43 / 100; y < h; y++ {
		for x, at := range rim {
			k := y*w + x
			v := float64(y-at) / float64(h)
			if v < -.13 {
				continue
			}
			if v < 0 {
				t := 1 / (1 + sq(v*72))
				b[k] = blend(b[k], pack(0x6fdfff), int(256*t))
			} else {
				t := int(256 / (1 + sq(v*39)))
				// 采用近海的噪声与波纹补足星球表面的细节。
				q := blend(a[k], pack(0x072159), 133)
				b[k] = blend(q, pack(0x267ef0), int(186/(1+sq(v*11))))
				b[k] = blend(b[k], pack(0xb6f9ff), t)
			}
		}
	}
	value, _ := orbitViews.LoadOrStore(h, dst)
	return value.(*image.RGBA)
}
