// 从项目根目录执行 go run ./buildtools/icon 可重绘图标的所有原始尺寸。
// 坐标以 256×256 为基准，分别超采样以保持任务栏小图标清晰。
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

type rgb struct{ r, g, b float64 }

func c(hex int) rgb           { return rgb{float64(hex >> 16), float64(hex >> 8 & 255), float64(hex & 255)} }
func clamp(x float64) float64 { return min(1, max(0, x)) }
func (s rgb) blend(t rgb, k float64) rgb {
	k = clamp(k)
	return rgb{s.r*(1-k) + t.r*k, s.g*(1-k) + t.g*k, s.b*(1-k) + t.b*k}
}
func (s rgb) light(t rgb, k float64) rgb {
	return rgb{min(255, s.r+t.r*k), min(255, s.g+t.g*k), min(255, s.b+t.b*k)}
}
func glow(x, y, rad float64) float64 { return math.Exp(-(x*x + y*y) / (rad * rad)) }
func poly(x, y float64, p ...float64) bool {
	in := false
	for i, j := 0, len(p)-2; i < len(p); j, i = i, i+2 {
		ax, ay, bx, by := p[i], p[i+1], p[j], p[j+1]
		if (ay > y) != (by > y) && x < (bx-ax)*(y-ay)/(by-ay)+ax {
			in = !in
		}
	}
	return in
}
func sample(x, y, detail float64) (rgb, bool) {
	// 圆角矩形、边缘高光与深蓝夜空。
	px, py := x-128, y-128
	dx, dy := math.Abs(px)-73, math.Abs(py)-73
	edge := 53 - (math.Hypot(max(0, dx), max(0, dy)) + min(0, max(dx, dy)))
	if edge < 0 {
		return rgb{}, false
	}
	col := c(0x11275a).blend(c(0x030a23), y/250)
	col = col.light(c(0x0d3996), glow(x-214, y-209, 97)).light(c(0x0a3488), glow(x-48, y-68, 80))
	if edge < 2 {
		col = col.blend(c(0x75cfff), 0.48*(1-y/280))
	}
	for _, dot := range [][3]float64{{35, 99, 1.4}, {107, 39, 1.8}, {199, 62, 1.7}, {167, 221, 1.6}, {210, 174, 1.5}, {45, 220, 1}, {94, 77, 1}, {31, 64, 1}} {
		if math.Hypot(x-dot[0], y-dot[1]) < dot[2] {
			col = c(0xbddfff)
		}
	}

	// 倾斜的星环。
	ex, ey := px*.927-(py-6)*.375, px*.375+(py-6)*.927
	orbit := math.Hypot(ex/116, ey/54) - 1
	col = col.light(c(0x086fc0), .7*glow(orbit, 0, .19))
	width := .052 + detail*.035
	if math.Abs(orbit) < width {
		col = c(0x225ae7).blend(c(0x25ffff), .55+ex/185)
	}

	// 飞船以局部的中轴左右对称，驾驶舱和两侧尾焰分别着色。
	u, v := px*.916+(py+4)*.402, (py+4)*.916-px*.402
	m := math.Abs(u)
	col = col.light(c(0x008cfd), glow(m-15, v-54, 24))
	if poly(m, v, 7, 42, 24, 42, 13, 123) {
		col = c(0x45edff).blend(c(0x184ddd), (v-65)/54)
	}
	if poly(m, v, 11, 42, 22, 42, 14, 94) {
		col = c(0xfffdde).blend(c(0x5afaff), (v-45)/51)
	}
	if poly(m, v, 0, -108, 17, -42, 24, -25, 79, 39, 82, 56, 28, 33, 23, 53, 7, 53, 0, 39) {
		col = c(0xfeffff).blend(c(0xc3e3ff), (v+48)/149)
		if poly(m, v, 22, -29, 75, 32, 82, 56, 21, 30) {
			col = c(0x9dcdfa).blend(c(0xe9faff), (m-20)/57)
		}
		if poly(m, v, 0, -108, 24, -25, 30, 36, 0, 7) {
			col = c(0xffffff).blend(c(0xabcdf9), u/23)
		}
		if poly(m, v, 0, -107, 14, -36, 4, -8, 0, 12) {
			col = c(0xffffff)
		}
		if poly(m, v, 21, -5, 80, 46, 81, 53, 19, 25) {
			col = c(0x2659b4).blend(c(0x9ecaff), m/83)
		}
		if poly(m, v, 27, 0, 43, 15, 44, 22, 29, 11) {
			col = c(0xffaf27)
		}
		if poly(m, v, 0, -59, 9, -23, 6, -7, 0, -3) {
			col = c(0x0b205a).blend(c(0x1b92df), -v/60)
		}
		if poly(m, v, 0, -54, 4, -25, 0, -15) {
			col = c(0x5ceaff)
		}
		if poly(m, v, 0, -7, 12, 39, 0, 35) {
			col = c(0x4f87e5)
		}
		if poly(m, v, 4, 38, 27, 34, 24, 53, 7, 53) {
			col = c(0x103a8a)
		}
		if poly(m, v, 7, 43, 24, 41, 21, 49, 9, 49) {
			col = c(0xffffdf)
		}
	}
	// 四角导航星。
	sx, sy := x-64, y-55
	col = col.light(c(0xff9b14), .59*glow(sx, sy, 20))
	if math.Pow(math.Abs(sx)/(23+detail*4), .63)+math.Pow(math.Abs(sy)/(28+detail*3), .63) < 1 {
		col = c(0xffa51e).blend(c(0xfff49c), .62-sy/32)
	}
	return col, true
}

func render(size int) error {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	samples := max(4, 512/size)
	scale := 256 / float64(samples*size)
	detail := clamp(float64(64-size) / 48)
	for y := range size {
		for x := range size {
			var sum rgb
			var n float64
			for dy := range samples {
				for dx := range samples {
					col, visible := sample((float64(x*samples+dx)+.5)*scale, (float64(y*samples+dy)+.5)*scale, detail)
					if !visible {
						continue
					}
					sum.r += col.r
					sum.g += col.g
					sum.b += col.b
					n++
				}
			}
			if n != 0 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(sum.r/n + .5), uint8(sum.g/n + .5), uint8(sum.b/n + .5), uint8(255*n/float64(samples*samples) + .5)})
			}
		}
	}
	file := fmt.Sprintf("winres/icon%d.png", size)
	if size == 256 {
		file = "winres/icon.png"
	}
	out, err := os.Create(file)
	if err != nil {
		return err
	}
	if err = png.Encode(out, img); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
func main() {
	for _, size := range []int{256, 64, 48, 32, 24, 16} {
		if err := render(size); err != nil {
			panic(err)
		}
	}
}
