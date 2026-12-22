package main

// 十种机型使用同一组挂点。推进器位于 (±1, 0, -2.52)，
// 导航灯位于 (±3.3, 0.12, -2.44)，武器发射点位于 (±1.8, 0, 1)。
// 机库载入时生成一次网格，飞行时只需更新姿态。
func fleetModel(i int, paint uint32) Mesh {
	var body, wing Mesh
	switch i {
	case 1:
		swiftHull(&body, &wing, paint)
	case 2:
		bastionHull(&body, &wing, paint)
	case 3:
		cometHull(&body, &wing, paint)
	case 4:
		mirageHull(&body, &wing, paint)
	case 5:
		heliosHull(&body, &wing, paint)
	case 6:
		rippleHull(&body, &wing, paint)
	case 7:
		tortoiseHull(&body, &wing, paint)
	case 8:
		thunderHull(&body, &wing, paint)
	case 9:
		starwhaleHull(&body, &wing, paint)
	default:
		return fighter(paint)
	}
	// 右舷建模，左舷镜像并反转三角形绕序。
	mirror := func(v V) V { return V{-v.X, v.Y, v.Z} }
	m := make(Mesh, 0, len(body)+len(wing)*2)
	m = append(m, body...)
	m = append(m, wing...)
	for _, f := range wing {
		m.tri(mirror(f.a), mirror(f.c), mirror(f.b), f.col)
	}
	return m
}

// 变厚度引擎舱由喷口、散热环、主装甲、进气整流罩四段组成。
func fleetDrive(m *Mesh, w float64, armor, trim uint32) {
	m.loft(1, []rib{
		{-2.522, 0, 0, 0}, {-2.52, 0, .198, .198}, {-2.517, 0, .26, .26}, {-2.51, 0, .32, .32},
		{-2.504, 0, .36, .36}, {-2.39, 0, .416, .416}, {-2.34, 0, .424, .424},
		{-2.26, 0, .414, .414}, {-2.20, 0, .435, .435}, {-2.04, 0, w, w * .91},
		{-.58, 0, w, w * .93}, {.13, 0, w * .74, w * .71}, {.87, .04, .12, .18}, {1, .04, 0, 0},
	}, 10, emit+0xffffff, ice, emit+0x0aa7ff, black, steel, dark, trim, dark, steel, armor, dark, armor, black)
}

// 两个截面形成一个可倾斜、可变宽的四棱梁。
func strut(m *Mesh, a, b V, ra, rb float64, c uint32) {
	n := b.sub(a).norm()
	axis := V{0, 1, 0}
	if n.Y*n.Y > .96 {
		axis = V{1, 0, 0}
	}
	u := axis.cross(n).norm()
	v := n.cross(u)
	dirs := []V{u.add(v), u.sub(v), v.add(u).mul(-1), v.sub(u)}
	var l, r [4]V
	for i, d := range dirs {
		l[i] = a.add(d.mul(ra))
		r[i] = b.add(d.mul(rb))
	}
	for i := range dirs {
		j := (i + 1) % 4
		m.quad(l[i], r[i], r[j], l[j], c)
	}
	m.quad(l[0], l[1], l[2], l[3], c)
	m.quad(r[3], r[2], r[1], r[0], c)
}
func fleetGun(m *Mesh, trim uint32) {
	m.loft(1.8, []rib{{-.41, 0, 0, 0}, {-.4, 0, .12, .13}, {.19, 0, .17, .136}, {.24, 0, .18, .14}, {.51, 0, .091, .098}, {.94, 0, .094, .094}, {1, 0, 0, 0}}, 6, black, steel, trim, dark, steel, trim)
}

// 座舱盖的后框、玻璃和前框。玻璃材质按不同机型调整。
func canopy(m *Mesh, h, y, z float64, glass, frame uint32) {
	m.loft(0, []rib{
		{z - 1.12*h, y, 0, 0}, {z - .61*h, y + .045, .425 * h, .342 * h}, {z - .47*h, y + .06, .44 * h, .35 * h},
		{z + .33*h, y + .047, .394 * h, .312 * h}, {z + 1.1*h, y - .08, .175 * h, .149 * h}, {z + 1.55*h, y - .18, 0, 0},
	}, 8, frame, steel, glass, mix(glass, 0x83ebff, .22), frame)
}

// 雨燕：青绿前掠翼、分叉翼梢、背鳍和燕尾腹鳍。
func swiftHull(b, m *Mesh, paint uint32) {
	const jade = 0x07b790
	const lime = emit + 0xb0ff67
	const foam = 0xbcfff1
	b.loft(0, []rib{{-2.28, .03, 0, 0}, {-2.14, .035, .312, .28}, {-1.05, .09, .53, .394}, {.34, .088, .64, .4}, {1.54, .035, .425, .32}, {3.48, .04, .17, .16}, {4.3, .09, 0, 0}}, 8, black, jade, foam, paint, jade, foam)
	canopy(b, .92, .408, .84, 0x042f48, black)
	fleetDrive(m, .428, jade, lime)
	m.panel([]V{{.23, .18, 1.37}, {1.29, .19, -.12}, {1.55, .21, -1.31}, {.41, .19, -1.94}}, .36, dark, steel)
	m.panel([]V{{.31, .255, 1.82}, {.85, .24, .59}, {1.42, .25, -1.48}, {.34, .254, -.71}}, .14, jade, dark)
	// 上部主翼向前挑起，翼梢与后掠的平尾留有间隙。
	m.panel([]V{{.67, .08, .36}, {3.39, .43, 1.8}, {3.27, .42, .83}, {1.06, .15, -1.48}}, .16, jade, dark)
	m.panel([]V{{1.06, .247, -.96}, {2.96, .47, .67}, {3.39, .49, 1.8}, {3.28, .468, .69}, {1.39, .274, -1.23}}, .037, foam, steel)
	m.panel([]V{{1.3, .227, .73}, {3.32, .48, 1.76}, {2.72, .413, .92}, {1.65, .246, .16}}, .031, paint, jade)
	strut(m, V{1.44, .249, .804}, V{3.37, .46, 1.814}, .038, .026, lime)
	m.panel([]V{{.93, .19, -.45}, {1.91, .164, -.33}, {3.46, .113, -2.39}, {2.8, .17, -2.12}, {1.16, .137, -1.55}}, .164, foam, dark)
	m.panel([]V{{1.42, .211, -.634}, {1.89, .195, -.42}, {3.3, .161, -2.375}, {2.74, .195, -1.987}}, .031, jade, steel)
	strut(m, V{1.61, .218, -1.18}, V{3.3, .12, -2.44}, .068, .013, paint)
	strut(m, V{1.77, .202, -.61}, V{3.31, .159, -2.367}, .042, .022, lime)
	strut(m, V{.047, .416, -.24}, V{.052, 1.28, -2.14}, .049, .038, foam)
	m.panel([]V{{.04, .32, -.08}, {.04, 1.29, -2.16}, {.04, 1.29, -2.54}, {.04, .285, -1.85}}, .04, paint, dark)
	strut(m, V{.045, 1.29, -2.49}, V{.04, .241, -1.88}, .028, .077, lime)
	m.panel([]V{{.62, -.218, -.84}, {1.62, -.947, -2.83}, {1.58, -.961, -2.28}, {.49, -.21, .46}}, .09, jade, foam)
	strut(m, V{.75, -.265, -.64}, V{1.62, -.96, -2.82}, .048, .029, lime)
	fleetGun(m, lime)
}

// 堡垒：成对的橙色复合装甲舱，宽肩、铆接护板和独立散热百叶。
func bastionHull(b, m *Mesh, paint uint32) {
	const amberPlate = 0xe8810c
	const iron = 0x38424d
	const brass = 0xe5b872
	const alert = emit + 0xff492d
	b.loft(0, []rib{{-2.3, .105, 0, 0}, {-2.28, .11, .705, .494}, {-1.6, .189, .91, .58}, {-.56, .155, .979, .584}, {1.1, .129, .939, .59}, {2.31, .05, .702, .409}, {2.76, .019, .42, .259}, {2.8, .02, 0, 0}}, 8, iron, steel, amberPlate, iron, amberPlate, brass, dark)
	canopy(b, 1.32, .69, .86, 0x094563, amberPlate)
	b.box(V{0, .26, -2.34}, V{.81, .22, .146}, dark)
	for i := -2; i <= 2; i++ {
		b.box(V{float64(i) * .15, .26, -2.426}, V{.09, .133, .032}, hot)
	}
	fleetDrive(m, .635, iron, hot)
	m.panel([]V{{.54, .29, 1.48}, {2.55, .324, 1.14}, {3.32, .347, -.42}, {3.34, .33, -1.77}, {2.08, .32, -2.11}, {.638, .325, -1.67}}, .676, iron, black)
	// 宽轮廓的装甲吊舱，硬折角和阶梯分色。
	m.loft(2.55, []rib{{-2.3, 0, 0, 0}, {-2.276, 0, .484, .397}, {-2.02, 0, .66, .541}, {-1.71, 0, .71, .617}, {-.38, .043, .739, .65}, {-.28, .067, .736, .63}, {.79, .069, .657, .59}, {1.49, .029, .535, .436}, {1.58, .018, 0, 0}}, 8, black, iron, brass, amberPlate, dark, paint, amberPlate, dark)
	m.box(V{2.55, .12, -2.31}, V{.65, .381, .102}, iron)
	for i := 0; i < 3; i++ {
		m.box(V{2.55, .258 - .13*float64(i), -2.371}, V{.512, .052, .036}, alert)
	}
	m.box(V{3.245, .066, -1.586}, V{.192, .25, 1.54}, iron)
	strut(m, V{3.245, .088, -2.16}, V{3.3, .12, -2.447}, .089, .06, hot)
	m.box(V{2.46, .646, -1.03}, V{.72, .082, 1.05}, iron)
	for i := 0; i < 5; i++ {
		m.box(V{2.46, .688, -1.39 + float64(i)*.184}, V{.61, .039, .091}, black)
	}
	m.loft(1.04, []rib{{-1.95, .51, 0, 0}, {-1.6, .592, .367, .238}, {-.09, .61, .39, .255}, {.41, .52, .353, .24}, {.928, .4, .31, .13}, {1.14, .32, 0, 0}}, 6, dark, paint, amberPlate, brass, iron)
	m.panel([]V{{1.31, .402, .04}, {1.89, 1.24, -.82}, {1.89, 1.28, -1.76}, {1.33, .4, -1.83}}, .241, iron, dark)
	strut(m, V{1.87, 1.26, -1.8}, V{1.86, 1.24, -.871}, .086, .08, amberPlate)
	strut(m, V{1.85, 1.22, -1.84}, V{1.31, .426, -1.86}, .073, .072, brass)
	strut(m, V{1.801, .12, -.64}, V{1.8, .04, 1.4}, .264, .228, steel)
	m.loft(1.8, []rib{{1.36, .04, .228, .23}, {1.78, .04, .219, .218}, {1.87, .04, .21, .201}, {2.08, .04, .163, .164}, {2.13, .04, 0, 0}}, 8, black, hot, steel, alert)
}

// 彗星：红色双轨炮艇，磁环间露出橙色的等离子加速段。
func cometHull(b, m *Mesh, paint uint32) {
	const red = 0xed2136
	const molten = emit + 0xff6126
	const gold = 0xffad20
	const pearl = 0xf4e8df
	b.loft(0, []rib{{-2.37, 0, 0, 0}, {-2.34, 0, .497, .357}, {-1.84, .04, .69, .504}, {-.58, .126, .83, .61}, {.74, .147, .78, .537}, {2.16, .065, .377, .24}, {3.49, .062, 0, 0}}, 8, dark, steel, red, pearl, red, gold)
	canopy(b, 1.14, .68, .32, 0x2b1735, red)
	b.loft(0, []rib{{-2.46, .16, 0, 0}, {-2.46, .16, .14, .14}, {-2.452, .16, .2, .2}, {-2.46, .16, .25, .25}, {-2.44, .16, .334, .334}, {-1.8, .18, .358, .36}}, 10, emit+0xffffff, hot, molten, black, steel)
	fleetDrive(m, .476, paint, molten)
	m.panel([]V{{.43, .22, 1.45}, {2.34, .12, 1.12}, {2.69, .18, -.31}, {2.18, .2, -1.47}, {.31, .13, -1.8}}, .43, red, dark)
	m.panel([]V{{.52, .456, 1.02}, {1.47, .33, .02}, {1.47, .32, -1.58}, {.64, .421, -1.24}}, .15, pearl, steel)
	m.panel([]V{{1.97, .083, .88}, {3.56, .103, -1.27}, {3.33, .118, -2.44}, {2.91, .116, -1.81}, {2.14, .15, -.41}}, .15, red, dark)
	strut(m, V{2.44, .17, .25}, V{3.55, .146, -1.34}, .09, .048, pearl)
	strut(m, V{2.53, .171, -.77}, V{3.3, .132, -2.44}, .085, .06, molten)
	// 尾端储能舱，前段脉冲线圈。
	m.loft(1.8, []rib{{-2.265, .323, 0, 0}, {-2.26, .323, .21, .211}, {-2.24, .323, .33, .338}, {-1.9, .33, .418, .42}, {-.37, .322, .419, .428}, {-.05, .316, .338, .337}, {.16, .3, .243, .239}, {1.74, .211, .159, .159}, {2.59, .168, .237, .244}, {2.91, .16, .26, .26}, {3.16, .16, .248, .25}, {3.19, .16, 0, 0}}, 8, hot, black, steel, red, gold, dark, molten, steel, red, black, hot)
	for j := 0; j < 5; j++ {
		z := .28 + .315*float64(j)
		m.loft(1.8, []rib{{z, .286 - .053*z, .172, .172}, {z + .043, .286 - .053*z, .316, .316}, {z + .159, .28 - .053*z, .316, .316}, {z + .198, .277 - .053*z, .185, .185}}, 8, steel, black, gold)
	}
	for _, x := range []float64{1.52, 2.08} {
		strut(m, V{x, .303, .02}, V{x, .22, 2.43}, .062, .052, paint)
	}
	m.panel([]V{{1.79, .69, -.52}, {2.52, 1.44, -1.829}, {2.72, 1.64, -2.78}, {1.82, .657, -1.897}}, .147, red, dark)
	strut(m, V{1.89, .73, -.623}, V{2.52, 1.46, -1.845}, .058, .058, pearl)
	strut(m, V{1.83, .72, -1.88}, V{2.72, 1.64, -2.78}, .069, .044, gold)
}

// 幻影：无垂尾飞翼。主翼四个平面折到同一条棱线，装甲缝隙中透出紫光。
func mirageHull(b, m *Mesh, paint uint32) {
	const purple = 0x492480
	const violet = emit + 0xe046ff
	const stealth = 0x141229
	const cobalt = 0x342f74
	const mauve = 0x8a6de2
	b.loft(0, []rib{{-2.4, .03, 0, 0}, {-1.75, .03, .58, .26}, {-.91, .11, .99, .374}, {.31, .19, .86, .476}, {2.42, .035, .41, .25}, {3.97, -.06, 0, 0}}, 6, black, stealth, purple, stealth, cobalt)
	b.loft(0, []rib{{-.99, .5, 0, 0}, {-.37, .58, .457, .211}, {.65, .522, .36, .276}, {1.79, .291, 0, 0}}, 6, paint, 0x421166, 0x7752ac)
	fleetDrive(m, .441, stealth, violet)
	// 菱形轮廓与主翼上拱的关节。
	a, b1, c, d := V{.04, .11, 3.73}, V{3.57, .198, -.1}, V{3.3, .123, -2.44}, V{.32, .137, -1.48}
	q := V{1.915, .692, -.44}
	m.tri(a, b1, q, cobalt)
	m.tri(b1, c, q, stealth)
	m.tri(c, d, q, purple)
	m.tri(d, a, q, 0x282246)
	v := V{1.88, -.49, -.56}
	m.tri(a, b1, v, stealth)
	m.tri(b1, c, v, cobalt)
	m.tri(c, d, v, stealth)
	m.tri(d, a, v, cobalt)
	strut(m, a.lerp(b1, .24), b1, .039, .103, paint)
	strut(m, b1, c, .093, .019, mauve)
	strut(m, c, q, .036, .026, violet)
	strut(m, q, a.lerp(q, .26), .043, .018, violet)
	strut(m, q, b1.lerp(q, .26), .042, .015, ice)
	m.tri(q.add(V{0, .018, 0}), b1.lerp(q, .19).add(V{0, .026, 0}), a.lerp(b1, .67).lerp(q, .35).add(V{0, .031, 0}), paint)
	// 俯冲翼及猫眼形发光尾灯。
	m.panel([]V{{1.119, .425, -.022}, {2.574, .953, -1.87}, {1.969, .665, -1.756}, {1.12, .387, -1.279}}, .127, stealth, purple)
	strut(m, V{1.23, .451, -1.381}, V{2.575, .96, -1.901}, .062, .037, violet)
	m.panel([]V{{1.4, -.242, .29}, {2.948, -.928, -1.688}, {2.22, -.56, -1.58}, {1.4, -.32, -.93}}, .079, cobalt, purple)
	strut(m, V{1.56, -.34, -.2}, V{2.948, -.941, -1.69}, .047, .027, violet)
	strut(m, V{.863, .189, -1.749}, V{0, .695, -2.342}, .096, .062, paint)
	strut(m, V{.863, .216, -1.831}, V{0, .73, -2.412}, .038, .022, ice)
	strut(m, V{.743, .08, -2.014}, V{0, -.42, -2.482}, .073, .025, violet)
	fleetGun(m, violet)
}

// 日冕：纵向太阳轮、三层独立金羽和象牙白机身。
func heliosHull(b, m *Mesh, paint uint32) {
	const gold = 0xf9ac24
	const brass = 0xa65910
	const ivory = 0xffefcc
	const sun = emit + 0xffed83
	const carbon = 0x26202d
	b.loft(0, []rib{{-2.37, .14, 0, 0}, {-2.3, .14, .49, .327}, {-1.72, .071, .69, .55}, {-.59, .14, .86, .57}, {.67, .09, .69, .591}, {1.54, .027, .474, .353}, {2.937, .04, .265, .244}, {3.995, .054, 0, 0}}, 8, carbon, gold, ivory, gold, ivory, paint, gold)
	canopy(b, .956, .657, .75, 0x0f4a73, gold)
	fleetDrive(m, .487, gold, sun)
	m.panel([]V{{.53, .254, 1.344}, {1.893, .191, .427}, {2.257, .093, -.326}, {1.424, .122, -1.878}, {.35, .166, -1.461}}, .313, ivory, brass)
	m.panel([]V{{.44, .475, 1.75}, {1.522, .443, .12}, {1.153, .486, -1.57}, {.49, .524, -.78}}, .165, gold, brass)
	m.panel([]V{{.64, .513, 1.015}, {1.45, .486, .091}, {1.14, .52, -1.33}, {.86, .534, -.19}}, .052, paint, carbon)
	// 三片羽翼分开排布，轮廓始终保留翼尖之间的负空间。
	type feather struct {
		root, tip V
		length    float64
	}
	for j, f := range []feather{
		{V{.89, .212, .97}, V{3.62, 1.146, -.71}, .88},
		{V{1.29, .174, .14}, V{3.52, .763, -1.744}, .76},
		{V{1.35, .135, -.642}, V{3.3, .12, -2.44}, .735},
	} {
		end := f.root.add(V{0, 0, -f.length})
		a := f.root.lerp(f.tip, .65).add(V{0, .108, .19})
		c := end.lerp(f.tip, .62).add(V{0, .076, -.18})
		m.panel([]V{f.root, a, f.tip, c, end}, .115, []uint32{ivory, gold, ivory}[j], brass)
		strut(m, f.root, a, .084, .075, gold)
		strut(m, a, f.tip, .07, .036, sun)
		strut(m, c, f.tip, .063, .037, gold)
		strut(m, f.root.lerp(end, .49).add(V{0, .095, 0}), f.tip, .069, .018, []uint32{gold, ivory, paint}[j])
	}
	// 金属轮辋的纵截面，内圈带有自发光内衬。
	ring := func(j int, r, z float64) V {
		a := float64(j) * pi / 14
		return V{r * sin(a), .724 + r*cos(a), z - .175*r*cos(a)}
	}
	for j := 0; j < 14; j++ {
		edge := func(a, z, b, w float64, c uint32) {
			m.quad(ring(j, a, z), ring(j+1, a, z), ring(j+1, b, w), ring(j, b, w), c)
		}
		edge(.73, -1.809, .79, -1.85, sun)
		edge(.79, -1.85, .91, -1.84, gold)
		edge(.91, -1.84, .91, -1.57, brass)
		edge(.91, -1.57, .73, -1.57, gold)
		edge(.73, -1.57, .73, -1.809, carbon)
		if j < 7 && j%2 == 1 {
			m.tri(ring(j-1, .89, -1.742), ring(j, 1.19, -1.72), ring(j+1, .89, -1.742), gold)
			strut(m, ring(j, .92, -1.828), ring(j, 1.19, -1.729), .028, .012, sun)
		}
	}
	strut(m, V{.97, .29, -1.655}, V{.6, .933, -1.59}, .132, .096, gold)
	strut(m, V{1.07, -.315, -1.172}, V{1.965, -.794, -2.17}, .098, .017, ivory)
	b.loft(0, []rib{{-2.401, .205, 0, 0}, {-2.4, .205, .156, .212}, {-2.393, .205, .201, .257}, {-2.332, .202, .274, .31}}, 6, sun, hot, brass)
	fleetGun(m, sun)
}

// 凌波。沿倾斜的椭圆扫过五段翼型，保留中间的通孔和不连续的导光条。
func rippleHull(b, m *Mesh, paint uint32) {
	const pearl, teal, mint = 0xd6fff4, 0x0098a4, emit + 0x51ffcc
	b.loft(0, []rib{{-2.49, -.08, 0, 0}, {-2.16, -.05, .26, .27}, {-1.26, .09, .52, .42}, {.04, .17, .71, .53}, {1.76, .07, .545, .38}, {2.71, -.04, .38, .29}, {3.68, .04, .216, .17}, {4.15, .12, 0, 0}}, 10, teal, paint, pearl, teal, pearl, paint, pearl)
	canopy(b, 1.04, .612, .83, 0x07424c, teal)
	fleetDrive(m, .447, pearl, mint)
	m.panel([]V{{.29, .33, 1.96}, {1.92, .26, .64}, {2.24, .15, -.38}, {1.36, .22, -1.9}, {.42, .34, -.81}}, .44, teal, dark)
	m.panel([]V{{.52, .39, 1.56}, {1.51, .36, .57}, {1.36, .32, -1.43}, {.79, .44, -.8}}, .125, paint, teal)
	pos := func(i int, w, h float64) V {
		t := 2 * pi * float64(i) / 32
		x := (1.14 + w) * sin(t)
		z := (1.76 + w) * cos(t)
		return V{2.31 + x, .451 + .297*x + .093*z + h, z - .25 - .341*x}
	}
	for i := 0; i < 32; i++ {
		section := func(u, v, q, r float64, c uint32) {
			m.quad(pos(i, u, v), pos(i+1, u, v), pos(i+1, q, r), pos(i, q, r), c)
		}
		section(-.232, -.071, -.218, .036, mint)
		section(-.218, .036, -.047, .168, paint)
		section(-.047, .168, .188, .093, pearl)
		edge := uint32(teal)
		if i%8 >= 5 {
			edge = mint
		}
		section(.188, .093, .235, 0, edge)
		section(.235, 0, -.036, -.141, teal)
		section(-.036, -.141, -.232, -.071, dark)
	}
	// 环下悬臂、腹鳍和尾端识别灯。
	m.panel([]V{{.51, .18, -1.16}, {1.85, .21, -1.39}, {3.34, .131, -2.438}, {1.39, .119, -1.96}}, .196, pearl, teal)
	strut(m, pos(13, .01, 0), V{3.3, .12, -2.44}, .113, .044, paint)
	strut(m, V{1.4, .21, -1.85}, V{3.3, .12, -2.44}, .069, .035, mint)
	m.panel([]V{{.48, -.18, .05}, {1.53, -.96, -1.71}, {1.69, -1.031, -2.36}, {.46, -.16, -1.76}}, .07, teal, pearl)
	strut(m, V{1.69, -1.05, -2.36}, V{.53, -.2, -1.88}, .026, .054, mint)
	fleetGun(m, mint)
}

// 玄武。左右舷独立的复合甲壳，逐层收窄的装甲之间留出散热缝。
func tortoiseHull(b, m *Mesh, paint uint32) {
	const green, gold, carbon, lamp = 0x327158, 0xe8b464, 0x162731, emit + 0xc6ff6a
	b.loft(0, []rib{{-2.55, .02, 0, 0}, {-2.48, .1, .593, .452}, {-1.81, .16, .92, .79}, {-.75, .21, 1.22, .923}, {.41, .16, 1.12, .92}, {1.47, .13, .98, .71}, {2.65, -.011, .65, .456}, {2.998, -.123, .43, .198}, {3.07, -.144, 0, 0}}, 8, carbon, green, carbon, green, paint, green, gold, black)
	canopy(b, 1.14, .665, 1.53, 0x093852, gold)
	b.box(V{0, .18, -2.55}, V{.93, .42, .101}, carbon)
	for i := -2; i <= 2; i++ {
		b.box(V{.16 * float64(i), .18, -2.621}, V{.078, .28, .05}, lamp)
	}
	fleetDrive(m, .622, carbon, lamp)
	m.panel([]V{{.41, .34, 1.662}, {2.53, .32, 1.78}, {3.372, .16, .74}, {3.48, .1, -1.603}, {3.29, .12, -2.44}, {.695, .125, -1.918}}, .596, carbon, steel)
	m.loft(2.53, []rib{{-2.392, .04, 0, 0}, {-2.36, .04, .512, .514}, {-2.103, .052, .658, .556}, {-1.74, .11, .741, .709}, {.91, .11, .758, .697}, {1.45, .056, .552, .554}, {1.61, 0, 0, 0}}, 8, carbon, green, gold, green, paint, carbon)
	// 将背甲切成三片拱面，每片单独带护角和金属窄边。
	for j := 0; j < 3; j++ {
		z := 1.481 - float64(j)*1.1
		h := []float64{1.14, 1.431, 1.16}[j]
		x := []float64{3.15, 3.74, 3.34}[j]
		arc := func(d float64) [5]V {
			return [5]V{{0, h - .13, z + d}, {.771, h, z + d}, {x * .54, h - .125, z + d - .18}, {x * .87, h - .411, z + d - .334}, {x, h - .776, z + d - .58}}
		}
		edge, face, back := arc(0), arc(-.106), arc(-1.037)
		for k, c := range []uint32{green, paint, green, carbon} {
			m.quad(edge[k], edge[k+1], face[k+1], face[k], gold)
			m.quad(face[k], face[k+1], back[k+1], back[k], c)
			m.quad(back[k], back[k+1], back[k+1].add(V{0, -.291, 0}), back[k].add(V{0, -.291, 0}), carbon)
		}
		strut(m, edge[4], back[4], .066, .072, gold)
		strut(m, edge[2], face[2].lerp(back[2], .58), .05, .054, lamp)
	}
	for i := 0; i < 3; i++ {
		m.box(V{2.54, -.072 + .146*float64(i), -2.408}, V{.711, .077, .059}, lamp)
	}
	strut(m, V{3.421, .26, -1.214}, V{3.3, .12, -2.44}, .119, .07, gold)
	strut(m, V{3.456, .3, -1.66}, V{3.3, .12, -2.44}, .049, .042, lamp)
	m.loft(1.8, []rib{{.68, 0, .342, .436}, {1.56, 0, .282, .316}, {1.831, 0, .207, .233}, {2.368, 0, .207, .229}, {2.43, 0, 0, 0}}, 8, steel, gold, carbon, lamp)
}

// 雷隼。折线翼的内外两段分别前掠、后掠，前端为两门分体式脉冲炮。
func thunderHull(b, m *Mesh, paint uint32) {
	const yellow, blue, volt, coal = 0xffbb14, 0x284c9f, emit + 0x80edff, 0x132038
	b.loft(0, []rib{{-2.359, .01, 0, 0}, {-2.346, .01, .47, .34}, {-1.27, .052, .73, .454}, {.49, .111, .71, .539}, {1.76, .08, .377, .36}, {3.28, .02, .229, .204}, {4.326, .125, 0, 0}}, 6, coal, blue, yellow, coal, paint, yellow)
	canopy(b, .879, .6, .631, 0x072553, yellow)
	fleetDrive(m, .504, blue, volt)
	m.panel([]V{{.276, .18, 1.71}, {1.93, .15, 1.26}, {2.163, .199, -.377}, {1.206, .223, -1.763}, {.381, .266, -1.16}}, .416, blue, dark)
	// 闪电形主翼由折线相连的窄截面构成。
	blade := [][2]V{
		{{.61, .29, 1.56}, {.62, .248, -1.384}},
		{{1.39, .292, .091}, {1.356, .232, -1.71}},
		{{2.23, .403, 1.81}, {2.113, .298, -.052}},
		{{3.76, .873, -1.68}, {3.347, .409, -2.278}},
	}
	for j, upper := range []uint32{yellow, paint, yellow} {
		a, d := blade[j][0], blade[j][1]
		bb, c := blade[j+1][0], blade[j+1][1]
		m.panel([]V{a, bb, c, d}, .198, upper, coal)
		strut(m, a, bb, .075, .041, volt)
		strut(m, d, c, .095, .057, blue)
		strut(m, a.lerp(d, .37).add(V{0, .041, 0}), bb.lerp(c, .37).add(V{0, .046, 0}), .077, .049, coal)
	}
	strut(m, blade[3][0], V{3.3, .12, -2.44}, .098, .034, volt)
	m.loft(1.8, []rib{{-1.56, .28, 0, 0}, {-1.54, .28, .233, .231}, {-.78, .255, .392, .394}, {.443, .146, .337, .337}, {.927, .08, .286, .306}, {1.103, .06, .188, .197}, {3.11, .055, .092, .093}, {3.177, .052, 0, 0}}, 8, volt, coal, paint, yellow, coal, volt, emit+0xffffff)
	for _, d := range []float64{-.199, .199} {
		strut(m, V{1.8 + d, .03, .871}, V{1.8 + d*.85, .05, 3.461}, .101, .086, coal)
		strut(m, V{1.8 + d, .147, 1.261}, V{1.8 + d*.85, .145, 3.46}, .032, .028, yellow)
	}
	for j := 0; j < 3; j++ {
		z := 1.18 + .45*float64(j)
		m.box(V{1.8, .031, z}, V{.69, .291, .146}, blue)
		m.box(V{1.8, .19, z}, V{.287, .046, .097}, volt)
	}
	m.panel([]V{{.493, .408, .36}, {1.369, 1.572, -1.791}, {1.623, 1.81, -2.75}, {.79, .407, -1.98}}, .13, blue, coal)
	strut(m, V{.51, .431, .19}, V{1.39, 1.58, -1.814}, .081, .04, yellow)
	strut(m, V{1.39, 1.58, -1.814}, V{1.623, 1.81, -2.75}, .045, .031, volt)
	strut(m, V{.812, .462, -1.99}, V{1.623, 1.81, -2.75}, .081, .03, paint)
	m.panel([]V{{.793, -.29, -.45}, {2.631, -.88, -1.87}, {2.89, -.989, -2.59}, {.91, -.318, -1.61}}, .11, yellow, blue)
}

// 星鲸。宽阔的穹顶及鲸尾稳定翼。胸鳍边缘逐段放样，翼梢略向下折。
func starwhaleHull(b, m *Mesh, paint uint32) {
	const indigo, sea, pearl, trail = 0x2c317e, 0x0797ce, 0xdcf6ff, emit + 0x62ffd5
	b.loft(0, []rib{{-2.48, .15, 0, 0}, {-2.41, .162, .298, .236}, {-1.19, .331, .644, .431}, {-.094, .291, .939, .683}, {1.286, .212, 1.17, .893}, {2.18, .147, .976, .744}, {2.98, .117, .691, .596}, {3.421, .063, .291, .291}, {3.529, 0, 0, 0}}, 14, trail, indigo, paint, indigo, sea, pearl, paint, pearl)
	canopy(b, 1.135, .849, 1.058, 0x104584, pearl)
	fleetDrive(m, .46, indigo, trail)
	m.panel([]V{{.45, .13, 2.517}, {1.751, .169, 1.29}, {2.037, .135, -.32}, {1.21, .11, -1.937}, {.31, .186, -1.18}}, .343, indigo, dark)
	arc := func(i int) (V, V) {
		u := float64(i) / 13
		x := .776 + 3.065*u
		y := .361 + .356*sin(u*pi) - .55*u*u
		z := 1.89 - 3.267*u*u
		return V{x, y, z}, V{x, y - .114 - .269*sin(u*pi), z - 2.966*(1-u) - .114}
	}
	for j := 0; j < 13; j++ {
		a, d := arc(j)
		bb, c := arc(j + 1)
		m.panel([]V{a, bb, c, d}, .189, indigo, pearl)
		lift := V{0, .028, 0}
		m.quad(a.add(lift), bb.add(lift), bb.lerp(c, .45).add(lift), a.lerp(d, .45).add(lift), paint)
		strut(m, a, bb, .069, .065, pearl)
		strut(m, d, c, .051, .042, trail)
		if j > 1 && j < 11 {
			p := a.lerp(d, .33).add(V{0, .067, 0})
			m.box(p, V{.102, .037, .089}, trail)
		}
	}
	// 尾柄向上拱起，两侧横向尾叶。
	strut(m, V{.08, .553, -.74}, V{.17, 1.148, -2.124}, .188, .143, sea)
	m.panel([]V{{0, 1.237, -1.944}, {1.097, 1.493, -1.631}, {2.388, 1.69, -1.82}, {1.327, 1.461, -2.743}, {0, 1.196, -2.353}}, .144, indigo, pearl)
	strut(m, V{.027, 1.247, -1.96}, V{1.11, 1.514, -1.64}, .05, .061, trail)
	strut(m, V{1.11, 1.514, -1.64}, V{2.388, 1.69, -1.82}, .062, .022, pearl)
	strut(m, V{.247, 1.332, -2.165}, V{2.388, 1.69, -1.82}, .074, .02, paint)
	m.panel([]V{{.881, .061, -.496}, {2.34, .123, -.86}, {3.3, .12, -2.44}, {2.238, .071, -1.991}, {.971, -.044, -1.303}}, .15, sea, indigo)
	strut(m, V{1.125, .094, -1.516}, V{3.3, .12, -2.44}, .093, .037, trail)
	for j := 0; j < 4; j++ {
		z := .111 + .267*float64(j)
		strut(m, V{.671, .794, z}, V{1.309, .358, z - .188}, .036, .021, trail)
	}
	fleetGun(m, trail)
}
