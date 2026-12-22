package main

import "math"

// 低多边形玄武岩柱。相邻截面共享顶点，分层颜色表现矿脉和熔岩。
func (e *Engine) crag(pos V, w, h float64, seed int) {
	var base, shoulder, top [7]V
	for j := 0; j < 7; j++ {
		a := float64(j) * 2 * pi / 7
		d := V{cos(a), 0, sin(a)}
		base[j] = pos.add(d.mul(w * (.94 + .17*hash(seed+j))))
		shoulder[j] = pos.add(d.mul(w * .71)).add(V{0, h * (.5 + .19*hash(seed+j+2)), 0})
		top[j] = pos.add(d.mul(w * (.19 + .28*hash(seed+j+18)))).add(V{w * .17, h * (.85 + .16*hash(seed+j+17)), 0})
	}
	for j := 0; j < 7; j++ {
		k := (j + 1) % 7
		c := mix(0x211834, 0x984148, .09+.62*hash(j*42+seed))
		e.tri(base[j], base[k], shoulder[j], c)
		e.tri(shoulder[j], base[k], shoulder[k], mix(c, 0x371d38, .43))
		upper := mix(c, 0xea6640, .11+.18*hash(j*3+seed))
		e.tri(shoulder[j], shoulder[k], top[j], upper)
		e.tri(top[j], top[k], shoulder[k], mix(upper, 0x362139, .4))
		e.tri(top[j], top[k], pos.add(V{0, h * .88, 0}), 0xdb6856)
		if j == 5 && seed%3 == 0 {
			at := shoulder[j].add(V{0, 0, -.22})
			end := top[j].lerp(at, .28).add(V{0, 0, -.22})
			e.beam(at, end, .115, 0xff7328)
			e.beam(at, base[j].add(V{0, 0, -.18}), .143, 0xff5c13)
			e.glow(at, 3, .62, .84, 0xff3916)
		}
	}
}

// 永夜星城的连续跨河拱梁，保留飞行空间。
func (e *Engine) arches(z float64) {
	for i := int(z / 83); i <= int(z/83)+2; i++ {
		for j := 0; j < 2; j++ {
			q := float64(i)*83 + 42 + float64(j)*10
			if q < z-16 {
				continue
			}
			points := [6]V{{-16, -11, q}, {-16, 8, q}, {-9, 15, q}, {9, 15, q}, {16, 8, q}, {16, -11, q}}
			for k := 0; k < 5; k++ {
				p, b := points[k], points[k+1]
				e.beam(p, b, .93, 0x221d41)
				e.beam(p.add(V{0, 0, -1.02}), b.add(V{0, 0, -1.02}), .13, 0xaa63fb)
				e.beam(p.add(V{0, 0, 1.3}), b.add(V{0, 0, 1.3}), .36, 0x54457f)
				if k > 0 {
					e.glow(p.add(V{0, 0, -1.23}), 2.72, .64, .61, 0xcb55ff)
				}
			}
		}
	}
}

// 机翼的高对比斜边先做局部颜色过渡，再覆盖原分辨率 HUD，避免模糊字形。
func (e *Engine) polish(x0, y0, x1, y1 int) {
	x0 = max(1, int(float64(x0)*e.s))
	x1 = min(e.w-1, int(float64(x1)*e.s))
	y0 = max(1, int(float64(y0)*e.s))
	y1 = min(e.h-1, int(float64(y1)*e.s))
	if x1 <= x0 || y1 <= y0 {
		return
	}
	var prev, cur [1920]uint32
	a, b := prev[:e.w], cur[:e.w]
	copy(a, e.px[(y0-1)*e.w:y0*e.w])
	for y := y0; y < y1; y++ {
		line := e.px[y*e.w : (y+1)*e.w]
		copy(b, line)
		next := e.px[(y+1)*e.w : (y+2)*e.w]
		for i := x0; i < x1; i++ {
			v := b[i]
			l, r, t, d := b[i-1], b[i+1], a[i], next[i]
			if v == l && v == r && t == v && d == v {
				continue
			}
			lum := int(v >> 8 & 255)
			lng, rng, upg, dng := int(l>>8&255)-lum, int(r>>8&255)-lum, int(t>>8&255)-lum, int(d>>8&255)-lum
			if max(lng, rng, upg, dng) < 44 && min(lng, rng, upg, dng) > -44 {
				continue
			}
			side := l
			if lng*lng < rng*rng {
				side = r
				lng = rng
			}
			up := t
			if upg*upg < dng*dng {
				up = d
				upg = dng
			}
			if lng*upg > 1400 {
				line[i] = blend(v, blend(side, up, 128), 87)
			} else if lng*lng > 5000 {
				line[i] = blend(v, side, 32)
			} else if upg*upg > 5000 {
				line[i] = blend(v, up, 32)
			}
		}
		a, b = b, a
	}
}
func (e *Engine) speedLines(d float64, level int) {
	for i := 0; i < 62; i++ {
		a := 2 * pi * hash(i*143)
		z := math.Mod(hash(7+i)*80-d*1.13, 80)
		if z < 0 {
			z += 80
		}
		if z < 4 {
			continue
		}
		p := V{(10 + hash(i+137)*7) * cos(a), (9 + hash(i+313)*5) * sin(a), d - 16.5 + z}
		color := [6]uint32{0x79add9, 0xe97943, 0x897ad1, 0xdbfaff, 0xf8c785, 0x42d7bd}[level]
		e.beam(p, p.add(V{0, 0, 1.5}), .014, color)
	}
}
