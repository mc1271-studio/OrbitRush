package main

// 左侧渐变的宽度随内部渲染分辨率改变。先生成一行权重，再按连续行处理。
// RGB 使用同一 Q8 系数，A 的权重为零，输出 alpha 始终为 255。
func makeWeights(width int) []uint16 {
	w := make([]uint16, 4*width)
	for x := 0; x < width; x++ {
		t := 1 - float64(x)/float64(width)
		q := uint16(256 - int(248*t*t*(3-2*t)))
		w[x*4], w[x*4+1], w[x*4+2] = q, q, q
	}
	return w
}

var weights720, weights1080 = makeWeights(720), makeWeights(1080)

func shadeLeft(pixels []uint32, stride, height, width int) {
	if width < 1 || width > stride || height < 1 || height > len(pixels)/stride {
		return
	}
	var weights []uint16
	switch width {
	case 720:
		weights = weights720
	case 1080:
		weights = weights1080
	default:
		weights = makeWeights(width)
	}
	shadePixels(pixels, weights, stride, height, width)
}

func shadeRowsGo(pixels []uint32, weights []uint16, stride, height, width int) {
	for y := 0; y < height; y++ {
		row := pixels[y*stride : y*stride+width]
		for x, v := range row {
			row[x] = blend(v, 0xff210d04, 256-int(weights[x*4]))
		}
	}
}
func convertRowsGo(dst, src []uint32, stride, height, width int) {
	for y := 0; y < height; y++ {
		row := src[y*stride : y*stride+width]
		out := dst[y*width : y*width+width]
		for x, v := range row {
			d := (v ^ (v >> 16)) & 255
			out[x] = v ^ d ^ (d << 16)
		}
	}
}

// 只加速铺满整像素的中间行。抗锯齿边、圆角、非整数边界仍交给 UI.span。
// 与原始光栅器一致，stride 以 uint32 像素计。
func blendPanel(pixels []uint32, stride, height, width int, color uint32, alpha int) {
	if alpha < 0 || alpha > 256 || width < 1 || stride < width || height < 1 || width > len(pixels) || (height-1) > (len(pixels)-width)/stride {
		return
	}
	panelPixels(pixels, stride, height, width, pack(color), alpha)
}

func panelRowsGo(pixels []uint32, stride, height, width int, packed uint32, alpha int) {
	for y := 0; y < height; y++ {
		line := pixels[y*stride : y*stride+width]
		for x, v := range line {
			line[x] = blend(v, packed, alpha)
		}
	}
}
