package main

// 自制飞船。截面沿局部 Z 轴放样，机翼、喷口、座舱和垂尾均为独立几何体。
type rib struct{ z, y, rx, ry float64 }

func (m *Mesh) loft(x float64, ribs []rib, n int, colors ...uint32) {
	vertex := func(r rib, i int) V {
		a := (float64(i) + .5) * 2 * pi / float64(n)
		return V{x + sin(a)*r.rx, r.y + cos(a)*r.ry, r.z}
	}
	for j := 1; j < len(ribs); j++ {
		a, b := ribs[j-1], ribs[j]
		for i := 0; i < n; i++ {
			c := colors[min(j-1, len(colors)-1)]
			m.quad(vertex(a, i), vertex(a, i+1), vertex(b, i+1), vertex(b, i), c)
		}
	}
}

const (
	shell = 0xe0ecf4
	steel = 0x435579
	dark  = 0x18273e
	black = 0x080f1e
	ice   = emit + 0x76faff
	hot   = emit + 0xffac40
)

func fighter(paint uint32) Mesh {
	var m Mesh
	m.loft(0, []rib{{-2.38, 0, 0, 0}, {-2.35, 0, .46, .24}, {-2, .06, .66, .42}, {-.9, .11, .82, .52}, {.95, .12, .67, .41}, {2.72, .05, .35, .22}, {3.43, .02, .17, .129}, {3.88, .01, 0, 0}}, 8, black, dark, steel, shell, shell, paint, shell)
	m.loft(0, []rib{{-.88, .53, 0, 0}, {-.64, .49, .374, .29}, {-.48, .49, .42, .344}, {.3, .51, .415, .37}, {.97, .434, .29, .23}, {1.63, .391, 0, 0}}, 10, steel, shell, 0x103354, 0x095885, 0x3087a7)
	m.loft(0, []rib{{-1.94, .41, .026, .01}, {-1.12, .55, .074, .115}, {-.79, .58, .08, .11}, {-.45, .54, 0, 0}}, 6, paint)
	m.loft(0, []rib{{-2.405, .03, 0, 0}, {-2.403, .03, .345, .14}}, 8, ice)
	for _, s := range []float64{-1, 1} {
		p := func(x, y, z float64) V { return V{x * s, y, z} }
		m.panel([]V{p(.38, .045, 1.89), p(3.62, .09, -1.93), p(3.14, .067, -2.19), p(.51, .035, -1.72)}, .175, steel, dark)
		m.panel([]V{p(.54, .071, 1.705), p(3.56, .119, -1.928), p(3.17, .102, -2.04), p(.49, .065, -1.58)}, .064, shell, 0x9fb4d3)
		m.panel([]V{p(1.3, .116, .705), p(2.21, .132, -.356), p(2.9, .139, -1.963), p(2.35, .14, -1.85)}, .017, paint, steel)
		m.panel([]V{p(2.38, .154, -.617), p(2.49, .158, -.746), p(3.09, .157, -2), p(2.95, .155, -1.96)}, .022, hot, steel)
		m.panel([]V{p(1.34, .12, -.72), p(2.18, .127, -1.83), p(1.45, .123, -1.73)}, .025, 0x687e9b, steel)
		for j := 0; j < 4; j++ {
			z := -1.23 - float64(j)*.11
			m.box(p(1.67, .133, z), V{.3, .025, .048}, dark)
		}
		m.loft(3.3*s, []rib{{-2.46, .12, 0, 0}, {-2.39, .12, .113, .115}, {-1.68, .12, .112, .112}, {-.88, .132, 0, 0}}, 6, ice, paint, steel)
		// 推进器的多层金属外壳
		m.loft(s, []rib{{-2.51, 0, .36, .36}, {-2.36, 0, .43, .43}, {-2.26, 0, .431, .43}, {-2.19, 0, .47, .47}, {-1.97, 0, .46, .46}, {-1.84, 0, .52, .52}, {-.51, 0, .48, .48}, {.67, .02, .31, .31}, {1.7, .04, .015, .015}}, 12, dark, steel, dark, black, steel, shell, paint, shell)
		m.loft(s, []rib{{-2.522, 0, .0, .0}, {-2.516, 0, .193, .193}, {-2.516, 0, .27, .27}, {-2.507, 0, .32, .32}, {-2.51, 0, .36, .36}}, 12, emit+0xffffff, ice, emit+0x0699ff, black)
		for j := 0; j < 3; j++ {
			z := -1.983 - float64(j)*.076
			m.loft(s, []rib{{z, 0, .475, .475}, {z - .025, 0, .475, .475}}, 12, ice)
		}
		m.panel([]V{p(.46, .265, 2.23), p(.89, .334, .24), p(.71, .408, -.98), p(.51, .454, .51)}, .123, shell, paint)
		m.panel([]V{p(.61, .395, 1.23), p(.69, .409, .49), p(.585, .469, .23)}, .018, hot, paint)
		// 外倾双垂尾，双色条纹与端灯
		fin := func(y, z float64) V { return p(.945+.431*y, y, z) }
		base := []V{fin(.31, -.39), fin(1.42, -1.926), fin(1.41, -2.366), fin(.29, -1.94)}
		m.panel(base, .09, paint, dark)
		for _, d := range []float64{.013, -.052} {
			f := func(y, z float64) V { return fin(y, z).add(p(d, 0, 0)) }
			m.quad(f(.64, -.88), f(.99, -1.36), f(.995, -2.19), f(.64, -2.062), shell)
			m.quad(f(1.06, -1.476), f(1.157, -1.615), f(1.16, -2.247), f(1.06, -2.21), hot)
		}
		m.box(fin(1.42, -2.147), V{.057, .042, .44}, ice)
		m.box(p(1.8, -.153, -.74), V{.16, .18, 1.34}, dark)
		m.box(p(1.8, -.15, .002), V{.1, .12, .16}, ice)
	}
	return m
}
func (e *Engine) ship(model Mesh, t Pose, burn float64) {
	e.mesh(model, t, 1)
	for _, s := range []float64{-1, 1} {
		p := t.world(V{s, 0, -2.53})
		e.glow(p, 1.52, 1.05, .84, 0x059dff)
		e.glow(p, 2, .63, .094, 0x43dfff)
		for i := 0; i < 6; i++ {
			a := float64(i) * pi / 3
			b := a + pi/3
			r := .18 + .058*burn
			a1 := t.world(V{s + r*sin(a), r * cos(a), -2.53})
			b1 := t.world(V{s + r*sin(b), r * cos(b), -2.53})
			e.tri(a1, b1, t.world(V{s, 0, -2.63 - burn}), emit+0xabffff)
		}
		e.glow(t.world(V{s, 0, -2.7 - burn*.46}), .86, .72, .8, 0x16bdff)
		e.glow(t.world(V{s * 3.3, .12, -2.44}), .5, .96, .71, 0x09faff)
	}
}
func sentinel() Mesh {
	var m Mesh
	m.loft(0, []rib{{-1.1, 0, 0, 0}, {-.94, 0, .38, .38}, {-.89, 0, .56, .56}, {-.39, 0, .77, .81}, {.4, 0, .64, .69}, {1.4, 0, 0, 0}}, 8, emit+0xffeb96, emit+0xff2148, 0x7b182d, dark, 0xdb3448)
	for _, s := range []float64{-1, 1} {
		p := func(x, y, z float64) V { return V{s * x, y, z} }
		m.panel([]V{p(.45, .23, -.4), p(1.71, .65, -1.15), p(1.43, .39, .32), p(.39, .04, .84)}, .26, 0xf72956, 0x91193e)
		m.panel([]V{p(.32, -.15, -.49), p(1.34, -.64, -.71), p(.78, -.29, .79)}, .2, dark, 0xd22231)
		m.box(p(1.49, .39, -.737), V{.15, .22, .72}, emit+0xff4d32)
	}
	return m
}
func hoop(radius float64, inner, trim uint32) Mesh {
	var m Mesh
	point := func(i int, r, z float64) V { a := float64(i) * pi / 32; return V{cos(a) * r, sin(a) * r, z} }
	for i := 0; i < 64; i++ {
		strip := func(a, b, z1, z2 float64, c uint32) {
			m.quad(point(i, a, z1), point(i+1, a, z1), point(i+1, b, z2), point(i, b, z2), c)
		}
		strip(radius, radius+.16, -.29, -.3, inner)
		strip(radius, radius, -.29, .38, trim)
		if i%16 > 1 {
			strip(radius+.16, radius+.5, -.29, -.19, steel)
			strip(radius+.5, radius+.5, -.19, .25, dark)
			strip(radius+.44, radius+.495, -.27, -.23, trim)
			if i%4 != 0 {
				strip(radius+.21, radius+.31, -.34, -.34, trim)
			}
		}
		if i%16 == 0 {
			v := point(i, radius+.32, 0)
			sz := V{.73, 1.25, .85}
			if i%32 == 16 {
				sz.X, sz.Y = sz.Y, sz.X
			}
			m.box(v, sz, dark)
			m.box(v.add(V{0, 0, -.446}), sz.mul(.53), inner)
		}
	}
	return m
}
func rock() Mesh {
	var m Mesh
	v := func(x, y int) V {
		th, phi := float64(x%9)*pi*2/9, (float64(y)/6-.5)*pi
		r := .89 + .18*sin(float64((x%9+6*y)*11))
		return V{cos(th) * cos(phi) * r, sin(phi) * r, sin(th) * cos(phi) * r}
	}
	for y := 0; y < 6; y++ {
		for x := 0; x < 9; x++ {
			m.quad(v(x, y), v(x+1, y), v(x+1, y+1), v(x, y+1), mix(0x3f3550, 0x976061, .42+.38*sin(float64(x+y*19))))
		}
	}
	return m
}
