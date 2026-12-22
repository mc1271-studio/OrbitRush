package main

import (
	"encoding/json"
	"math"
	"testing"
)

// 所有涂装保留同一机体轮廓，同一组喷口对齐引擎粒子的挂点。
func TestFleetGeometry(t *testing.T) {
	for i := 0; i < fleetCount; i++ {
		m := fleetModel(i, 0x123456)
		painted := fleetModel(i, 0x874321)
		if len(m) == 0 || len(m) != len(painted) {
			t.Fatalf("jet %d: geometry missing", i)
		}
		changed, left, right := false, false, false
		for j, f := range m {
			p := painted[j]
			if f.a != p.a || f.b != p.b || f.c != p.c {
				t.Fatalf("jet %d: geometry changed with paint", i)
			}
			if f.col != p.col {
				changed = true
			}
			for _, v := range []V{f.a, f.b, f.c} {
				if !(v.X >= -4 && v.X <= 4 && v.Y >= -2 && v.Y <= 2 && v.Z >= -3 && v.Z <= 4.5) {
					t.Fatalf("jet %d: invalid vertex %+v", i, v)
				}
				if v == (V{-1, 0, -2.522}) {
					left = true
				}
				if v == (V{1, 0, -2.522}) {
					right = true
				}
			}
		}
		if !changed || !left || !right {
			t.Fatalf("jet %d: paint=%v, engine anchors=%v/%v", i, changed, left, right)
		}
	}
}

// 真正的 3D 条纹将每片装甲沿分界线切开。切割前后的总表面积必须一致。
func TestLiverySurface(t *testing.T) {
	area := func(m Mesh) float64 {
		s := 0.
		for _, f := range m {
			n := f.b.sub(f.a).cross(f.c.sub(f.a))
			s += math.Sqrt(n.dot(n)) * .5
		}
		return s
	}
	for i := 0; i < fleetCount; i++ {
		want := area(dressedModel(i, 0))
		hashes := map[uint64]bool{}
		for j := 0; j < paintCount; j++ {
			m := dressedModel(i, j)
			got := area(m)
			if !(math.Abs(got-want) < 1e-7) {
				t.Fatalf("jet %d paint %d: area %f != %f", i, j, got, want)
			}
			var h uint64
			for _, f := range m {
				h = h*1099511628211 + uint64(f.col)
			}
			if hashes[h] {
				t.Fatalf("duplicate livery jet %d paint %d", i, j)
			}
			hashes[h] = true
		}
	}
}
func TestFleetStoreAndLegacy(t *testing.T) {
	g := Game{}
	if !decodeProfile([]byte(`{"Format":2,"Unlocked":[true,false,false,false,false,true],"Colors":[true,true,true,false,false,true],"Plane":5,"Paint":5,"Rank":[0,0,0,0,0,2],"CreditsG":7000}`), &g.Profile) || g.Paint != 5 || g.Plane != 5 || g.Rank[5] != 2 || g.hasPaint(17) || g.has(9) {
		t.Fatal("legacy profile")
	}
	for i := range g.Record[0] {
		g.Record[0][i].Medals = 3
	}
	g.enter(Hangar)
	g.peek = 0
	g.act(0, 1)
	if g.peek != fleetCount-1 {
		t.Fatal("reverse wrap")
	}
	for i := 6; i < fleetCount; i++ {
		g.peek = i
		g.shop(0)
		if g.Plane != i || !g.has(i) {
			t.Fatalf("jet purchase %d", i)
		}
		g.shop(1)
		if g.Rank[i] != 1 {
			t.Fatalf("jet upgrade %d", i)
		}
	}
	for j := 6; j < paintCount; j++ {
		b := paintSwatch(j)
		before := g.CreditsG
		g.menuInput(Input{X: b.x + 4, Y: b.y + 7, Click: true})
		if g.tint != j || g.CreditsG != before {
			t.Fatalf("preview %d", j)
		}
		g.shop(2)
		if g.Paint != j || g.CreditsG != before-60 {
			t.Fatalf("purchase %d", j)
		}
	}
	data, _ := json.Marshal(g.Profile)
	var p Profile
	if !decodeProfile(data, &p) || p != g.Profile {
		t.Fatal("new profile round trip")
	}
}
