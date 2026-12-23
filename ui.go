package main

import (
	_ "embed"
	"fmt"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"math"
	"math/bits"
	"strings"
)

//go:embed assets/CJK.otf
var cjkFont []byte

//go:embed assets/Latin.ttf
var latinFont []byte

//go:embed assets/MC1271-Vector.ttf
var vectorFont []byte

const (
	white = 0xf4fbff
	cyan  = 0x4febff
	amber = 0xffcf69
	muted = 0x96b4d3
	ink   = 0x071328
)

type UI struct {
	*Engine
	cn, en, brand *opentype.Font
	fonts         map[int]font.Face
	cache         map[string]*image.Alpha
}

func (u *UI) face(size int, english, vector bool) font.Face {
	if u.fonts == nil {
		u.fonts = make(map[int]font.Face)
		u.cache = make(map[string]*image.Alpha)
		var err error
		if u.cn, err = opentype.Parse(cjkFont); err != nil {
			panic(err)
		}
		if u.en, err = opentype.Parse(latinFont); err != nil {
			panic(err)
		}
	}
	if u.brand == nil {
		var err error
		u.brand, err = opentype.Parse(vectorFont)
		if err != nil {
			panic(err)
		}
	}
	key := size
	ft := u.cn
	if english {
		key = -size
		ft = u.en
	}
	if vector {
		key = 10000 + size
		ft = u.brand
	}
	if f := u.fonts[key]; f != nil {
		return f
	}
	f, err := opentype.NewFace(ft, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		panic(err)
	}
	u.fonts[key] = f
	return f
}
func (u *UI) mask(text string, size int) *image.Alpha {
	english := true
	for _, ch := range text {
		if ch > 127 {
			english = false
			break
		}
	}
	vector := size >= 18
	for _, r := range text {
		if !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune(" ./:+-星环環疾航©", r)) {
			vector = false
			break
		}
	}
	if strings.HasPrefix(text, "© MC1271") {
		vector = true
	}
	f := u.face(size, english, vector)
	key := fmt.Sprintf("%d,%s", size, text)
	if a := u.cache[key]; a != nil {
		return a
	}
	if !english && !vector {
		im := u.internationalMask(size, text)
		if len(u.cache) > 380 {
			clear(u.cache)
		}
		u.cache[key] = im
		return im
	}
	bounds, _ := font.BoundString(f, text)
	left, top := bounds.Min.X.Floor()-1, bounds.Min.Y.Floor()-1
	im := image.NewAlpha(image.Rect(0, 0, bounds.Max.X.Ceil()-left+1, bounds.Max.Y.Ceil()-top+1))
	d := font.Drawer{Dst: im, Src: image.NewUniform(color.White), Face: f, Dot: fixed.P(-left, -top)}
	d.DrawString(text)
	if len(u.cache) > 380 {
		clear(u.cache)
	}
	u.cache[key] = im
	return im
}

// 文本位置按可见字形中心线对齐。align 为 -1、0、1 时依次向左、居中、向右对齐。
func (u *UI) typeAt(x, y, size int, c, base uint32, text string, align int, slant float64) {
	if text == "" {
		return
	}
	a := u.mask(text, int(math.Round(float64(size)*u.s)))
	w, h := a.Rect.Dx(), a.Rect.Dy()
	x = int(math.Round(float64(x)*u.s)) - (align+1)*w/2
	y = int(math.Round(float64(y)*u.s)) - h/2
	for j := 0; j < h; j++ {
		yy := y + j
		if yy < 0 || yy >= u.h {
			continue
		}
		offset := x + int(float64(h/2-j)*slant)
		col := pack(mix(c, base, float64(j)/float64(h)))
		for i := max(0, -offset); i < min(w, u.w-offset); i++ {
			alpha := int(a.Pix[j*a.Stride+i])
			if alpha == 0 {
				continue
			}
			k := yy*u.w + offset + i
			u.px[k] = blend(u.px[k], col, alpha+1)
		}
	}
}
func (u *UI) text(x, y, size int, c uint32, t string)   { u.typeAt(x, y, size, c, c, t, -1, 0) }
func (u *UI) center(x, y, size int, c uint32, t string) { u.typeAt(x, y, size, c, c, t, 0, 0) }
func (u *UI) right(x, y, size int, c uint32, t string)  { u.typeAt(x, y, size, c, c, t, 1, 0) }
func (u *UI) span(y int, x0, x1 float64, c uint32, a int) {
	if y < 0 || y >= u.h {
		return
	}
	x0 = max(x0, 0)
	x1 = min(x1, float64(u.w))
	if x1 <= x0 {
		return
	}
	l, r := int(x0), int(x1)
	idx := y * u.w
	c = pack(c)
	if l == r {
		u.px[idx+l] = blend(u.px[idx+l], c, int((x1-x0)*float64(a)))
		return
	}
	u.px[idx+l] = blend(u.px[idx+l], c, int((1+float64(l)-x0)*float64(a)))
	if r < u.w {
		u.px[idx+r] = blend(u.px[idx+r], c, int((x1-float64(r))*float64(a)))
	}
	line := u.px[idx+l+1 : idx+r]
	if a >= 256 {
		for i := range line {
			line[i] = c
		}
	} else {
		for i, v := range line {
			line[i] = blend(v, c, a)
		}
	}
}
func (u *UI) box(x, y, w, h int, col uint32, alpha int) { u.tile(x, y, w, h, 0, col, alpha) }
func (u *UI) tile(x, y, w, h, cut int, col uint32, alpha int) {
	bot := int(float64(y+h)*u.s + .5)
	top := int(float64(y)*u.s + .5)
	x0, x1 := float64(x)*u.s, float64(x+w)*u.s
	row, stop := max(0, top), min(u.h, bot)
	corner := int(math.Ceil(float64(cut) * u.s))
	first, last := max(row, top+corner), min(stop, bot-corner)
	l, r := max(0, int(x0)), min(u.w, int(x1))
	if alpha > 0 && alpha < 256 && first < last && r > l && (last-first)*(r-l) >= 8192 && x0 == math.Trunc(x0) && x1 == math.Trunc(x1) {
		blendPanel(u.px[first*u.w+l:], u.w, last-first, r-l, col, alpha)
	} else {
		first = stop
	}
	for ; row < stop; row++ {
		if row == first {
			row = last - 1
			continue
		}
		u.span(row, x0+max(0, float64(cut)*u.s-float64(row-top)), x1-max(0, float64(cut)*u.s-float64(bot-1-row)), col, alpha)
	}
}
func (u *UI) line(x, y, X, Y, w float64, c uint32, alpha int) {
	x *= u.s
	y *= u.s
	X *= u.s
	Y *= u.s
	w *= u.s * .5
	if Y < y {
		x, X = X, x
		y, Y = Y, y
	}
	dx, dy := X-x, Y-y
	if dy < .01 {
		for j := int(math.Round(y - w)); j < int(math.Round(y+w)); j++ {
			u.span(j, min(x, X), max(x, X), c, alpha)
		}
		return
	}
	span := w * math.Hypot(dx, dy) / dy
	for j := max(0, int(y-w)); j <= min(u.h-1, int(Y+w)); j++ {
		fx := x + (float64(j)-y)*dx/dy
		u.span(j, max(fx-span, min(x, X)-w), min(fx+span, max(x, X)+w), c, alpha)
	}
}
func (u *UI) circle(x, y, r, thick float64, c uint32, alpha int) {
	x *= u.s
	y *= u.s
	r *= u.s
	ri := max(0, r-thick*u.s)
	for j := int(y - r); j <= int(y+r); j++ {
		z := sq(float64(j) + .5 - y)
		w := math.Sqrt(max(0, r*r-z))
		l := math.Sqrt(max(0, ri*ri-z))
		u.span(j, x-w, x-l, c, alpha)
		u.span(j, x+l, x+w, c, alpha)
	}
}
func (u *UI) chev(x, y int, c uint32) {
	u.line(float64(x-4), float64(y-7), float64(x+3), float64(y), 2.2, c, 256)
	u.line(float64(x+3), float64(y), float64(x-4), float64(y+7), 2.2, c, 256)
}
func (u *UI) darken() {
	for y := 0; y < u.h; y++ {
		line := u.px[y*u.w : (y+1)*u.w]
		for x, v := range line {
			line[x] = blend(v, pack(0x03091b), 188)
		}
	}
}
func (u *UI) logo(x, y int) {
	for i := 0; i < 3; i++ {
		a := float64(x + i*10)
		b := float64(y)
		u.line(a, b+10-float64(i*3), a+12, b-11+float64(i*3), 6, []uint32{white, cyan, 0x3991ff}[i], 256)
	}
	u.text(x+48, y, 18, white, "MC1271  STUDIO")
}
func (u *UI) icon(x, y, k int, c uint32) {
	X, Y := float64(x), float64(y)
	line := func(a, b, d, e float64) { u.line(X+a, Y+b, X+d, Y+e, 2, c, 256) }
	switch k {
	case 0:
		for j := -9; j <= 9; j++ {
			u.box(x-6, y+j, 2+int((9-math.Abs(float64(j)))*1.65), 1, c, 256)
		}
	case 1:
		line(-9, -7, -9, 7)
		line(9, -7, 9, 7)
		line(-9, -7, 0, -5)
		line(9, -7, 0, -5)
		line(0, -5, 0, 9)
		line(-9, 7, 0, 9)
		line(9, 7, 0, 9)
	case 2:
		for i, h := range []int{9, 16, 12} {
			u.box(x-9+i*7, y+8-h, 4, h, c, 256)
		}
	case 3:
		for i, q := range []int{-4, 5, -1} {
			b := float64(i*7 - 7)
			line(-9, b, 9, b)
			u.box(x+q-2, y+int(b)-2, 4, 5, c, 256)
		}
	case 4:
		u.circle(X, Y+1, 9, 2, c, 256)
		u.box(x-3, y-10, 6, 5, ink, 256)
		line(0, -10, 0, 0)
	}
}

type Button struct {
	x, y, w, h int
	label      string
}

func (b Button) hit(x, y int) bool { return x >= b.x && x < b.x+b.w && y >= b.y && y < b.y+b.h }
func (u *UI) fit(x, y, size, maxWidth int, c uint32, text string, align int) {
	if text == "" {
		return
	}
	for size > 10 {
		mask := u.mask(text, int(math.Round(float64(size)*u.s)))
		if mask.Rect.Dx() <= int(float64(maxWidth)*u.s) {
			break
		}
		size--
	}
	u.typeAt(x, y, size, c, c, text, align, 0)
}
func (u *UI) star(x, y, r int, c uint32) {
	a := float64(x)
	b := float64(y)
	for i := 0; i < 5; i++ {
		angle := float64(i)*2*pi/5 - pi/2
		u.line(a, b, a+cos(angle)*float64(r), b+sin(angle)*float64(r), float64(r)*.47, c, 256)
	}
	u.circle(a, b, float64(r)*.58, float64(r), c, 256)
}
func (u *UI) currency(g *Game, x, y int) {
	u.tile(x, y, 233, 41, 8, ink, 205)
	u.star(x+27, y+20, 10, amber)
	u.text(x+47, y+20, 18, white, fmt.Sprintf("%02d", g.stars()))
	u.box(x+94, y+10, 1, 21, muted, 113)
	u.fit(x+212, y+20, 18, 102, amber, fmt.Sprintf("%d G", g.CreditsG), 1)
}
func (g *Game) home() {
	u := &g.ui
	shadeLeft(u.px, u.w, u.h, int(720*u.s))
	u.logo(79, 56)
	u.currency(g, 775, 38)
	if g.Lang < 2 {
		left := []string{"星环", "星環"}[g.Lang]
		u.typeAt(75, 165, 105, 0x09112e, 0x09112e, left+"疾航", -1, .19)
		u.typeAt(76, 157, 105, white, 0xc5e8ff, left, -1, .19)
		u.typeAt(287, 157, 105, 0x82ffff, 0x03b2ff, "疾航", -1, .19)
		u.typeAt(83, 236, 21, cyan, cyan, "O R B I T   R U S H", -1, .14)
		u.line(352, 236, 470, 236, 2, cyan, 192)
	} else {
		u.typeAt(77, 137, 90, white, 0xbfdfff, "ORBIT", -1, .18)
		u.typeAt(77, 218, 90, 0x97ffff, 0x0fb7ff, "RUSH", -1, .18)
		for i := 0; i < 3; i++ {
			a := float64(375 + i*15)
			u.line(a, 248, a+20, 185, 8, cyan, 246-i*60)
		}
	}
	for i, b := range g.buttons() {
		hot := g.selected == i
		col := uint32(white)
		x, y, w, h := b.x, b.y, b.w, b.h
		if hot {
			u.tile(x-3, y-2, w+6, h+4, 11, cyan, 71)
			u.tile(x, y, w, h, 9, cyan, 256)
			col = ink
		} else if i != 8 {
			u.tile(x, y, w, h, 8, 0x739acf, 131)
			u.tile(x+1, y+1, w-2, h-2, 8, 0x061831, 222)
		} else {
			col = muted
		}
		switch {
		case i < 4:
			a, d := float64(x+30), float64(y+h/2)
			switch i {
			case 0:
				u.icon(x+30, y+h/2, 0, col)
			case 1:
				for j := 0; j < 32; j++ {
					f, h := float64(j)*pi/16, float64(j+1)*pi/16
					u.line(a+11*cos(f), d+6*sin(2*f), a+11*cos(h), d+6*sin(2*h), 1.9, col, 256)
				}
			case 2:
				for j := 0; j < 3; j++ {
					t := float64(j)*pi*2/3 - pi/2
					u.circle(a+9*cos(t), d+9*sin(t), 3.9, 2, col, 256)
					u.line(a, d, a+7*cos(t), d+7*sin(t), 1.7, col, 256)
				}
			case 3:
				u.line(a-11, d+6, a, d-8, 2.5, col, 256)
				u.line(a, d-8, a+11, d+6, 2.5, col, 256)
				u.line(a-7, d+6, a+7, d+6, 2, col, 256)
			}
			u.fit(x+62, y+h/2, 21, w-111, col, b.label, -1)
			if hot {
				u.chev(x+w-27, y+h/2, col)
				u.chev(x+w-35, y+h/2, col)
			}
		case i < 9:
			if i == 7 {
				u.star(x+22, y+h/2, 7, col)
			} else {
				u.icon(x+22, y+h/2, map[int]int{4: 2, 5: 1, 6: 3, 8: 4}[i], col)
			}
			u.fit(x+43, y+h/2, 16, w-51, col, b.label, -1)
		case i == 10:
			u.pilotIcon(x+25, y+20, 15, g.desk.user.Avatar)
			u.fit(x+50, y+20, 17, w-62, col, b.label, -1)
		case i == 11:
			u.icon(x+30, y+h/2, 2, col)
			u.fit(x+61, y+h/2, 21, w-102, col, b.label, -1)
			u.chev(x+w-26, y+h/2, col)
		default:
			u.circle(float64(x+23), float64(y+20), 10, 1.7, col, 256)
			u.line(float64(x+15), float64(y+20), float64(x+31), float64(y+20), 1.4, col, 256)
			u.line(float64(x+23), float64(y+11), float64(x+23), float64(y+29), 1.2, col, 256)
			u.center(x+w/2, y+20, 16, col, b.label)
			u.right(x+w-14, y+20, 13, col, "L")
		}
	}
	u.tile(878, 651, 340, 38, 7, ink, 143)
	u.fit(1199, 670, 15, 308, white, "F11   "+g.t("full")+"      M   "+g.t(map[bool]string{true: "unmute", false: "mute"}[g.Mute]), 1)
}
func (g *Game) commonButtons() {
	u := &g.ui
	for i, b := range g.buttons() {
		if g.scene == Choose && i < 3 {
			continue
		}
		c := uint32(white)
		if g.selected == i {
			u.tile(b.x, b.y, b.w, b.h, 9, cyan, 256)
			c = ink
		} else {
			u.tile(b.x, b.y, b.w, b.h, 9, 0x7399c7, 194)
			u.tile(b.x+1, b.y+1, b.w-2, b.h-2, 9, 0x0b1a33, 232)
		}
		s := strings.Split(b.label, "|")
		if len(s) == 2 {
			u.fit(b.x+20, b.y+b.h/2, 18, b.w/2-25, c, s[0], -1)
			u.fit(b.x+b.w-20, b.y+b.h/2, 18, b.w/2-17, c, s[1], 1)
		} else {
			u.fit(b.x+b.w/2, b.y+b.h/2, 19, b.w-35, c, b.label, 0)
		}
		if g.scene == Choose && (i == 3 || i == 4) || g.scene == Stats && i == 0 || g.scene == Hangar && i == 4 {
			u.chev(b.x+b.w-18, b.y+b.h/2, c)
		}
	}
}
func (g *Game) heading(en, cn string) {
	u := &g.ui
	u.center(640, 67, 18, cyan, en)
	u.typeAt(640, 113, 40, white, 0xc7e3ff, cn, 0, .08)
}
func (g *Game) routes() {
	name := "choose"
	if g.mode == Infinite {
		name = "infinite"
	}
	g.heading("SELECT   ROUTE", g.t(name))
	u := &g.ui
	for j, b := range g.buttons()[:3] {
		i := j + g.page*3
		p := g.Profile
		p.Level = i
		c := themes[i]
		x, y := b.x, b.y
		edge := uint32(0x304968)
		if j == g.selected {
			edge = c
		}
		u.tile(x, y, b.w, b.h, 14, edge, 256)
		u.tile(x+3, y+3, b.w-6, b.h-6, 13, 0x0c1b35, 256)
		sky := g.art.sky(i, u.h)
		ox, oy := int(float64(x+9)*u.s), int(float64(y+9)*u.s)
		w, h := int(318*u.s), int(131*u.s)
		pix := words(sky.Pix)
		for dy := 0; dy < h; dy++ {
			for dx := 0; dx < w; dx++ {
				u.px[(oy+dy)*u.w+dx+ox] = pix[dy*u.h*3/(4*h)*u.w+dx*u.w/w]
			}
		}
		u.tile(x+19, y+20, 52, 33, 6, ink, 220)
		u.center(x+45, y+36, 18, c, fmt.Sprintf("0%d", i+1))
		if g.Fragments&(1<<i) != 0 {
			u.tile(x+273, y+20, 40, 33, 5, ink, 225)
			u.star(x+293, y+37, 10, amber)
		}
		u.fit(x+24, y+172, 25, 213, white, b.label, -1)
		rec := p.stats()
		for k := 0; k < 3; k++ {
			t := uint32(0x324863)
			if rec.Medals > k {
				t = amber
			}
			u.star(x+253+23*k, y+172, 8, t)
		}
		text := fmt.Sprintf(g.t("goal"), p.target(), p.count())
		if g.mode == Infinite {
			text = g.t("survive")
		}
		u.fit(x+24, y+215, 17, 292, c, text, -1)
		u.fit(x+24, y+253, 16, 292, muted, g.t(fmt.Sprintf("area%d", i)), -1)
	}
	tip := "routeTip"
	if g.mode == Infinite {
		tip = "infiniteTip"
	}
	u.fit(640, 621, 17, 1000, muted, g.t(tip), 0)
}
func (g *Game) garage() {
	u := &g.ui
	shadeLeft(u.px, u.w, u.h, int(720*u.s))
	u.currency(g, 975, 38)
	u.text(73, 60, 19, cyan, "MC1271  /  HANGAR")
	i := g.peek
	p := g.Profile
	p.Plane = i
	u.fit(73, 112, 34, 355, white, g.t("hangar"), -1)
	u.right(463, 112, 19, amber, fmt.Sprintf("%02d / %02d", i+1, fleetCount))
	u.fit(270, 188, 26, 246, white, p.plane(i), 0)
	u.fit(73, 239, 17, 436, cyan, p.t(fmt.Sprintf("ability%d", i)), -1)
	text := fmt.Sprintf("MK %d", p.Rank[i]+1)
	if !p.has(i) {
		text = fmt.Sprintf(g.t("needs"), reqStars[i])
	}
	u.fit(73, 272, 17, 382, amber, text, -1)
	for j, s := range []string{"agility", "armor", "gun", "shield"} {
		x := 73 + 204*(j%2)
		y := 306 + 38*(j/2)
		u.fit(x, y, 15, 94, muted, g.t(s), -1)
		val := []string{fmt.Sprintf("%.0f%%", 100*p.handling()), fmt.Sprint(p.maxHP()), fmt.Sprintf("%.1f/s", 60/float64(p.cadence())), fmt.Sprintf("%.2f s", float64(p.shieldTicks())/60)}[j]
		u.right(x+178, y, 16, white, val)
	}
	u.fit(73, 644, 15, 488, muted, g.t("starRule"), -1)
	g.liveryPalette()
	u.fit(915, 643, 16, 588, white, g.t("tintTip"), 0)
}
func (g *Game) logs() {
	u := &g.ui
	g.heading("FLIGHT   LOG", g.t("log"))
	xs := []int{233, 430, 563, 714, 884, 1050}
	for i, k := range []string{"route", "runs", "wins", "rate", "best", "rating"} {
		u.fit(xs[i], 167, 16, 130, muted, g.t(k), 0)
	}
	for i, v := range g.Record[g.Difficulty] {
		y := 207 + i*48
		u.tile(124, y-20, 1032, 41, 6, 0x20385c, 180)
		rate := "—"
		if v.Runs > 0 {
			rate = fmt.Sprintf("%.1f%%", 100*float64(v.Wins)/float64(v.Runs))
		}
		for j, val := range []string{g.route(i), fmt.Sprint(v.Runs), fmt.Sprint(v.Wins), rate, fmt.Sprint(v.Best)} {
			u.fit(xs[j], y, 17, 173, white, val, 0)
		}
		for k := 0; k < 3; k++ {
			col := uint32(0x446077)
			if k < v.Medals {
				col = amber
			}
			u.star(1026+24*k, y, 8, col)
		}
	}
	v := g.InfiniteRecord[g.Difficulty]
	u.fit(640, 512, 19, 1040, cyan, fmt.Sprintf("%s    /    %s   %d       %d m      %s   %d", g.t("infinite"), g.t("best"), v.Best, v.Distance, g.t("hudRings"), v.Rings), 0)
	u.fit(640, 649, 16, 986, muted, g.t("rateTip"), 0)
}
func (g *Game) paintUI() {
	u := &g.ui
	u.Engine = &g.e
	switch g.scene {
	case Welcome, EmailPage, ProfilePage, PilotHub, WorldPage, SearchPage, LetterPage, ConflictPage, PlayersPage, LanguagePage, OrbitPage, ImportPage, ServicePage:
		g.drawDesk()
	case Home:
		g.home()
	case Flight:
		g.hud()
		if g.netRace != nil {
			g.drawStandings(false)
		}
	case Ending:
		g.subtitles()
	case Hangar:
		g.garage()
		g.commonButtons()
	default:
		u.darken()
		switch g.scene {
		case Choose:
			g.routes()
		case Network:
			g.lobby()
		case Settings:
			g.heading("PREFERENCES", g.t("settings"))
		case Guide:
			g.heading("FLIGHT   MANUAL", g.t("guide"))
			for i := 0; i < 7; i++ {
				y := 186 + i*54
				u.fit(155, y, 18, 223, cyan, g.t(fmt.Sprintf("manual%d", i)), -1)
				u.fit(408, y, 18, 737, white, g.t(fmt.Sprintf("help%d", i)), -1)
				u.box(155, y+27, 990, 1, muted, 56)
			}
		case Stats:
			g.logs()
		case Credits:
			g.heading("ORBIT  RUSH   /   1.2", g.t("credits"))
			u.tile(242, 157, 796, 367, 14, ink, 212)
			for i, v := range []string{"MC1271 STUDIO", "Mc1271", "OpenAI Codex", "Orbit 3D   /   Go + C++", "MC1271 Vector", "Noto Sans CJK   /   Space Grotesk", g.t("synth")} {
				y := 195 + 48*i
				u.fit(594, y, 18, 317, muted, g.t(fmt.Sprintf("cr%d", i)), 1)
				u.fit(652, y, 19, 363, white, v, -1)
			}
			u.box(622, 180, 2, 318, cyan, 110)
			u.center(640, 557, 18, cyan, g.t("thanks"))
		case Archive:
			g.heading("FLIGHT   ARCHIVE", g.t("archive"))
			u.center(640, 188, 20, amber, fmt.Sprintf("%s    %d / 6", g.t("shards"), bits.OnesCount8(g.Fragments&63)))
			for i := 0; i < 6; i++ {
				col := uint32(0x455877)
				if g.Fragments&(1<<i) != 0 {
					col = amber
				}
				u.star(540+i*40, 222, 8, col)
			}
		case Pause:
			u.center(640, 192, 16, cyan, "ORBIT   RUSH")
			u.center(640, 242, 40, white, g.t("paused"))
		case Result:
			if g.netRace != nil {
				g.drawStandings(true)
			} else {
				g.report()
			}
		}
		g.commonButtons()
	}
	// 主界面、飞行、结算和片尾共用同一枚版权标志，原始启动片头保留完整画面。
	u.tile(18, 687, 230, 25, 4, ink, 160)
	u.text(30, 699, 13, 0xb8ccdb, "© MC1271 STUDIO")
	u.right(236, 699, 12, muted, "v1.2.3")
	if a := g.clock - g.desk.pulseAt; g.desk.pulseAt > 0 && a < 20 {
		u.circle(float64(g.desk.pulseX), float64(g.desk.pulseY), 7+float64(a)*2.1, 2, cyan, 245-12*a)
	}
	if g.noticeTime > 0 || g.saveError {
		msg := g.notice
		if g.saveError {
			msg = g.t("saveError")
		}
		u.tile(272, 662, 736, 45, 7, ink, 248)
		u.fit(640, 684, 17, 711, amber, msg, 0)
	}
}
