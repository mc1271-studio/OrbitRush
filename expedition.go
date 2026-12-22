package main

import "math"

// 三条新航线的地标按绝对里程和左右岸编号生成；只绘制视锥内的近景，
// 保持长时间飞行时的图元数量稳定。所有结构都避开飞船可操作的区域。
func (e *Engine) expedition(z float64, level int, menu bool) {
	start := int(z / 23)
	for _, s := range [2]float64{-1, 1} {
		for j := start - 1; j <= start+13; j++ {
			q := float64(j) * 23
			seed := j*337 + int(s)*19
			shift := 0.
			if menu {
				shift = 10
			}
			x := (22 + shift + 6*hash(seed)) * s
			if math.Abs(x-e.cam.pos.X) > 1.06*(q+18-e.cam.pos.Z)+10 {
				continue
			}
			switch level {
			case 3:
				h := 10 + 23*hash(seed+16)
				e.ice(V{x, -14, q}, 6, h, seed)
				if q-z < 156 {
					e.ice(V{s * (18.7 + shift), -13, q + 11}, 3.4, h*.66, seed+133)
				}
				e.ice(V{x * 1.92, -16, q + 9}, 13, 22+25*hash(seed+66), seed+171)
			case 4:
				if j%3 == 0 {
					e.obelisk(V{x, -14, q}, 2.8, 23+hash(seed)*14, seed)
				} else {
					e.temple(V{x, -14, q}, 12.5+hash(seed)*4.1, seed)
				}
				if j%2 == 0 {
					e.pyramid(V{x * 2.35, -15, q + 8}, 18, 15+hash(seed+66)*28)
				}
			case 5:
				if (j+int(s))%3 == 0 {
					e.dock(V{x * 1.25, -3 + 19*hash(seed), q + 12}, 5.7, seed, z)
				} else {
					e.needle(V{x, -16, q + 9}, 15+20*hash(seed+19), seed, z)
				}
				if j%2 == 0 {
					e.needle(V{x * 2.17, -18, q + 5}, 17+32*hash(seed+8), seed+54, z)
				}
			}
		}
		if menu {
			continue
		}
		for n := start - 2; n <= start+10; n++ {
			// 贴水的分段光标给玩家提供运动参照。
			p := V{14.9 * s, -8.7, float64(n) * 23}
			c := []uint32{0xb9f6ff, 0xffc349, 0x47ffaf}[level-3]
			e.beam(p, p.add(V{0, 0, 21}), .072, c)
			if level == 3 {
				e.ice(p.add(V{s * 1.7, -2, 0}), 1.48, 3.53, n)
			} else {
				e.prism(p.add(V{0, -.47, 0}), .49, .53, 0x273452, 0x222848, c)
			}
			e.glow(p, 2.3, .62, .39, c)
		}
	}
	if !menu && level == 4 {
		for j := int(z / 126); j <= int(z/126)+1; j++ {
			e.solarBridge(float64(j)*126 + 81)
		}
	}
	if level == 3 {
		e.snow(z)
	}
}

// 冰柱的六个晶面从海床过渡到透蓝色尖端，每个尖端有独立倾角。
func (e *Engine) ice(p V, w, h float64, seed int) {
	var base, lip [6]V
	drift := V{(hash(seed+66) - .5) * w, 0, (hash(seed+173) - .5) * w}
	tip := p.add(drift.mul(1.34)).add(V{0, h, 0})
	a0 := hash(seed) * pi
	for j := 0; j < 6; j++ {
		a := float64(j)*pi/3 + a0
		f := V{w * cos(a), 0, w * sin(a)}
		base[j] = p.add(f)
		lip[j] = p.add(f.mul(.57 + .26*hash(seed+j*34))).add(drift).add(V{0, h * (.62 + .19*hash(seed+j*62)), 0})
	}
	for j := 0; j < 6; j++ {
		i := (j + 1) % 6
		// 三角形按内法线绕序。依据视点剔除背面，而非固定朝向剔除。
		gleam := hash(seed + j*17)
		v := .14 + .75*gleam
		mid := mix(0x163261, 0x44c3d5, v)
		top := mix(0x3589b2, 0xdcffff, v)
		e.iceFace(base[j], base[i], lip[j], mix(mid, 0x0d3861, .43))
		e.iceFace(base[i], lip[i], lip[j], mid)
		e.iceFace(lip[j], lip[i], tip, top)
		if gleam > .58 && p.Z-e.cam.pos.Z < 140 {
			e.beam(tip, lip[j], .057, 0xe6ffff)
			e.beam(lip[j], lip[j].lerp(base[j], .83), .036, 0xb8eff7)
		}
	}
	if p.Z-e.cam.pos.Z < 98 && w > 2 {
		e.glow(tip, 2.3, .49, .95, 0x71f9ff)
	}
}
func (e *Engine) iceFace(a, b, c V, col uint32) {
	if b.sub(a).cross(c.sub(a)).dot(e.cam.pos.sub(a)) < 0 {
		e.tri(a, b, c, col)
	}
}
func (e *Engine) snow(z float64) {
	for j := 0; j < 80; j++ {
		a := j * 99
		q := math.Mod(hash(a+1)*94+z*.08-z, 94)
		if q < 0 {
			q += 94
		}
		if q < 5 {
			continue
		}
		x := hash(a+2)*60 - 30 + sin(z*.06+float64(j))*.39
		y := math.Mod(hash(a)*36-z*.058, 36)
		if y < 0 {
			y += 36
		}
		p := V{x, y - 13, q + e.cam.pos.Z}
		e.beam(p, p.add(V{.026, .081, .025}), .028, 0xe2ffff)
	}
}

// 长方形台基只提交正面、朝向航道的一面和顶面，远景免去背面开销。
func (e *Engine) prism(p V, w, h float64, front, side, top uint32) {
	s := math.Copysign(1, p.X)
	a := p.add(V{-w * s, 0, -w})
	b := p.add(V{w * s, 0, -w})
	c := p.add(V{-w * s, 0, w})
	d := p.add(V{w * s, 0, w})
	up := V{0, h, 0}
	e.quad(a, b, b.add(up), a.add(up), front)
	e.quad(a, c, c.add(up), a.add(up), side)
	e.quad(a.add(up), b.add(up), d.add(up), c.add(up), top)
}
func (e *Engine) temple(p V, h float64, seed int) {
	w := 5.55
	e.prism(p, w, h, 0x945237, 0x6d382c, 0xe9a754)
	e.prism(p.add(V{0, 9, 0}), 5.9, 1.0, 0xbd6c3a, 0x753730, 0xf6af47)
	e.prism(p.add(V{0, h - .64, 0}), 5.89, .67, 0xebb75d, 0x96502e, 0xf9c763)
	e.prism(p.add(V{0, h, 0}), 4.83, .76, 0xc48338, 0x794329, 0xeaa644)
	e.prism(p.add(V{0, h + .76, 0}), 3.88, .67, 0xeaaa55, 0x9b532e, 0xffca60)
	if p.Z-e.cam.pos.Z > 160 {
		return
	}
	x := p.X - math.Copysign(w+.013, p.X)
	// 阴影石龛和浅浮雕金线
	for j := -2; j <= 2; j++ {
		d := float64(j) * 2
		a := V{p.X + d, p.Y + 1, p.Z - w - .02}
		b := V{x, p.Y + 1, p.Z + d}
		up := V{0, 7.52, 0}
		for _, q := range [2]V{a, b} {
			e.beam(q, q.add(up), .24, 0x4b2532)
			if hash(seed+j) > .35 {
				e.beam(q.add(V{0, 7.07, -.06}), q.add(up).add(V{0, 0, -.06}), .16, 0xffc53a)
			}
		}
	}
	for j := -3; j <= 3; j++ {
		q := V{p.X + float64(j)*1.37, p.Y + h - 1.04, p.Z - w - .08}
		e.beam(q, q.add(V{0, -.9, 0}), .28, 0x612f23)
	}
}
func (e *Engine) pyramid(p V, w, h float64) {
	a := p.add(V{-w, 0, -w})
	b := p.add(V{w, 0, -w})
	c := p.add(V{w, 0, w})
	d := p.add(V{-w, 0, w})
	tip := p.add(V{0, h, 0})
	e.tri(a, b, tip, 0xce7738)
	e.tri(a, d, tip, 0x703129)
	e.tri(b, c, tip, 0xf1ac4e)
	for _, q := range []float64{.24, .5, .8} {
		e.beam(a.lerp(tip, q), b.lerp(tip, q), .19, 0xffc866)
	}
	e.beam(a, tip, .21, 0xffdf86)
	e.glow(tip, 3.5, .78, .62, 0xff8a21)
}
func (e *Engine) obelisk(p V, w, h float64, seed int) {
	e.prism(p, w*1.71, 7, 0x9c532c, 0x6b3531, 0xc88538)
	e.prism(p, w, h, 0x713633, 0xad5a35, 0xfdac4b)
	top := p.add(V{0, h, 0})
	for i, dy := range []float64{-3.6, -1.12, -.54} {
		e.prism(top.add(V{0, dy, 0}), w*1.18, .39, 0xdeb05b, 0xc06931, 0xffcb55)
		if i == 0 {
			e.prism(top.add(V{0, dy + .38, 0}), w*1.12, .54, 0x25183a, 0x5b2530, 0xffd588)
		}
	}
	e.pyramid(top, w, 3.82)
	if p.Z-e.cam.pos.Z > 169 {
		return
	}
	q := p.add(V{0, 0, -w - .016})
	for _, sign := range []float64{-1, 1} {
		b := q.add(V{sign * w * .81, 7, 0})
		e.beam(b, b.add(V{0, h - 11, 0}), .093, 0xffac34)
	}
	for j := 0; j < 4; j++ {
		base := q.add(V{0, h - 6 - float64(j)*3.15, 0})
		for _, s := range []float64{-1, 1} {
			fl := base.add(V{s * 1.13, 0, 0})
			e.beam(fl, base.add(V{0, -1, 0}), .117, 0xfeb042)
			if hash(seed+j) > .45 {
				e.beam(fl, base.add(V{0, 1, 0}), .117, 0xffdf79)
			}
		}
	}
}
func (e *Engine) solarBridge(z float64) {
	if z <= e.cam.pos.Z+.3 {
		return
	}
	const n = 16
	// 建拱采用独立楔形石块，开放跨度 33 米。
	at := func(j int, r, d float64) V { a := float64(j) * pi / n; return V{cos(a) * r, 6 + sin(a)*r*.82, z + d} }
	for j := 0; j < n; j++ {
		a, b, c, d := at(j, 16.5, 0), at(j+1, 16.5, 0), at(j+1, 20, 0), at(j, 20, 0)
		e.quad(a, b, c, d, mix(0x9a4b27, 0xeaa452, hash(j)))
		e.quad(a, b, at(j+1, 16.5, 3), at(j, 16.5, 3), 0x6f3932)
		e.beam(a, b, .12, 0xffdb6e)
		e.beam(c, d, .19, 0xefaf45)
		e.beam(a, d, .06, 0x64302a)
	}
	for _, s := range []float64{-1, 1} {
		p := V{s * 18.25, -12, z + 1.75}
		e.prism(p, 1.75, 18, 0xb95f32, 0x6a332e, 0xffac32)
		e.prism(p.add(V{0, 16.92, 0}), 2.41, .69, 0xe5a040, 0x9b4c29, 0xffc466)
		e.beam(V{s * 16.4, -12, z}, V{s * 16.4, 6, z}, .077, 0xffdb6e)
	}
}

// 极光之门的悬浮船坞以四层圆台组成，环形灯阵沿着轮缘旋转。
func (e *Engine) dock(p V, w float64, seed int, z float64) {
	if p.Z < e.cam.pos.Z {
		return
	}
	p.Y += .66 * sin(z*.034+float64(seed))
	segments := 12
	if p.Z-e.cam.pos.Z < 95 {
		segments = 18
	}
	at := func(j int, r, dy float64) V {
		a := 2 * pi * float64(j) / float64(segments)
		return p.add(V{w * r * cos(a), dy * w, w * r * sin(a)})
	}
	for j := 0; j < segments; j++ {
		a, b, c, d := at(j, 1, .09), at(j+1, 1, .09), at(j+1, .61, -.4), at(j, .61, -.4)
		e.quad(a, b, c, d, mix(0x0d1932, 0x2f6389, hash(seed+j)))
		e.quad(a, b, at(j+1, .49, .32), at(j, .49, .32), 0x427192)
		e.tri(c, d, p.add(V{0, -.62 * w, 0}), 0x173655)
		e.tri(at(j, .49, .32), at(j+1, .49, .32), p.add(V{0, w * .72, 0}), mix(0x265589, 0x45a8c7, hash(j)))
		e.beam(a, b, .11, 0x45ffb5)
		e.beam(c, d, .07, 0x60cbfd)
		if j%3 == 0 && p.Z-e.cam.pos.Z < 122 {
			a := float64(j)*pi*2/float64(segments) + z*.025
			q := p.add(V{w * 1.1 * cos(a), .14 * w, w * 1.1 * sin(a)})
			e.glow(q, w*.56, 1.19, .6, 0x22ffba)
		}
	}
}
func (e *Engine) needle(p V, h float64, seed int, z float64) {
	w := 1.75 + 2*hash(seed)
	e.prism(p, w, h, 0x152746, 0x224465, 0x3a788f)
	e.prism(p.add(V{0, h * .47, 0}), w*1.12, .81, 0x287294, 0x135984, 0x68d7fc)
	tip := p.add(V{0, h + 5, 0})
	for j := 0; j < 4; j++ {
		q := p.add(V{w * math.Copysign(1, cos((float64(j)+.5)*pi/2)), h, w * math.Copysign(1, sin((float64(j)+.5)*pi/2))})
		e.beam(q, tip, .17, 0x54f8cf)
		e.beam(q, q.add(V{0, -h, 0}), .065, 0x269fb5)
	}
	e.glow(tip, 1.89, .78, .92, 0x17ffc9)
	if p.Z-e.cam.pos.Z > 150 {
		return
	}
	// 常亮的侧翼导轨和分层信号窗。
	edge := p.X - math.Copysign(w+.05, p.X)
	for j := -1; j <= 1; j++ {
		q := V{edge, p.Y + h*.16, p.Z + float64(j)*w*.5}
		e.beam(q, q.add(V{0, h * .78, 0}), .07, 0x1d848a)
	}
	for j := 0; j < 14; j++ {
		y := p.Y + h*(.11+.059*float64(j))
		if j == 6 {
			continue
		}
		q := V{p.X - w*.67, y, p.Z - w - .05}
		e.beam(q, q.add(V{w * (.58 + .76*hash(seed+j)), 0, 0}), .077, mix(0x316ba1, 0x59f7bf, hash(seed+j*7)))
	}
	phase := z*.05 + float64(seed)
	for j := 0; j < 16; j++ {
		at := func(k int) V {
			a := float64(k)*pi/8 + phase
			return tip.add(V{w * 1.9 * cos(a), .84*sin(phase) + 1.64*cos(a) - 3, w * 1.9 * sin(a)})
		}
		col := uint32(0x15dda4)
		if j%4 == 0 {
			col = 0xc6fffa
		}
		e.beam(at(j), at(j+1), .185, col)
	}
}
