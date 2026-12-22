package main

import (
	"math"
	"net"
	"strconv"
	"testing"
	"time"
)

func raceEvent(t *testing.T, l *Link, want string) NetEvent {
	t.Helper()
	select {
	case event := <-l.Events:
		if event.Kind != want {
			t.Fatalf("want %s event, got %+v", want, event)
		}
		return event
	case <-time.After(5 * time.Second):
		t.Fatalf("timeout for %s", want)
	}
	return NetEvent{}
}

func TestAddressAndStates(t *testing.T) {
	for _, a := range []string{"192.168.0.17", "10.0.0.175", "172.16.1.1", "172.31.255.15", "127.0.0.1"} {
		if !lanIP(a) {
			t.Fatalf("unexpected LAN rejection: %s", a)
		}
	}
	for _, a := range []string{"0.0.0.0", "::1", "::ffff:192.168.0.1", "169.254.1.3", "8.8.8.8", "192.168.0.7:80", "172.15.0.1", "172.32.0.1", "localhost", "127.1", "10.0.0.400"} {
		if _, err := joinLink(a, "0123"); err == nil {
			t.Fatalf("accepted invalid address: %s", a)
		}
	}
	for _, code := range []string{"123", "", "-123", "1.22", "12345"} {
		if _, err := joinLink("127.0.0.1", code); err == nil {
			t.Fatalf("accepted code %q", code)
		}
	}
	for _, s := range []RaceState{{Plane: fleetCount}, {Paint: paintCount}, {HP: -5}, {Score: 2000000000}, {Hits: -1}, {X: math.NaN()}, {Distance: math.Inf(1)}, {Y: math.Inf(-1)}} {
		if validSnapshot(s) {
			t.Fatalf("invalid snapshot accepted: %+v", s)
		}
	}
	for _, cfg := range []RaceConfig{{-1, 0}, {0, 3}, {6, 2}} {
		if validRace(cfg) {
			t.Fatalf("invalid race config: %+v", cfg)
		}
	}
	for _, s := range []RaceState{{Plane: fleetCount}, {Paint: paintCount}, {X: math.Inf(1)}, {Distance: math.NaN()}} {
		packet := packState(s)
		if _, ok := packet.state(); ok {
			t.Fatalf("invalid incoming snapshot: %+v", s)
		}
	}
}
func checkSnapshots(t *testing.T, host, guest *Link, cfg RaceConfig) {
	t.Helper()
	if raceEvent(t, host, "start").Config != cfg || raceEvent(t, guest, "start").Config != cfg {
		t.Fatal("wrong startup configuration")
	}
	a := RaceState{X: -3.001, Y: 4.68, Distance: 130, Score: 2208, HP: 8, Hits: 12, Plane: fleetCount - 1, Paint: paintCount - 1}
	b := RaceState{X: 4.1, Y: -6.1, Distance: 1474.221, Score: 27800, HP: 2, Hits: 19, Plane: 3, Paint: 4, Done: true, Win: true}
	host.Send(a)
	guest.Send(b)
	if raceEvent(t, guest, "peer").State != a || raceEvent(t, host, "peer").State != b {
		t.Fatal("snapshot changed in flight")
	}
	a.Done = true
	a.HP = 0
	host.Send(a)
	if raceEvent(t, guest, "peer").State != a {
		t.Fatal("final snapshot lost")
	}
	guest.Close()
	guest.Close()
	raceEvent(t, host, "error")
}
func TestRacePipe(t *testing.T) {
	// 内存管道测试不需要网络权限。
	host, guest := newLink("127.0.0.1", "0017"), newLink("127.0.0.1", "0017")
	defer host.Close()
	defer guest.Close()
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	cfg := RaceConfig{5, 2}
	go func() {
		defer host.failed()
		if host.hostHello(a, cfg) {
			host.play(a, cfg)
		}
	}()
	go func() {
		defer guest.failed()
		if c, ok := guest.joinHello(b); ok {
			guest.play(b, c)
		}
	}()
	checkSnapshots(t, host, guest, cfg)
}
func TestRaceTCP(t *testing.T) {
	// 仅在回环地址选择临时端口。错误房间码不能占用房间。
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skipf("loopback unavailable: %v", err)
	}
	defer ln.Close()
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	cfg := RaceConfig{4, 1}
	host := newLink("127.0.0.1", "0051")
	host.listener = ln
	defer host.Close()
	go host.accept(cfg)
	wrong := newLink("127.0.0.1", "0000")
	defer wrong.Close()
	go wrong.connect(port)
	raceEvent(t, wrong, "error")
	guest := newLink("127.0.0.1", "0051")
	defer guest.Close()
	go guest.connect(port)
	checkSnapshots(t, host, guest, cfg)
}
func TestRaceCongestion(t *testing.T) {
	l := newLink("127.0.0.1", "9999")
	defer l.Close()
	for i := 0; i < 10000; i++ {
		l.Send(RaceState{Score: i})
	}
	if s := <-l.out; s.Score != 9999 {
		t.Fatalf("stale snapshot: %+v", s)
	}
}

func TestLocalRoomIPs(t *testing.T) {
	ips := localRoomIPs()
	if len(ips) == 0 || ips[len(ips)-1] != "127.0.0.1" {
		t.Fatalf("invalid address list: %v", ips)
	}
	seen := make(map[string]bool)
	for _, ip := range ips {
		if !lanIP(ip) || seen[ip] {
			t.Fatalf("duplicate or invalid address %q", ip)
		}
		seen[ip] = true
	}
	for _, ip := range []string{"0.0.0.0", "127.0.0.2", "::1", "example.org"} {
		if l, err := hostAt(ip, RaceConfig{0, 0}); err == nil {
			l.Close()
			t.Fatalf("unexpected binding to %q", ip)
		}
	}
}
