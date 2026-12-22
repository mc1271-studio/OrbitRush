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
