package main

// 1.1 的前六种涂装保留原有的局部着色。新增款对可喷涂的整个机体
// 进行平面分割，采用带斜率的条纹、描边、外翼色块与发光饰件。
type finish struct {
	outer, trim, light   uint32
	slope, offset, width float64
}

var finishes = [paintCount - 6]finish{
	{0xedfbff, 0x264fc3, 0xa2faff, .27, 1.84, .18},
	{0x151429, 0xfba63c, 0xff728f, -.43, 1.73, .28},
	{0xffeff1, 0xad0c4a, 0xff8fb3, .46, 1.37, .094},
	{0x251c2b, 0xffbd24, 0xff5721, .79, 1.91, .12},
	{0x0a4c83, 0xf9e06b, 0x00ffc4, -.23, 1.33, .23},
	{0x26232c, 0x151515, 0xfaff6c, .41, 1.17, .31},
	{0x00c9c9, 0xfff6cc, 0xffb580, -.72, 2.04, .23},
	{0x061237, 0x30dfff, 0x49faff, .14, 1.13, .13},
	{0x141238, 0x0cffe9, 0xff2fff, .71, 1.54, .15},
	{0xa93160, 0xfff4b2, 0xffbc92, -.1, 1.88, .2},
	{0x0b0d16, 0xc3d4e9, 0xff3d36, -.34, 2.02, .088},
	{0xff9e26, 0x0d4375, 0x78ffff, .26, 1.44, .24},
}

func dressedModel(plane, paint int) Mesh {
	base := pigments[paint]
	raw := fleetModel(plane, base)
	if paint < 6 {
		return raw
	}
	s := finishes[paint-6]
	out := make(Mesh, 0, len(raw)*2)
	for _, f := range raw {
		if !f.lit {
			// 保留喷口的白芯与蓝色冷却环。
			if f.col != emit+0xffffff && f.col != ice && f.col != emit+0x0aa7ff {
				f.col = emit + s.light
			}
			out = append(out, f)
			continue
		}
		// 内骨架、座舱玻璃、炮管等暗部不重喷。
		shade := int(f.col>>16)*3 + int((f.col>>8)&255)*5 + int(f.col&255)*2
		if f.col != base && (shade < 380 || f.col == steel || f.col == 0x103354 || f.col == 0x095885 || f.col == 0x3087a7 || f.col == 0x284c9f && plane == 8) {
			out = append(out, f)
			continue
		}
		// 所有颜色遵守相同的亮度层次，使拼接装甲在换色后仍有可见的边界。
		tint := func(c uint32) uint32 {
			if f.col == base {
				return c
			}
			if shade > 1960 {
				return mix(c, 0xffffff, .245)
			}
			return mix(c, black, clamp(1-float64(shade)/1740, 0, .45))
		}
		axis := V{1, .132, s.slope}
		if f.a.X+f.b.X+f.c.X < 0 {
			axis.X = -1
		}
		// 由左到右依次切出主色、窄边、主色、光边、外翼。
		bounds := [4]float64{s.offset, s.offset + s.width, s.offset + s.width*1.67, s.offset + s.width*2.07}
		colors := [5]uint32{base, s.trim, base, s.trim, s.outer}
		poly := [6]V{f.a, f.b, f.c}
		count := 3
		for j, c := range colors {
			var left, right [6]V
			nl, nr := 0, 0
			allOnPlane := true
			if j == len(bounds) {
				left, nl = poly, count
			} else {
				prev := poly[count-1]
				d0 := prev.dot(axis) - bounds[j]
				for _, p := range poly[:count] {
					d := p.dot(axis) - bounds[j]
					if d != 0 {
						allOnPlane = false
					}
					if d0 < 0 && d > 0 || d0 > 0 && d < 0 {
						pt := prev.lerp(p, d0/(d0-d))
						left[nl], right[nr] = pt, pt
						nl++
						nr++
					}
					if d <= 0 {
						left[nl] = p
						nl++
					}
					if d >= 0 {
						right[nr] = p
						nr++
					}
					prev, d0 = p, d
				}
			}
			for k := 2; k < nl; k++ {
				out = append(out, Face{left[0], left[k-1], left[k], f.n, tint(c), true})
			}
			if nr < 3 || allOnPlane {
				break
			}
			poly, count = right, nr
		}
	}
	return out
}

// 选择色样只提供预览，按购买或应用按钮后才会改变当前涂装和余额。
func paintSwatch(i int) Button { return Button{627 + 32*i, 582, 32, 39, ""} }
func (g *Game) liveryPalette() {
	u := &g.ui
	u.tile(608, 572, 614, 91, 13, ink, 225)
	for i, c := range pigments {
		b := paintSwatch(i)
		if i == g.tint {
			u.tile(b.x+1, b.y, 30, 37, 4, white, 256)
			u.tile(b.x+3, b.y+2, 26, 33, 3, ink, 256)
		}
		u.tile(b.x+5, b.y+4, 22, 29, 3, c, 256)
		if i >= 6 {
			f := finishes[i-6]
			u.tile(b.x+5, b.y+20, 22, 13, 3, f.outer, 256)
			u.tile(b.x+5, b.y+15, 22, 3, 0, f.trim, 256)
		}
		if g.hasPaint(i) {
			u.box(b.x+10, b.y+40, 12, 2, cyan, 256)
		}
	}
}
