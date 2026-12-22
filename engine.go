package main

// Orbit 3D — 右向 X、上向 Y、前向 Z 的三维软件光栅器。
// 各场景复用网格、相机、深度缓冲、光照、雾和辉光，不调用现成游戏引擎。
import (
	"image"
	"math"
	"unsafe"
)

const ViewW, ViewH = 1280, 720
const pi = math.Pi

func clamp(x, a, b float64) float64 { return min(b, max(a, x)) }
func sat(x float64) float64         { return clamp(x, 0, 1) }
func sin(x float64) float64         { return math.Sin(x) }
func cos(x float64) float64         { return math.Cos(x) }
func sq(x float64) float64          { return x * x }

type V struct{ X, Y, Z float64 }

func (a V) add(b V) V             { return V{a.X + b.X, a.Y + b.Y, a.Z + b.Z} }
func (a V) sub(b V) V             { return V{a.X - b.X, a.Y - b.Y, a.Z - b.Z} }
func (a V) mul(t float64) V       { return V{a.X * t, a.Y * t, a.Z * t} }
func (a V) dot(b V) float64       { return a.X*b.X + a.Y*b.Y + a.Z*b.Z }
func (a V) cross(b V) V           { return V{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X} }
func (a V) norm() V               { return a.mul(1 / math.Sqrt(max(1e-18, a.dot(a)))) }
func (a V) lerp(b V, t float64) V { return a.add(b.sub(a).mul(t)) }

type Pose struct{ pos, x, y, z V }

func pose(p V, yaw, pitch, roll float64) Pose {
	sy, cy := math.Sincos(yaw)
	sp, cp := math.Sincos(pitch)
	sr, cr := math.Sincos(roll)
	f := V{sy * cp, sp, cy * cp}
	r := V{cy, 0, -sy}
	u := f.cross(r)
	return Pose{p, r.mul(cr).add(u.mul(sr)), u.mul(cr).sub(r.mul(sr)), f}
}
func (p Pose) vector(v V) V { return p.x.mul(v.X).add(p.y.mul(v.Y)).add(p.z.mul(v.Z)) }
func (p Pose) world(v V) V  { return p.pos.add(p.vector(v)) }
func (p Pose) local(v V) V  { v = v.sub(p.pos); return V{v.dot(p.x), v.dot(p.y), v.dot(p.z)} }

type Face struct {
	a, b, c, n V
	col        uint32
	lit        bool
}
type Mesh []Face

func (m *Mesh) tri(a, b, c V, col uint32) {
	*m = append(*m, Face{a, b, c, b.sub(a).cross(c.sub(a)).norm(), col, col < 0x1000000})
}
func (m *Mesh) quad(a, b, c, d V, col uint32) { m.tri(a, b, c, col); m.tri(c, d, a, col) }
func (m *Mesh) box(p, s V, c uint32) {
	q := s.mul(.5)
	a, b := p.sub(q), p.add(q)
	v := [8]V{{a.X, a.Y, a.Z}, {a.X, b.Y, a.Z}, {b.X, b.Y, a.Z}, {b.X, a.Y, a.Z}, {a.X, a.Y, b.Z}, {a.X, b.Y, b.Z}, {b.X, b.Y, b.Z}, {b.X, a.Y, b.Z}}
	for _, f := range [6][4]int{{0, 1, 2, 3}, {7, 6, 5, 4}, {4, 5, 1, 0}, {3, 2, 6, 7}, {1, 5, 6, 2}, {4, 0, 3, 7}} {
		m.quad(v[f[0]], v[f[1]], v[f[2]], v[f[3]], c)
	}
}
func (m *Mesh) panel(path []V, thickness float64, c, side uint32) {
	d := V{0, thickness, 0}
	for i := 1; i < len(path)-1; i++ {
		m.tri(path[0], path[i], path[i+1], c)
		m.tri(path[0].sub(d), path[i+1].sub(d), path[i].sub(d), side)
	}
	for i, a := range path {
		b := path[(i+1)%len(path)]
		m.quad(a, b, b.sub(d), a.sub(d), side)
	}
}

// 位 24 表示自发光，低三字节是 sRGB。
const emit = 0x1000000

func rgb(r, g, b float64) uint32 {
	return uint32(clamp(r, 0, 255))<<16 | uint32(clamp(g, 0, 255))<<8 | uint32(clamp(b, 0, 255))
}
func mix(a, b uint32, t float64) uint32 {
	k := uint32(256 * sat(t))
	j := 256 - k
	return (((a&0xff00ff)*j+(b&0xff00ff)*k)&0xff00ff00 | ((a&0xff00)*j+(b&0xff00)*k)&0xff0000) >> 8
}
func pack(c uint32) uint32    { return 0xff000000 | (c&255)<<16 | (c & 0xff00) | (c >> 16 & 255) }
func words(p []byte) []uint32 { return unsafe.Slice((*uint32)(unsafe.Pointer(&p[0])), len(p)/4) }
func blend(a, b uint32, alpha int) uint32 {
	k := uint32(alpha)
	j := 256 - k
	return 0xff000000 | (((a&0xff00ff)*j+(b&0xff00ff)*k)&0xff00ff00|((a&0xff00)*j+(b&0xff00)*k)&0xff0000)>>8
}

type Glow struct {
	p                       V
	radius, strength, shape float64
	c                       uint32
}
type Engine struct {
	out          *image.RGBA
	px           []uint32
	depth        []float32
	w, h         int
	s, f, cx, cy float64
	cam          Pose
	fog          uint32
	sun          V
	lights       []Glow
}

func (e *Engine) resize(h int) {
	if e.h == h {
		return
	}
	w := h * 16 / 9
	e.out = image.NewRGBA(image.Rect(0, 0, w, h))
	e.px = words(e.out.Pix)
	e.depth = make([]float32, w*h)
	e.w = w
	e.h = h
	e.s = float64(h) / ViewH
}
func (e *Engine) begin(sky *image.RGBA, cam Pose, focal, cx, cy float64, stage int) {
	e.cam = cam
	e.f = focal * e.s
	e.cx = cx * e.s
	e.cy = cy * e.s
	e.lights = e.lights[:0]
	e.fog = []uint32{0x9c96af, 0xc15a5d, 0x7957ac, 0x8bcfe0, 0xe3955a, 0x4a9a99}[stage]
	e.sun = V{-.45, .65, .61}.norm()
	clear(e.depth)
	copy(e.out.Pix, sky.Pix)
}
func (e *Engine) proj(a V) V { inv := 1 / a.Z; return V{e.cx + a.X*inv*e.f, e.cy - a.Y*inv*e.f, inv} }
func (e *Engine) project(w V) (float64, float64, float64) {
	v := e.proj(e.cam.local(w))
	return v.X / e.s, v.Y / e.s, v.Z
}
func (e *Engine) mesh(m Mesh, p Pose, k float64) {
	for i := range m {
		f := &m[i]
		a := p.world(f.a.mul(k))
		b := p.world(f.b.mul(k))
		c := p.world(f.c.mul(k))
		col := f.col
		if f.lit {
			n := p.vector(f.n)
			eye := e.cam.pos.sub(a)
			if n.dot(eye) < 0 {
				n = n.mul(-1)
			}
			// 冷色天光、暖色主光和高光反射
			sky := sat(n.Y*.5 + .5)
			direct := max(0., n.dot(e.sun))
			view := eye.norm()
			rim := sq(1 - sat(n.dot(view)))
			shine := sq(sq(sq(sq(max(0., n.dot(e.sun.add(view).norm()))))))
			l := .31 + .55*sky + .21*direct
			col = rgb(float64(col>>16)*l+direct*28+shine*70+rim*8, float64(col>>8&255)*(l+.04)+direct*14+shine*69+rim*22, float64(col&255)*(l+.14)+9+shine*55+rim*39)
		}
		e.tri(a, b, c, col)
	}
}
func (e *Engine) quad(a, b, c, d V, col uint32) { e.tri(a, b, c, col); e.tri(c, d, a, col) }
func (e *Engine) tri(a, b, c V, col uint32) {
	a = e.cam.local(a)
	b = e.cam.local(b)
	c = e.cam.local(c)
	if max(a.Z, b.Z, c.Z) < near {
		return
	}
	z := (a.Z + b.Z + c.Z) / 3
	if z > 34 {
		u := sat((z - 34) / 305)
		if col >= emit {
			u *= u
		}
		col = mix(col, e.fog, u*.85)
	}
	co := pack(col)
	if min(a.Z, b.Z, c.Z) >= near {
		e.raster(e.proj(a), e.proj(b), e.proj(c), co)
		return
	}
	// 近裁剪面截断，避免几何体穿越镜头时发生反转
	var poly [4]V
	n := 0
	prev := c
	for _, v := range [3]V{a, b, c} {
		if (prev.Z >= near) != (v.Z >= near) {
			v2 := prev.lerp(v, (near-prev.Z)/(v.Z-prev.Z))
			poly[n] = e.proj(v2)
			n++
		}
		if v.Z >= near {
			poly[n] = e.proj(v)
			n++
		}
		prev = v
	}
	for i := 2; i < n; i++ {
		e.raster(poly[0], poly[i-1], poly[i], co)
	}
}

const near = .35

// 以像素中心为采样点，扫描线性插值 1/Z；共享边使用相同的半开区间。
func (e *Engine) raster(a, b, c V, co uint32) {
	if a.Y > b.Y {
		a, b = b, a
	}
	if b.Y > c.Y {
		b, c = c, b
	}
	if a.Y > b.Y {
		a, b = b, a
	}
	if c.Y < .5 || a.Y >= float64(e.h) || max(a.X, b.X, c.X) < .5 || min(a.X, b.X, c.X) >= float64(e.w) {
		return
	}
	ba, ca := b.sub(a), c.sub(a)
	area := ba.X*ca.Y - ba.Y*ca.X
	if math.Abs(area) < .0001 {
		return
	}
	dzx := (ba.Z*ca.Y - ba.Y*ca.Z) / area
	dzy := (ba.X*ca.Z - ca.X*ba.Z) / area
	long := ca.X / ca.Y
	for part := 0; part < 2; part++ {
		v, w := a, b
		if part == 1 {
			v, w = b, c
		}
		y0 := max(0, int(math.Ceil(v.Y-.5)))
		y1 := min(e.h, int(math.Ceil(w.Y-.5)))
		if y1 <= y0 {
			continue
		}
		short := (w.X - v.X) / (w.Y - v.Y)
		for y := y0; y < y1; y++ {
			fy := float64(y) + .5
			x0 := a.X + (fy-a.Y)*long
			x1 := v.X + (fy-v.Y)*short
			if x0 > x1 {
				x0, x1 = x1, x0
			}
			l := max(0, int(math.Ceil(x0-.5)))
			r := min(e.w, int(math.Ceil(x1-.5)))
			if l >= r {
				continue
			}
			off := y * e.w
			z := float32(a.Z + (float64(l)+.5-a.X)*dzx + (fy-a.Y)*dzy)
			step := float32(dzx)
			ds := e.depth[off+l : off+r]
			px := e.px[off+l : off+r]
			for i := range ds {
				if z > ds[i] {
					ds[i] = z
					px[i] = co
				}
				z += step
			}
		}
	}
}
func (e *Engine) glow(pos V, r, power, shape float64, c uint32) {
	e.lights = append(e.lights, Glow{pos, r, power, shape, c})
}
func (e *Engine) finish() {
	for _, l := range e.lights {
		v := e.cam.local(l.p)
		if v.Z < .58 {
			continue
		}
		p := e.proj(v)
		x, y := int(p.X), int(p.Y)
		if x < 0 || x >= e.w || y < 0 || y >= e.h || e.depth[y*e.w+x] > float32(1/max(.01, v.Z-l.radius*.25)) {
			continue
		}
		r := min(l.radius*e.f*p.Z, float64(e.w)*.27)
		e.bloom(p.X, p.Y, r, r*l.shape, l.strength, l.c)
	}
}
func (e *Engine) bloom(x, y, rx, ry, k float64, c uint32) {
	if rx < .5 || ry < .5 {
		return
	}
	invx := 1 / sq(rx)
	invy := 1 / sq(ry)
	cr, cg, cb := float64(c>>16&255)*k, float64(c>>8&255)*k, float64(c&255)*k
	for j := max(0, int(y-ry)); j < min(e.h, int(y+ry)+1); j++ {
		yy := sq(float64(j)-y) * invy
		for i := max(0, int(x-rx)); i < min(e.w, int(x+rx)+1); i++ {
			r2 := sq(float64(i)-x)*invx + yy
			if r2 > 1 {
				continue
			}
			a := sq(1-r2) / (1 + 10*r2)
			idx := j*e.w + i
			v := e.px[idx]
			e.px[idx] = 0xff000000 | min(255, (v&255)+uint32(cr*a)) | min(255, (v>>8&255)+uint32(cg*a))<<8 | min(255, (v>>16&255)+uint32(cb*a))<<16
		}
	}
}
