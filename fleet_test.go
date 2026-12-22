package main

import "testing"

// 所有涂装保留同一机体轮廓，同一组喷口对齐引擎粒子的挂点。
func TestFleetGeometry(t *testing.T) {
	for i := 0; i < 6; i++ {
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
