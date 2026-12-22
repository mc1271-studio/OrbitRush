package main

import "math"

// 在最后一条航线的终点前遭遇旗舰。可以击落它拿奖励，也可以躲过弹幕。
type Flagship struct {
	Pos                 V
	HP, MaxHP, Age, Hit int
	Start               float64
	Down                bool
}

func (b *Flagship) active() bool { return b.Age > 0 && !b.Down }
func (r *Run) bossStep() {
	b := &r.Boss
	if b.MaxHP == 0 || r.Distance < b.Start || b.Down {
		return
	}
	b.Age++
	b.Hit = max(0, b.Hit-1)
	if b.Age == 1 {
		r.say(tr(r.Lang, "warning"))
		soundEffect("level")
		r.Energy = 100
	}
	t := float64(b.Age) / 60
	b.Pos = V{6 * sin(1.42*t), 3.8 * sin(2.09*t+.3), r.Distance + 30 + 67*math.Exp(-1.76*t)}
	if b.Age%101 == 81 {
		// 锁定齐射瞬间的坐标，离开原位即可闪避。
		for j := -1; j <= 1; j++ {
			s := float64(j)
			aim := r.Player.add(V{s * 4, s * 2.27 * cos(t*2), 0})
			pos := b.Pos.add(V{s * 4, 0, -1.6})
			r.Objects = append(r.Objects, Object{Kind: Pulse, Pos: pos, Target: aim, Size: 1.02})
		}
		soundEffect("boost")
	}
}
func (r *Run) bossHit() (V, bool) {
	b := &r.Boss
	if !b.active() {
		return V{}, false
	}
	d := b.Pos.sub(r.Player)
	if sq(d.X)+sq(d.Y) > sq(4.45) {
		return V{}, false
	}
	b.HP--
	b.Hit = 4
	aim := b.Pos.add(V{0, 0, -2.1})
	r.burst(aim, 0xffbd5c, 6)
	if b.HP <= 0 {
		b.Down = true
		r.Score += 3500
		r.Kills++
		r.say(tr(r.Lang, "bossDown"))
		r.burst(aim, 0xff4227, 110)
		r.burst(aim, 0xffcb55, 65)
		r.Invul = 152
		for i := range r.Objects {
			if r.Objects[i].Kind == Pulse {
				r.Objects[i].Dead = true
			}
		}
		soundEffect("explode")
	}
	return aim, true
}
func flagshipMesh() Mesh {
	var m Mesh
	m.loft(0, []rib{{-2.9, 0, 0, 0}, {-2.83, 0, .87, .87}, {-2.73, 0, 1.27, 1.27}, {-2.3, 0, 1.63, 1.63}, {-.7, 0, 2.65, 2.19}, {2.2, 0, 2.4, 2.09}, {4.2, 0, 0, 0}}, 12, emit+0xffeff7, emit+0xff2745, dark, 0x970e3a, 0x243651, 0x44193e)
	for _, s := range []float64{-1, 1} {
		p := func(x, y, z float64) V { return V{x * s, y, z} }
		m.panel([]V{p(1, .55, -.57), p(7, 2.6, -1.87), p(5.4, 1.94, 2), p(1, .28, 2.8)}, 1.15, 0xd92654, 0x39193e)
		m.panel([]V{p(1, -.53, -.55), p(6.85, -1, -1.77), p(5.45, -.67, 2.6), p(1, -.62, 2.74)}, .95, 0x612047, 0x1d1530)
		m.loft(s*4.41, []rib{{-2.88, 0, 0, 0}, {-2.82, 0, .41, .41}, {-2.6, 0, .68, .68}, {-2, 0, .91, .91}, {1.1, 0, 1.24, 1.24}, {3.3, 0, .1, .1}}, 8, hot, emit+0xff3348, steel, 0x6f153b, 0x14122e)
		m.panel([]V{p(5.5, 1.94, 1.3), p(7.9, 2.82, -3.91), p(6.6, 2.1, -1.4)}, .42, 0xf32748, 0x99153e)
		m.box(p(6.25, 1.9, -1.93), V{1.15, .19, .24}, emit+0xff6434)
		m.box(p(6.18, -1.43, -1.94), V{1.3, .17, .24}, emit+0xff264e)
		m.panel([]V{p(1.25, 1.87, 1.45), p(2.36, 3.86, -.4), p(1.69, 1.25, -1.48)}, .3, 0x742454, dark)
	}
	return m
}
func (g *Game) drawBoss() {
	b := &g.run.Boss
	if !b.active() {
		return
	}
	e := &g.e
	t := float64(b.Age) / 60
	p := pose(b.Pos, .07*sin(t), .054*cos(t), .14*cos(t*1.42))
	e.mesh(g.art.boss, p, 1)
	e.glow(p.world(V{0, 0, -3}), 6, 1.45+float64(b.Hit)*.46, .72, 0xff2540)
	e.glow(p.world(V{0, 0, -3}), 7, 1.1, .09, 0xff3531)
	for _, s := range []float64{-1, 1} {
		q := p.world(V{s * 4.4, 0, -2.92})
		e.glow(q, 3, 1.25, .7, 0xff441e)
	}
}
