//go:build !windows || !amd64 || purego

package main

func shadePixels(pixels []uint32, weights []uint16, stride, height, width int) {
	shadeRowsGo(pixels, weights, stride, height, width)
}
func convertPixels(dst, src []uint32, stride, height, width int) {
	convertRowsGo(dst, src, stride, height, width)
}
