// 离线天空着色器：用球面法线、光学辉光、分形噪声与投影环生成六套天空。
// 在项目根目录运行 go run ./buildtools/sky 即可重新烘焙。无需外部图片。
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"math/rand"
	"os"
	"runtime"
	"sync"
)

const W, H = 1920, 1080

type C struct{ r, g, b float64 }

func (a C) plus(b C) C             { return C{a.r + b.r, a.g + b.g, a.b + b.b} }
func (a C) mul(t float64) C        { return C{a.r * t, a.g * t, a.b * t} }
func (a C) mix(b C, t float64) C   { return a.mul(1 - sat(t)).plus(b.mul(sat(t))) }
func sat(t float64) float64        { return max(0, min(1, t)) }
func fall(t float64) float64       { return math.Exp(-math.Abs(t)) }
func clip(t float64) uint8         { return uint8(max(0, min(255, t))) }
func lerp(x, y, t float64) float64 { return x + (y-x)*t }
func smooth(t float64) float64     { return t * t * (3 - 2*t) }

var lut [512][512]float64

func noise(x, y float64) float64 {
	ix, iy := int(math.Floor(x)), int(math.Floor(y))
	u, v := smooth(x-float64(ix)), smooth(y-float64(iy))
	a, b := &lut[iy&511], &lut[(iy+1)&511]
	return lerp(lerp(a[ix&511], a[(ix+1)&511], u), lerp(b[ix&511], b[(ix+1)&511], u), v)
}
func fbm(x, y float64, n int) float64 {
	v, a := 0., .55
	for i := 0; i < n; i++ {
		v += noise(x, y) * a
		x, y = x*1.83+y*.97+7.6, y*1.83-x*.97+1.5
		a *= .5
	}
	return v
}

type Sky struct {
	zen, air, low, glow, water, ice, ice2, rim C
	sun, cx, cy, r, tilt                       float64
}

var skies = []Sky{
	{C{7, 13, 42}, C{34, 80, 140}, C{252, 155, 124}, C{255, 156, 79}, C{14, 36, 78}, C{14, 78, 153}, C{21, 159, 212}, C{105, 213, 255}, .582, .736, .255, .212, .32},
	{C{22, 6, 43}, C{117, 35, 88}, C{255, 131, 69}, C{255, 129, 31}, C{61, 13, 49}, C{120, 36, 75}, C{247, 98, 55}, C{255, 174, 76}, .46, .278, .234, .193, -.29},
	{C{3, 7, 31}, C{28, 27, 96}, C{163, 79, 189}, C{192, 81, 212}, C{20, 13, 60}, C{44, 36, 138}, C{132, 63, 191}, C{109, 241, 255}, .625, .685, .141, .27, .45},
	{C{4, 36, 78}, C{21, 127, 173}, C{177, 245, 255}, C{126, 223, 255}, C{6, 55, 90}, C{26, 103, 161}, C{124, 247, 248}, C{169, 245, 255}, .61, .355, .157, .228, .52},
	{C{23, 24, 57}, C{152, 73, 55}, C{255, 192, 83}, C{255, 158, 49}, C{33, 42, 61}, C{164, 60, 32}, C{250, 147, 66}, C{255, 189, 75}, .501, .626, .241, .132, .21},
	{C{6, 9, 36}, C{21, 49, 89}, C{43, 197, 168}, C{50, 221, 189}, C{8, 22, 51}, C{8, 71, 85}, C{32, 209, 189}, C{87, 250, 222}, .392, .664, .212, .16, -.28},
}

func init() {
	rng := rand.New(rand.NewSource(171))
	for i := range lut {
		for j := range lut[i] {
			lut[i][j] = rng.Float64()
		}
	}
}
func (s Sky) sample(idx int, x, y float64) C {
	ox, oy := (x-s.cx)*16/9, y-s.cy
	d := math.Hypot(ox, oy)
	hor := .515
	sx := (x - s.sun) * 16 / 9
	disk := math.Hypot(sx, y-hor+.037)
	k := sat(y / hor)
	c := s.zen.mix(s.air, math.Pow(k, .93)).mix(s.low, math.Pow(k, 3.4)*.94)
	// 银河
	neb := math.Abs(fbm(x*6+3, y*5, 7)*.52 - .26 + y - .34 + .2*x)
	t := math.Pow(max(0, fbm(x*8, y*6, 7)-.22), 2) * fall(neb*7)
	c = c.plus(s.rim.mul(t * .45)).plus(C{83, 35, 129}.mul(fall(neb*2.5) * (.18 + t)))
	// 行星球面条纹、明暗交界与大气
	edge := d / s.r
	c = c.plus(s.rim.mul(.27*fall((edge-1)*5) + .52*fall((edge-1)*86)))
	u := (ox*math.Cos(s.tilt) - oy*math.Sin(s.tilt)) / s.r
	v := (oy*math.Cos(s.tilt) + ox*math.Sin(s.tilt)) / s.r
	if edge < 1 {
		z := math.Sqrt(1 - edge*edge)
		l := sat(-.55*ox/s.r + .69*oy/s.r - .38*z + .32)
		q := v + .13*z + .055*fbm(u*6, v*8, 5)
		b := fbm(u*4, q*47, 6)
		b = .29*b + .21*fbm(u*4, q*11, 6) + .43*fbm(u*2, q*7, 4) + .07*math.Sin(q*93)
		band := s.ice.mix(s.ice2, b*1.7-.18).mix(C{240, 221, 225}, max(0, b-.53)*1.3)
		a := s.zen.mix(s.air, .17+.09*b).mix(band, .09+math.Pow(l, 1.2)*.86)
		a = a.plus(s.rim.mul(math.Pow(1-z, 3.1) * (.57 + .65*l))).plus(C{255, 226, 209}.mul(math.Pow(1-z, 12) * l))
		c = a.mix(c, .06+.48*math.Pow(k, 3))
	}
	// 椭圆投影的光环，背侧被球体遮住
	rr := math.Hypot(u, v*6.1)
	if idx != 4 && idx != 3 && (v >= 0 || edge >= 1) && rr > 1.15 && rr < 2.02 {
		w := sat((rr-1.15)*10) * sat((2.02-rr)*7)
		g := (.45 + .4*noise(rr*64, 3) + .14*math.Cos(rr*630)) * w
		if (rr > 1.52 && rr < 1.565) || (rr > 1.74 && rr < 1.8) || (rr > 1.865 && rr < 1.94) {
			g *= .11
		}
		for _, r := range []float64{1.27, 1.4, 1.51, 1.58, 1.73, 1.83, 1.975} {
			g += fall((rr-r)*220) * .55
		}
		c = c.mix(C{254, 213, 181}.mix(s.rim, sat((u+1)*.35)), g*(.68-.14*u))
	}
	if idx == 3 {
		// 冰镜裂谷的伴星位于主星远侧。反射光和碎冰裂纹由球面高度场决定。
		if edge < 1 {
			ice := fbm(ox*27, oy*27, 6)
			a := sat(.36 + ice + ox*3 + oy*2.8)
			c = c.mix(C{179, 239, 255}, .34*a*sat((ice-.42)*8))
			c = c.plus(C{63, 177, 190}.mul(a * fall((ice-.52)*50) * .41))
		}
		rx, ry := (x-.584)*16/9, y-.27
		h := math.Hypot(rx, ry) / .049
		if h < 1 {
			shade := sat(.47 + rx*16 + ry*8 - .42*math.Sqrt(1-h*h))
			c = c.mix(C{17, 73, 128}.mix(C{247, 255, 255}, shade), .83)
		}
		c = c.plus(s.rim.mul(fall((h-1)*20) * .32))
		// 斜向低温流星雨
		for i := 0; i < 6; i++ {
			x0 := .48 + .05*float64(i) + .13*noise(9, float64(i)*6)
			y0 := .042 + .153*noise(12, float64(i)*31)
			v := (y - y0 + (.32+.05*noise(25, float64(i)))*(x-x0))
			a := x - x0
			if a > 0 && a < .16 {
				c = c.plus(C{200, 249, 255}.mul(fall(v*1450) * fall(a*28)))
			}
			c = c.plus(C{201, 245, 255}.mul(fall(math.Hypot(1.6*a, y-y0) * 428)))
		}
	} else if idx == 4 {
		// 日蚀的金色日冕与弧形日珥
		a := math.Atan2(oy, ox)
		h := noise(ox/d*43, oy/d*43)
		f := fbm(ox/d*27, oy/d*27, 5)
		if edge < 1 {
			c = s.zen.mix(C{107, 44, 56}, .18+sat(.6+oy*4)*.5).plus(C{246, 147, 88}.mul(fall((edge-1)*18) * .24))
		} else {
			c = c.plus(s.glow.mul((.68 + .32*h) * fall((edge-1)*(2+f*3))))
			c = c.plus(C{239, 126, 17}.mul((f + .08) * fall((edge-1)*(10-9*h))))
		}
		c = c.plus(C{255, 221, 141}.mul(1.35*fall((edge-1)*75) + .84*fall((edge-1)*22)))
		c = c.plus(C{255, 228, 133}.mul(fall((edge-1)*9) * fall((a-2.23)*5) * 2.8))
	} else if idx == 5 {
		c = aurora(c, x, y)
	}
	// 落日，低空卷云
	c = c.plus(s.glow.mul(.83 * fall(disk*5))).plus(C{255, 229, 175}.mul(fall(disk * 22)))
	cl := fbm(x*9+2, 38*y, 6)
	t = sat((cl-.42)*4.3) * math.Pow(k, 2)
	c = c.mix(s.low.mix(s.air, .66).plus(s.glow.mul(fall(disk*6))), t*.51)
	c = c.plus(s.glow.mul(sat(1-math.Abs(cl-.47)*12) * math.Pow(k, 2.7) * .37))
	if disk < .023 {
		c = C{255, 255, 241}
	}
	c = c.plus(C{255, 220, 177}.mul(fall((y-hor+.037)*240) * fall(sx*4)))
	// 远峰与海面
	for j := 0; j < 4; j++ {
		f := float64(j)
		m := .5 + .007*f - (.02+.07*sat(math.Abs(sx)*1.8))*(.95-.16*f)*fbm(16*x+f*9.3, 9*f, 7)
		if y > m {
			c = s.water.mix(s.low, .61-f*.154).plus(s.glow.mul(fall(sx*6) * (.56 - .095*f)))
		}
	}
	if y > hor {
		q := y - hor
		w := noise(x*330/(.5+3*q), y*1225) + noise(x*27/(.3+q), y*340)
		c = s.water.mix(s.air, .46*fall(q*9)).plus(s.low.mul((w*.4 + .2) * fall(q*14)))
		c = c.plus(s.glow.mul(fall(sx*5) * fall(q*7) * (.05 + w*.6))).plus(C{255, 203, 146}.mul(sat(w*1.22-.48) * fall(sx*18/(.45+q*4)) * fall(q*7) * 1.7))
		c = c.mul(.64 + .27*w)
		if idx == 5 {
			c = aurora(c, x, .49-q*.74+.018*(w-1)).mix(c, .65)
		} else if idx == 3 {
			c = c.mix(C{10, 67, 124}, sat(q*1.85)*.7)
			// 透视下的霜花
			n := fbm(x*8/(q+.05), 4/(q+.05), 5)
			c = c.plus(C{79, 202, 255}.mul((.10 + fall((n-.48)*66)*.36) * sat(q*4)))
		}
	}
	return c
}

// 高空极光以竖向条纹调制两条互相错位的弧线，底缘明亮，上缘渐散。
func aurora(c C, x, y float64) C {
	for j := 0; j < 2; j++ {
		k := float64(j)
		xf := x + .5*y*(x-.45)*(.6+.7*k) + k*.24
		edge := .24 + .081*math.Sin(xf*8.5-2.2) + .12*math.Sin(xf*13.7+1.35) + .043*math.Sin(xf*21.4) + .01*math.Cos(xf*88)
		dy := edge - y
		beam := .34 + .47*noise(163*xf+1, 3) + .24*noise(520*xf, 3)
		if dy < 0 {
			beam *= fall(dy * 95)
		}
		strength := beam * fall(dy*11) * (.42 + .76*noise(xf*31, 5))
		cold := C{38, 243, 162}.mix(C{115, 71, 247}, sat(dy*8.5))
		c = c.plus(cold.mul(strength * (.93 - .44*k)))
		c = c.plus(C{80, 253, 217}.mul(.21 * fall(dy*38)))
	}
	return c
}

func bake(idx int, s Sky) {
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	var wg sync.WaitGroup
	n := runtime.GOMAXPROCS(0)
	for p := 0; p < n; p++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for y := p; y < H; y += n {
				for x := 0; x < W; x++ {
					a := s.sample(idx, float64(x)/W, float64(y)/H)
					v := (lut[x&511][y&511] - .5) * 2
					img.SetRGBA(x, y, color.RGBA{clip(a.r + v), clip(a.g + v), clip(a.b + v), 255})
				}
			}
		}()
	}
	wg.Wait()
	rng := rand.New(rand.NewSource(int64(idx + 12)))
	for i := 0; i < 3100; i++ {
		x, y := rng.Intn(W), rng.Intn(H*44/100)
		if math.Hypot((float64(x)/W-s.cx)*16/9, float64(y)/H-s.cy) < s.r {
			continue
		}
		val := rng.Float64()
		size := .36 + math.Pow(val, 8)*.72
		bright := (.32 + val) * (.8 - float64(y)/H*2)
		if i%111 == 0 {
			size = 1.55
			bright *= 1.7
		}
		for v := -10; v <= 10; v++ {
			for u := -10; u <= 10; u++ {
				r := math.Sqrt(float64(u*u+v*v)) / size
				f := bright * (fall(r*r*.85) + .21*fall(.62*r))
				if size > 1.3 && (u == 0 || v == 0) {
					f += bright * .65 * fall(r*.4)
				}
				b := img.RGBAAt(x+u, y+v)
				img.SetRGBA(x+u, y+v, color.RGBA{clip(float64(b.R) + 220*f), clip(float64(b.G) + 237*f), clip(float64(b.B) + 255*f), 255})
			}
		}
	}
	file, err := os.Create(fmt.Sprintf("assets/sky%d.jpg", idx))
	if err != nil {
		panic(err)
	}
	if err = jpeg.Encode(file, img, &jpeg.Options{Quality: 97}); err != nil {
		panic(err)
	}
	file.Close()
}
func main() {
	for i, s := range skies {
		if len(os.Args) == 1 || os.Args[1] == fmt.Sprint(i) {
			bake(i, s)
		}
	}
}
