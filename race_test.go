package main

import (
	"errors"
	"image"
	"net"
	"slices"
	"testing"
	"time"
)

// 用和玩家相同的按键流程选择加入房间，不依赖按钮顺序和具体语言。
func enterGuestFields(t *testing.T, g *Game) {
	t.Helper()
	g.openLobby()
	for i, b := range g.buttons() {
		if b.label == g.t("join") {
			g.selected = i
			g.Update(press(13))
			break
		}
	}
	if g.room != 2 || g.selected != 0 {
		t.Fatalf("join form missing: room=%d selection=%d", g.room, g.selected)
	}
	for _, r := range "127.0.0.1" {
		key := int(r)
		if r == '.' {
			key = 190
		}
		g.Update(press(key))
	}
	if g.ip != "127.0.0.1" {
		t.Fatalf("bad address entry %q", g.ip)
	}
	g.Update(press(13))
	if g.selected != 1 {
		t.Fatal("expected PIN entry")
	}
}
func TestLobbyJoinFields(t *testing.T) {
	for lang, name := range languages {
		t.Run(name, func(t *testing.T) { checkLobbyFields(t, lang) })
	}
}
func checkLobbyFields(t *testing.T, lang int) {
	g := newTestGame()
	g.Lang = lang
	defer g.disconnect()
	enterGuestFields(t, g)
	// 包含前导零、数字小键盘和第 5 位溢出。
	for _, key := range []int{'0', 96, 97, '3', '9'} {
		g.Update(press(key))
	}
	if g.pin != "0013" {
		t.Fatalf("four digits: %q", g.pin)
	}
	g.Update(press(8))
	g.Update(press('7'))
	if g.pin != "0017" {
		t.Fatalf("backspace correction: %q", g.pin)
	}
	g.Update(press(46))
	if g.pin != "" {
		t.Fatal("delete should clear PIN field")
	}
	g.Update(press('1'))
	g.Update(press(13))
	g.Update(press(13))
	if g.link != nil || g.room != 2 || g.noticeTime == 0 {
		t.Fatal("incomplete code should not connect")
	}
	g.Update(press(27))
	if g.room != 0 || g.scene != Network {
		t.Fatal("escape should leave join form")
	}
}
func waitRace(t *testing.T, h, g *Game, ok func() bool) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		h.pollRace()
		g.pollRace()
		if ok() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("duel timed out: scenes %d/%d, status %v/%v, peer snapshots %+v/%+v", h.scene, g.scene, h.lost, g.lost, h.peer, g.peer)
}
func checkGhost(t *testing.T, h *Game) {
	t.Helper()
	// 同一个相机、同一帧各渲染一次，检查对方飞船确实写入深度缓冲。
	h.e.resize(720)
	blank := image.NewRGBA(h.e.out.Bounds())
	render := func(visible bool) {
		h.e.begin(blank, pose(V{0, 3.75, -16.5}, 0, 0, 0), 678, 640, 343, h.Level)
		h.peerReady = visible
		h.renderExtraWorld()
	}
	render(false)
	depth := slices.Clone(h.e.depth)
	render(true)
	changed := 0
	for j, d := range depth {
		if h.e.depth[j] != d {
			changed++
		}
	}
	if changed < 80 || len(h.art.fleet[h.peer.Plane][h.peer.Paint]) == 0 {
		t.Fatalf("missing rival model, only %d changed pixels", changed)
	}
}
func TestDuelLoopback(t *testing.T) {
	host, guest := newTestGame(), newTestGame()
	defer host.disconnect()
	defer guest.disconnect()
	host.openLobby()
	cfg := RaceConfig{3, 1}
	// 主机只绑定回环地址，整个测试不会打开任何外部网卡端口。
	l, err := hostAt("127.0.0.1", cfg)
	if err != nil {
		var op *net.OpError
		if errors.As(err, &op) {
			t.Skipf("loopback port unavailable: %v", err)
		}
		t.Fatal(err)
	}
	if len(l.Code) != 4 || l.Address != "127.0.0.1" {
		l.Close()
		t.Fatalf("wrong host identity: %s %s", l.Code, l.Address)
	}
	host.link = l
	host.room = 1
	guest.Plane = 5
	guest.Paint = 5
	guest.Unlocked[5] = true
	guest.Colors[5] = true
	enterGuestFields(t, guest)
	for _, r := range l.Code {
		guest.Update(press(int(r)))
	}
	guest.Update(press(13))
	if guest.selected != 2 || guest.pin != l.Code {
		t.Fatal("PIN entry did not enable connect")
	}
	guest.Update(press(13))
	waitRace(t, host, guest, func() bool { return host.scene == Flight && guest.scene == Flight && host.peerReady && guest.peerReady })
	for _, g := range []*Game{host, guest} {
		if g.Level != cfg.Level || g.Difficulty != cfg.Difficulty || g.mode != Duel {
			t.Fatal("host settings not applied")
		}
	}
	if host.peer.Plane != guest.Plane || host.peer.Paint != guest.Paint || guest.peer.HP != host.run.HP {
		t.Fatal("initial snapshot mismatch")
	}
	checkGhost(t, host)
	for i := 0; i < 240; i++ {
		host.Update(pilot(&host.run))
		guest.Update(Input{})
	}
	waitRace(t, host, guest, func() bool { return host.peer.Distance > 0 && guest.peer.Distance > 0 })
	for i := 0; i < 6000 && (host.scene != Result || guest.scene != Result); i++ {
		if host.scene == Flight {
			host.Update(pilot(&host.run))
		}
		if guest.scene == Flight {
			guest.Update(Input{})
		}
	}
	if host.scene != Result || guest.scene != Result || !host.run.Win || guest.run.Win {
		t.Fatal("expected pilot to win and idle guest to lose")
	}
	waitRace(t, host, guest, func() bool { return host.peer.Done && guest.peer.Done })
	if host.duelResult() != host.t("won") || guest.duelResult() != guest.t("lostRace") || guest.peer.Score != host.run.Score || host.peer.Score != guest.run.Score {
		t.Fatal("final results differ between games")
	}
	if host.stats().Runs != 0 || guest.stats().Runs != 0 {
		t.Fatal("duel touched campaign runs")
	}
	guest.enter(Home)
	waitRace(t, host, guest, func() bool { return host.link == nil })
	if host.lost || host.duelResult() != host.t("won") {
		t.Fatal("leaving after results erased the winner")
	}
}
func TestDuelDisconnect(t *testing.T) {
	// 一个玩家中途离开，另一侧应收到断线状态并仍可返回菜单。
	h, g := newTestGame(), newTestGame()
	h.openLobby()
	g.openLobby()
	defer h.disconnect()
	defer g.disconnect()
	h.link = newLink("127.0.0.1", "1234")
	g.link = newLink("127.0.0.1", "1234")
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	for i, v := range []*Game{h, g} {
		c := []net.Conn{a, b}[i]
		go func(link *Link) { defer link.failed(); link.play(c, RaceConfig{1, 2}) }(v.link)
	}
	waitRace(t, h, g, func() bool { return h.peerReady && g.peerReady })
	g.enter(Home)
	waitRace(t, h, g, func() bool { return h.lost && h.link == nil })
	if h.duelResult() != h.t("lost") {
		t.Fatal("in-flight disconnect was not reported")
	}
	h.enter(Home)
	if h.peerReady || h.lost || h.mode != Campaign {
		t.Fatal("incomplete lobby cleanup")
	}
}

// 在点击创建之前，切换网卡只更新选项，不创建连接。
func TestLobbyAddressPicker(t *testing.T) {
	g := newTestGame()
	g.openLobby()
	defer g.disconnect()
	if len(g.addresses) == 0 || g.addresses[len(g.addresses)-1] != "127.0.0.1" {
		t.Fatal("missing local option")
	}
	for i := range g.addresses {
		if g.adapter != i || g.link != nil {
			t.Fatal("wrong adapter or connection opened too early")
		}
		g.selected = 4
		g.Update(press(13))
	}
	if g.adapter != 0 || g.link != nil {
		t.Fatal("failed to cycle through local interfaces")
	}
}
