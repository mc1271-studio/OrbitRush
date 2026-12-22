package main

import (
	_ "embed"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"image"
	"image/color"
	"strings"
)

//go:embed assets/World.ttf
var worldFont []byte

//go:embed assets/tamil.tsv
var tamilClusters string

var worldTypeface = func() *opentype.Font {
	f, err := opentype.Parse(worldFont)
	if err != nil {
		panic(err)
	}
	return f
}()
var tamilForms = func() map[string]rune {
	result := make(map[string]rune)
	for _, line := range strings.Split(strings.TrimSpace(tamilClusters), "\n") {
		pair := strings.Split(line, "\t")
		result[pair[0]] = []rune(pair[1])[0]
	}
	return result
}()

// Shape complete Tamil syllables before drawing. The private-use codes live
// only in the glyph cache. Saved, transmitted and translated text stays UTF-8.
func shapeTamil(text string) string {
	if !strings.ContainsFunc(text, func(r rune) bool { return r >= 0xb80 && r < 0xc00 }) {
		return text
	}
	var out strings.Builder
	chars := []rune(text)
	for len(chars) != 0 {
		r := chars[0]
		n := 1
		if r >= 0xb80 && r < 0xc00 {
			for length := min(5, len(chars)); length >= 2; length-- {
				if g, ok := tamilForms[string(chars[:length])]; ok {
					r = g
					n = length
					break
				}
			}
		}
		out.WriteRune(r)
		chars = chars[n:]
	}
	return out.String()
}

func (u *UI) worldFace(size int) font.Face {
	key := 20000 + size
	if f := u.fonts[key]; f != nil {
		return f
	}
	f, err := opentype.NewFace(worldTypeface, &opentype.FaceOptions{Size: float64(size), DPI: 72})
	if err != nil {
		panic(err)
	}
	u.fonts[key] = f
	return f
}

// Mixed international pilot names may use multiple scripts on one line.
func (u *UI) internationalMask(size int, text string) *image.Alpha {
	text = shapeTamil(text)
	east := u.face(size, false, false)
	world := u.worldFace(size)
	type run struct {
		start fixed.Int26_6
		face  font.Face
		text  string
	}
	var runs []run
	var bounds fixed.Rectangle26_6
	var cursor fixed.Int26_6
	var current font.Face
	last := 0
	flush := func(end int) {
		if last == end {
			return
		}
		part := text[last:end]
		runs = append(runs, run{cursor, current, part})
		b, w := font.BoundString(current, part)
		bounds = bounds.Union(b.Add(fixed.Point26_6{X: cursor}))
		cursor += w
		last = end
	}
	for i, r := range text {
		face := world
		if r >= 0x2e00 && (r < 0xe000 || r > 0xf8ff) {
			face = east
		}
		if _, ok := face.GlyphAdvance(r); !ok {
			face = east
		}
		if face != current {
			flush(i)
			current = face
		}
	}
	flush(len(text))
	left, top := bounds.Min.X.Floor()-1, bounds.Min.Y.Floor()-1
	im := image.NewAlpha(image.Rect(0, 0, bounds.Max.X.Ceil()-left+1, bounds.Max.Y.Ceil()-top+1))
	d := font.Drawer{Dst: im, Src: image.NewUniform(color.White)}
	for _, r := range runs {
		d.Face = r.face
		d.Dot = fixed.P(-left, -top)
		d.Dot.X += r.start
		d.DrawString(r.text)
	}
	return im
}
