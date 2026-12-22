package main

import (
	"fmt"
	"slices"
	"testing"
	"unsafe"
)

// 即便宽度不是 4 的倍数，或一行后面有额外像素，也不能越过可见范围。
func TestPixelKernels(t *testing.T) {
	for _, dims := range [][3]int{{1, 1, 0}, {3, 9, 2}, {5, 8, 1}, {17, 5, 3}, {910, 512, 0}, {1280, 720, 0}, {1920, 1080, 0}} {
		w, h := dims[0], dims[1]
		stride := w + dims[2]
		data := make([]uint32, stride*h+2)
		for i := range data {
			data[i] = 0x956bef32 + uint32(i)*0x9e3779b1
		}
		out := make([]uint32, w*h+2)
		want := slices.Clone(out)
		convertRowsGo(want[1:], data[1:], stride, h, w)
		convertPixels(out[1:], data[1:], stride, h, w)
		if !slices.Equal(want, out) {
			t.Fatalf("BGRA mismatch %v", dims)
		}
		want = slices.Clone(data)
		width := min(w, h)
		shadeRowsGo(want[1:], makeWeights(width), stride, h, width)
		shadeLeft(data[1:], stride, h, width)
		if !slices.Equal(want, data) {
			t.Fatalf("shade mismatch %v", dims)
		}
	}
}
func BenchmarkPixels(b *testing.B) {
	for _, h := range []int{720, 1080} {
		w := h * 16 / 9
		src := make([]uint32, w*h)
		dst := make([]uint32, w*h)
		for i := range src {
			src[i] = 0xff004400 + uint32(i)
		}
		b.Run(fmt.Sprintf("%dp/PreviousShade", h), func(b *testing.B) {
			for range b.N {
				for x := 0; x < h; x++ {
					t := 1 - float64(x)/float64(h)
					alpha := int(248 * t * t * (3 - 2*t))
					for y := 0; y < h; y++ {
						k := y*w + x
						src[k] = blend(src[k], 0xff210d04, alpha)
					}
				}
			}
		})
		b.Run(fmt.Sprintf("%dp/Shade", h), func(b *testing.B) {
			for range b.N {
				shadeLeft(src, w, h, h)
			}
		})
		b.Run(fmt.Sprintf("%dp/PreviousConvert", h), func(b *testing.B) {
			for range b.N {
				for y := 0; y < h; y++ {
					row := unsafe.Slice((*uint64)(unsafe.Pointer(&src[y*w])), w/2)
					line := unsafe.Slice((*uint64)(unsafe.Pointer(&dst[y*w])), w/2)
					for x, p := range row {
						d := (p ^ (p >> 16)) & 0x000000ff000000ff
						line[x] = p ^ d ^ (d << 16)
					}
				}
			}
		})
		b.Run(fmt.Sprintf("%dp/Convert", h), func(b *testing.B) {
			for range b.N {
				convertPixels(dst, src, w, h, w)
			}
		})
	}
}

func TestPanelPixels(t *testing.T) {
	for _, size := range [][3]int{{1, 1, 0}, {3, 8, 3}, {9, 134, 11}, {200, 84, 1}, {1280, 720, 0}, {1920, 1080, 0}} {
		w, h := size[0], size[1]
		stride := w + size[2]
		source := make([]uint32, stride*h+3)
		for i := range source {
			source[i] = uint32(i) * 0x9e3779b9
		}
		for _, alpha := range []int{0, 1, 7, 121, 182, 255, 256} {
			c := uint32(alpha) * 0x18de6f
			got, want := slices.Clone(source), slices.Clone(source)
			blendPanel(got[1:], stride, h, w, c, alpha)
			panelRowsGo(want[1:], stride, h, w, pack(c), alpha)
			if !slices.Equal(got, want) {
				t.Fatalf("panel width %d height %d stride %d alpha %d", w, h, stride, alpha)
			}
		}
	}
}

func TestPanelAntialias(t *testing.T) {
	for _, s := range []float64{1, 1.5} {
		w, h := int(470*s), int(320*s)
		e := Engine{s: s, w: w, h: h}
		u := UI{Engine: &e}
		e.px = make([]uint32, w*h)
		for i := range e.px {
			e.px[i] = uint32(i)*0x6d2b79f5 | 0xff000000
		}
		for _, b := range [][5]int{{-30, 18, 580, 92, 13}, {0, 0, 470, 320, 0}, {40, 25, 320, 180, 9}, {27, 11, 260, 99, 6}, {18, -73, 280, 300, 40}, {320, 60, 500, 300, 9}} {
			x, y, width, height, cut := b[0], b[1], b[2], b[3], b[4]
			before := slices.Clone(e.px)
			u.tile(x, y, width, height, cut, 0x89ba4a, 173)
			got := e.px
			e.px = before
			top, bot := int(float64(y)*s+.5), int(float64(y+height)*s+.5)
			for j := max(0, top); j < min(h, bot); j++ {
				u.span(j, float64(x)*s+max(0, float64(cut)*s-float64(j-top)), float64(x+width)*s-max(0, float64(cut)*s-float64(bot-1-j)), 0x89ba4a, 173)
			}
			if !slices.Equal(got, e.px) {
				t.Fatalf("panel clipping, %v @%f", b, s)
			}
		}
	}
}
