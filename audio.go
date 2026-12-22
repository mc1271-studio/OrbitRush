package main

import "math"

// Orbit Rush 的配乐和音效全部在本地合成。这个文件只负责填充 PCM，不打开设备。
// 音符、时钟和淡出都以采样点计数，游戏掉帧时也不会改变节奏。
const (
	stRate      = 22050
	stTableSize = 1024
)

const (
	stSine = iota
	stBass
	stSaw
	stBell
	stNoise
	stAir
)

// 铜管合成音色仅保留锯齿波的低次谐波。渲染时查表，无需反复计算三角函数。
var stWaves = func() (w [stNoise][stTableSize]float64) {
	for i := range w[0] {
		t := 2 * math.Pi * float64(i) / stTableSize
		a, b, c, d := math.Sin(t), math.Sin(t*2), math.Sin(t*3), math.Sin(t*5)
		w[stSine][i] = a
		w[stBass][i] = (a - c/9 + d/25) * .93
		w[stSaw][i] = .65*a + .28*b + .15*c + .07*math.Sin(4*t) + .04*d
		w[stBell][i] = .72*a + .18*b + .1*d
	}
	return
}()

type stVoice struct {
	wave, age, duration, fade, attack int
	filtered                          float64
	level, phase, delta, glide        float64
	music                             bool
}

// Soundtrack 的零值为静音。由同一线程调用 SetMode、Play 和 Render。
type Soundtrack struct {
	mode                    string
	beat, untilBeat         int
	voices                  [64]stVoice
	room                    stSpace
	active                  int
	random                  uint32
	clock, lastFX, lastStar int64
	lastName                string
	pitch                   int
}

// SetMode 选择背景音乐，结算、暂停时只保留音效。silent 同时清空全部音效。
func (s *Soundtrack) SetMode(mode string) {
	if s.mode == mode {
		return
	}
	if mode == "intro" {
		*s = Soundtrack{mode: "intro"}
		s.studio()
		return
	}
	if s.mode == "intro" {
		// 跳过开场时取消尚未触发的音符，连混响尾音也一并清除。
		*s = Soundtrack{}
	}
	switch mode {
	case "menu", "game", "pause", "win", "lose":
	default:
		*s = Soundtrack{}
		return
	}
	// 换曲时让旧曲尾音在 10 毫秒内衰减，避免截断波形产生爆音。
	for i := 0; i < s.active; i++ {
		v := &s.voices[i]
		if v.music && v.fade == 0 {
			v.fade = stRate / 100
			if v.age < 0 {
				v.age = v.duration
			}
		}
	}
	if mode != "pause" && !(s.mode == "pause" && mode == "game") {
		s.beat, s.untilBeat, s.pitch = 0, 0, 0
	}
	s.mode = mode
}

// delay 和 duration 都是采样点数。负年龄表示音符尚在等候起音。
func (s *Soundtrack) tone(music bool, wave, delay, duration int, from, to, level float64) *stVoice {
	if s.active == len(s.voices) {
		return nil
	}
	const scale = float64(stTableSize) / stRate
	s.voices[s.active] = stVoice{
		music: music, wave: wave, age: -delay, duration: duration, level: level, attack: stRate / 250,
		delta: from * scale, glide: (to - from) * scale / float64(duration),
	}
	s.active++
	return &s.voices[s.active-1]
}

func stHz(midi int) float64 {
	return 440 * math.Exp2(float64(midi-69)/12)
}

func (s *Soundtrack) note(music bool, wave, delay, duration, midi int, level float64) {
	hz := stHz(midi)
	s.tone(music, wave, delay, duration, hz, hz, level)
}

// 按画面时间线一次排入 10 秒的 MC1271 Studio 声标，无需外部音频。
// 起点、总时长、渐入时长均以毫秒为单位。stAir 用末两个频率参数控制风声滤波。
func (s *Soundtrack) studio() {
	bloom := func(wave, at, ms, rise int, from, to, volume float64) {
		if v := s.tone(true, wave, at*stRate/1000, ms*stRate/1000, from, to, volume); v != nil {
			v.attack = rise * stRate / 1000
		}
	}

	// 0.4 秒，镜头从铬金属字样上拉远。低频撞击和展开的 Dsus2 和弦。
	bloom(stAir, 250, 1300, 170, 36, 180, .19)
	bloom(stBass, 375, 900, 40, 98, 32, .21)
	bloom(stSine, 415, 3000, 190, 55, 55, .11)
	for i, n := range [...]int{38, 45, 50, 57, 62, 64} {
		hz := stHz(n)
		bloom(stSaw, 390+i*70, 6000, 1300+i*200, hz, hz*1.002, .061)
		bloom(stSine, 420+i*70, 5750, 1100+i*240, hz*.997, hz, .044)
	}
	bloom(stBell, 730, 2950, 110, 880, 880, .052)

	// 2.5 秒，金色轨迹划过镜头的近端和远端，先升后降。
	bloom(stAir, 2360, 1930, 510, 85, 940, .116)
	bloom(stAir, 3700, 2180, 1410, 30, 650, .13)
	bloom(stSine, 2490, 1530, 410, 440, 1175, .046)
	bloom(stSine, 3760, 2000, 1140, 1175, 290, .033)
	for i, n := range [...]int{69, 74, 76, 81, 86} {
		hz := stHz(n)
		bloom(stBell, 2520+i*324, 1620, 55, hz, hz, .066)
	}

	// 4.3 秒，六个字母依次点亮。5.85 秒落定时解决到 D 大调。
	for i, n := range [...]int{62, 69, 74, 76, 78, 81} {
		hz := stHz(n)
		bloom(stBell, 4300+i*240, 1480, 29, hz, hz, .084)
	}
	bloom(stAir, 5120, 1470, 720, 40, 390, .107)
	bloom(stSine, 5840, 520, 12, 102, 30, .185)
	for i, n := range [...]int{38, 45, 50, 57, 62, 66, 69, 76, 81, 86} {
		hz := stHz(n)
		volume := .128 - float64(i)*.008
		bloom(stBell, 5840+i*19, 3750, 52, hz, hz, volume)
		bloom(stSine, 5860+i*19, 3350, 126, hz*1.002, hz, volume*.55)
	}
}

// 四条互质长度的延迟线经过正交变换互相反馈，形成扩散的空间混响。
// 反馈经过低通滤波，所以高频比低频衰减更快，长尾也不会盖住下一拍。
type stSpace struct {
	line [4][2551]float32
	pos  [4]int
	low  [4]float64
}

func (r *stSpace) reflect(input, feedback float64) float64 {
	for i := range r.line {
		r.low[i] += .69 * (float64(r.line[i][r.pos[i]]) - r.low[i])
	}
	a, b := r.low[0]+r.low[1], r.low[0]-r.low[1]
	c, d := r.low[2]+r.low[3], r.low[2]-r.low[3]
	r.line[0][r.pos[0]] = float32(input + feedback*(a+c))
	r.line[1][r.pos[1]] = float32(-input + feedback*(b+d))
	r.line[2][r.pos[2]] = float32(input + feedback*(a-c))
	r.line[3][r.pos[3]] = float32(input + feedback*(b-d))
	for i, size := range [...]int{1471, 1789, 2111, 2551} {
		r.pos[i]++
		if r.pos[i] == size {
			r.pos[i] = 0
		}
	}
	return (a + d) * .5
}

// 和弦依次给出低音和四个分解和弦音。谱面使用 MIDI 音高，60 为中央 C。
var stChords = [...][5]int{
	{41, 57, 60, 64, 67}, // Fmaj9
	{43, 55, 59, 62, 64}, // G6
	{40, 55, 59, 62, 67}, // Em7
	{45, 57, 60, 64, 67}, // Am7
	{38, 53, 57, 60, 64}, // Dm9
	{36, 55, 60, 64, 71}, // Cmaj7
	{35, 55, 59, 62, 67}, // G/B
}

// 每小节八个八分音符。0 为休止，-1 延长前音。主界面使用节奏更舒缓的旋律。
var stSong = [...]struct {
	chord  int
	flight [8]int
	menu   [4]int
}{
	{0, [8]int{0, 69, 72, 76, -1, 74, 72, -1}, [4]int{69, 72, 76, 0}},
	{1, [8]int{71, -1, 67, 69, 71, -1, 74, 0}, [4]int{74, 0, 71, 67}},
	{2, [8]int{0, 67, 71, 74, -1, 72, 71, -1}, [4]int{0, 67, 71, 74}},
	{3, [8]int{69, -1, 64, -1, 0, 67, 69, 72}, [4]int{72, 0, 69, 0}},
	{4, [8]int{74, -1, -1, 72, 69, 65, 69, 0}, [4]int{65, 69, 72, 0}},
	{2, [8]int{76, -1, -1, 74, 71, 67, 71, 0}, [4]int{67, 71, 74, 0}},
	{0, [8]int{72, -1, 74, 76, 79, -1, 76, -1}, [4]int{72, 76, 79, 76}},
	{1, [8]int{74, -1, -1, -1, 0, 67, 69, 71}, [4]int{74, 0, 0, 71}},
	{5, [8]int{72, -1, 76, 79, -1, 76, 74, 72}, [4]int{72, 76, 79, 0}},
	{6, [8]int{71, -1, -1, 67, 74, -1, 71, 67}, [4]int{0, 74, 71, 67}},
	{3, [8]int{69, -1, 72, 76, -1, 79, 76, 72}, [4]int{69, 72, 76, 79}},
	{2, [8]int{71, -1, -1, 67, 64, -1, 0, 67}, [4]int{76, 0, 71, 0}},
	{0, [8]int{69, -1, 72, 76, 79, -1, 76, 72}, [4]int{69, 0, 72, 76}},
	{2, [8]int{67, 71, 74, 79, -1, 76, -1, 0}, [4]int{79, 0, 76, 0}},
	{4, [8]int{65, 69, 72, 76, 74, -1, 69, -1}, [4]int{74, 72, 69, 65}},
	{1, [8]int{71, -1, -1, 74, 72, -1, -1, -1}, [4]int{67, 71, 72, 0}},
}

func (s *Soundtrack) nextBeat() {
	bar, k := stSong[s.beat/8], s.beat%8
	chord := stChords[bar.chord]
	s.beat = (s.beat + 1) % (len(stSong) * 8)
	pattern := [8]int{1, 2, 3, 2, 4, 3, 2, 3}
	arp := chord[pattern[k]]
	// 120 BPM 下每半拍是 5512.5 个采样点，交替取整使一拍正好为半秒。
	step := stRate*30/120 + k%2
	if s.mode == "menu" {
		step = stRate * 30 / 90
	}
	s.untilBeat = step
	if k == 0 {
		// 轻微失谐的合成弦乐横跨小节，与分解和弦交织。
		for _, n := range chord[1:] {
			hz := stHz(n)
			if v := s.tone(true, stSaw, 0, 11*step, hz*.997, hz*1.002, .045); v != nil {
				v.attack = step * 3
			}
			if v := s.tone(true, stSine, 0, 10*step, hz*1.004, hz*.999, .032); v != nil {
				v.attack = step * 2
			}
		}
	}
	if s.mode == "menu" {
		if k%4 == 0 {
			s.note(true, stBass, 0, 5*step, chord[0], .096)
		}
		s.note(true, stSine, 0, 3*step, arp, .057)
		if melody := bar.menu[k/2]; k%2 == 0 && melody > 0 {
			s.note(true, stBell, 0, 4*step, melody, .112)
			s.note(true, stSine, step*3/2, 2*step, melody+12, .021)
		}
		return
	}

	// 飞行主题以四拍底鼓和八分音符低音推进。镲声和军鼓用短噪声合成。
	bass := chord[0]
	if k == 3 || k == 6 {
		bass += 12
	}
	s.note(true, stBass, step/11, step*3/2, bass, .124)
	s.note(true, stSaw, step/11, step, bass+12, .066)
	if k%2 == 0 {
		s.tone(true, stSine, 0, step/4, 176, 55, .14)
		s.tone(true, stSine, 0, step*4/5, 74, 35, .17)
		if k%4 == 2 {
			s.tone(true, stNoise, 0, step/2, 0, 0, .083)
			s.tone(true, stSine, 0, step/3, 207, 134, .066)
		}
	} else {
		s.tone(true, stNoise, 0, step/5, 0, 0, .041)
	}
	s.note(true, stSaw, 0, 2*step, arp, .068)
	s.note(true, stSine, step/2, step, arp+12, .031)
	if n := bar.flight[k]; n > 0 {
		length := 1
		for k+length < 8 && bar.flight[k+length] == -1 {
			length++
		}
		s.note(true, stSaw, 0, length*step+step/2, n, .092)
		s.tone(true, stSaw, step/30, length*step, stHz(n)*1.006, stHz(n), .055)
		s.note(true, stSine, step*3/2, 2*step, n, .022)
	}
}

// Play 只排入短音效，不阻塞游戏线程。音效参数用毫秒，便于直接调节手感。
func (s *Soundtrack) Play(name string) {
	if s.mode == "" || s.mode == "intro" || (s.lastName == name && s.clock-s.lastFX < stRate/24) {
		return
	}
	s.lastName, s.lastFX = name, s.clock
	sweep := func(wave, delay, ms int, from, to, level float64) {
		s.tone(false, wave, delay*stRate/1000, ms*stRate/1000, from, to, level)
	}
	run := func(wave, gap, ms int, level float64, notes ...int) {
		for i, n := range notes {
			s.note(false, wave, i*gap*stRate/1000, ms*stRate/1000, n, level)
		}
	}
	switch name {
	case "click":
		sweep(stBell, 0, 80, 630, 920, .19)
	case "start":
		run(stSaw, 58, 190, .16, 60, 67, 72, 76, 79)
		sweep(stSine, 70, 340, 190, 530, .10)
	case "shoot":
		sweep(stSine, 0, 92, 1090, 130, .128)
		sweep(stSaw, 0, 133, 475, 82, .082)
		sweep(stNoise, 0, 34, 0, 0, .053)
	case "explode":
		sweep(stAir, 0, 510, 635, 32, .31)
		sweep(stBass, 0, 362, 125, 31, .215)
		sweep(stAir, 47, 315, 170, 44, .173)
	case "ring":
		sweep(stAir, 0, 285, 680, 40, .113)
		sweep(stSine, 0, 252, 270, 840, .113)
		run(stBell, 54, 435, .152, 74, 81, 86)
	case "star":
		if s.clock-s.lastStar > stRate*3/4 {
			s.pitch = 0
		}
		n := [5]int{76, 79, 81, 84, 86}[s.pitch]
		s.pitch, s.lastStar = (s.pitch+1)%5, s.clock
		run(stBell, 48, 209, .19, n, n+7)
	case "package":
		run(stBell, 62, 265, .23, 67, 72, 76, 84)
		sweep(stBass, 0, 180, 170, 98, .16)
	case "hit":
		sweep(stNoise, 0, 226, 0, 0, .23)
		sweep(stSaw, 0, 332, 270, 41, .24)
		sweep(stBass, 74, 304, 145, 38, .13)
	case "shield":
		run(stSine, 42, 382, .135, 67, 74, 79, 83, 86)
		sweep(stBell, 0, 320, 285, 760, .12)
	case "boost":
		sweep(stNoise, 0, 470, 0, 0, .10)
		sweep(stSaw, 0, 490, 105, 570, .165)
		sweep(stSine, 70, 420, 226, 1120, .107)
	case "level":
		run(stSaw, 86, 250, .155, 67, 72, 76, 79)
		run(stBell, 86, 390, .119, 79, 84, 88, 91)
	case "win":
		run(stSaw, 112, 456, .154, 60, 64, 67, 72, 76, 79, 84)
		run(stBass, 224, 634, .16, 48, 53, 55, 60)
		run(stBell, 224, 750, .099, 72, 76, 79, 84)
	case "lose":
		run(stBass, 210, 580, .18, 55, 53, 51, 48)
		run(stBell, 210, 721, .165, 74, 72, 67, 63)
	case "pause":
		run(stBell, 85, 225, .175, 76, 69)
	case "resume":
		run(stBell, 85, 225, .175, 69, 76)
	}
}

// Render 覆写整个缓冲区，输出 22050 Hz、16 位有符号单声道 PCM。
// 声部数组密排，删除时用末项补空。渲染循环不分配内存。
func (s *Soundtrack) Render(samples []int16) {
	if s.mode == "" {
		clear(samples)
		return
	}
	feedback, wet := .31, .22
	if s.mode == "intro" {
		feedback, wet = .409, .34
	}
	playing := s.mode == "menu" || s.mode == "game"
	for i := range samples {
		if playing {
			if s.untilBeat == 0 {
				s.nextBeat()
			}
			s.untilBeat--
		}
		var mix float64
		for j := 0; j < s.active; {
			v := &s.voices[j]
			if v.age >= v.duration {
				s.active--
				*v = s.voices[s.active]
				continue
			}
			j++
			v.age++
			if v.age <= 0 {
				continue
			}
			// 起音平滑过渡，平方衰减。短音使用 4 毫秒起音，长音分别指定。
			amp := v.level
			if v.age < v.attack {
				x := float64(v.age) / float64(v.attack)
				amp *= x * x * (3 - 2*x)
			} else {
				life := float64(v.duration-v.age) / float64(v.duration-v.attack)
				amp *= life * life
			}
			if v.fade > 0 {
				amp *= float64(v.fade) / (stRate / 100)
				v.fade--
				if v.fade == 0 {
					v.age = v.duration
				}
			}
			if v.wave >= stNoise {
				s.random = s.random*1664525 + 1013904223
				noise := float64(int32(s.random)) / 2147483648
				if v.wave == stAir {
					v.filtered += (noise - v.filtered) * v.delta / stTableSize * 16
					noise = v.filtered
					v.delta += v.glide
				}
				mix += amp * noise
			} else {
				mix += amp * stWaves[v.wave][int(v.phase)]
				v.phase += v.delta
				if v.phase >= stTableSize {
					v.phase -= stTableSize
				}
				v.delta += v.glide
			}
		}
		mix += wet * s.room.reflect(mix, feedback)
		// 多个音效同时触发时平滑限幅，避免整数溢出。
		if mix > .75 {
			mix = 1 - .25/(1+4*(mix-.75))
		} else if mix < -.75 {
			mix = -1 + .25/(1-4*(mix+.75))
		}
		samples[i] = int16(mix * 32767)
	}
	s.clock += int64(len(samples))
}
