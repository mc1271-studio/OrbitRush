package main

// 双人局域网竞速。双方独立运行游戏，仅交换用于显示的飞行快照。
// 不查询公网地址、不广播、不扫描网络。四位房间码只用于房间配对，
// 传输不加密、成绩不经过权威服务器校验，请仅与可信局域网中的朋友联机。
import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"
)

const lanPort = "31271"
const raceMagic = "OR02"

type RaceConfig struct{ Level, Difficulty int }
type RaceState struct {
	X, Y, Distance                float64
	HP, Hits, Score, Plane, Paint int
	Done, Win                     bool
}
type NetEvent struct {
	Kind   string
	Config RaceConfig
	State  RaceState
}
type Link struct {
	Code, Address string
	Events        chan NetEvent
	out           chan RaceState
	ctx           context.Context
	cancel        context.CancelFunc
	listener      net.Listener
	once          sync.Once
}

func validRace(c RaceConfig) bool {
	return c.Level >= 0 && c.Level < 6 && c.Difficulty >= 0 && c.Difficulty < 3
}
func validSnapshot(s RaceState) bool {
	// 正向区间判断同时拒绝 NaN 和无穷值，避免非法索引或极端坐标进入渲染器。
	return s.X >= -50 && s.X <= 50 && s.Y >= -50 && s.Y <= 50 && s.Distance >= 0 && s.Distance <= 1e7 &&
		s.HP >= 0 && s.HP <= 100 && s.Hits >= 0 && s.Hits <= 65535 && s.Score >= 0 && s.Score <= 100000000 &&
		s.Plane >= 0 && s.Plane < fleetCount && s.Paint >= 0 && s.Paint < paintCount
}
func lanIP(ip string) bool {
	a, err := netip.ParseAddr(ip)
	return err == nil && a.Is4() && (a.IsPrivate() || a.IsLoopback())
}

// 默认优先使用可广播的家庭网络，再列出其它活动网卡和回环地址。
func localRoomIPs() []string {
	ranks := make(map[string]int)
	interfaces, _ := net.Interfaces()
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		list, _ := iface.Addrs()
		for _, a := range list {
			p, err := netip.ParsePrefix(a.String())
			if err != nil {
				continue
			}
			ip := p.Addr()
			if !ip.Is4() || !ip.IsPrivate() {
				continue
			}
			score := 0
			if iface.Flags&net.FlagBroadcast != 0 {
				score += 3
			}
			if iface.Flags&net.FlagPointToPoint == 0 {
				score += 2
			}
			if ip.As4()[0] == 192 {
				score++
			}
			key := ip.String()
			ranks[key] = max(score, ranks[key])
		}
	}
	ips := make([]string, 0, len(ranks)+1)
	for addr := range ranks {
		ips = append(ips, addr)
	}
	slices.Sort(ips)
	slices.SortStableFunc(ips, func(a, b string) int { return ranks[b] - ranks[a] })
	return append(ips, "127.0.0.1")
}
func roomAddress() string { return localRoomIPs()[0] }
func newLink(ip, code string) *Link {
	ctx, cancel := context.WithCancel(context.Background())
	return &Link{Address: ip, Code: code, Events: make(chan NetEvent, 64), out: make(chan RaceState, 1), ctx: ctx, cancel: cancel}
}
func hostLink(config RaceConfig) (*Link, error) {
	return hostAt(roomAddress(), config)
}
func hostAt(ip string, config RaceConfig) (*Link, error) {
	if !lanIP(ip) || !slices.Contains(localRoomIPs(), ip) {
		return nil, errors.New("no matching local IPv4 interface")
	}
	if !validRace(config) {
		return nil, errors.New("invalid race configuration")
	}
	n, err := rand.Int(rand.Reader, big.NewInt(10000))
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp4", net.JoinHostPort(ip, lanPort))
	if err != nil {
		return nil, err
	}
	l := newLink(ip, fmt.Sprintf("%04d", n.Int64()))
	l.listener = ln
	go l.accept(config)
	return l, nil
}
func joinLink(ip, code string) (*Link, error) {
	if !lanIP(ip) || len(code) != 4 {
		return nil, errors.New("invalid LAN address or room code")
	}
	for i := range code {
		if code[i] < '0' || code[i] > '9' {
			return nil, errors.New("invalid room code")
		}
	}
	l := newLink(ip, code)
	go l.connect(lanPort)
	return l, nil
}
func (l *Link) Close() {
	if l == nil {
		return
	}
	l.once.Do(func() {
		l.cancel()
		if l.listener != nil {
			l.listener.Close()
		}
	})
}
func (l *Link) Send(s RaceState) {
	if l == nil || l.ctx.Err() != nil || !validSnapshot(s) {
		return
	}
	// 网络变慢时丢弃过期快照，不阻塞主循环。
	select {
	case l.out <- s:
		return
	default:
	}
	select {
	case <-l.out:
	default:
	}
	select {
	case l.out <- s:
	default:
	}
}
func (l *Link) failed() {
	if l.ctx.Err() == nil {
		select {
		case l.Events <- NetEvent{Kind: "error"}:
		default:
		}
	}
	l.Close()
}
func (l *Link) accept(cfg RaceConfig) {
	defer l.failed()
	for {
		c, err := l.listener.Accept()
		if err != nil {
			return
		}
		peer, _, err := net.SplitHostPort(c.RemoteAddr().String())
		if err != nil || !lanIP(peer) {
			c.Close()
			continue
		}
		stop := context.AfterFunc(l.ctx, func() { c.Close() })
		if l.hostHello(c, cfg) {
			l.listener.Close()
			l.play(c, cfg)
			stop()
			c.Close()
			return
		}
		stop()
		c.Close()
		// 无效配对只影响本次连接，原房间继续等待。
		select {
		case <-l.ctx.Done():
			return
		case <-time.After(220 * time.Millisecond):
		}
	}
}
func (l *Link) connect(port string) {
	defer l.failed()
	d := net.Dialer{Timeout: 5 * time.Second}
	c, err := d.DialContext(l.ctx, "tcp4", net.JoinHostPort(l.Address, port))
	if err != nil {
		return
	}
	defer c.Close()
	stop := context.AfterFunc(l.ctx, func() { c.Close() })
	defer stop()
	cfg, ok := l.joinHello(c)
	if ok {
		l.play(c, cfg)
	}
}
func (l *Link) hostHello(c net.Conn, cfg RaceConfig) bool {
	c.SetDeadline(time.Now().Add(3 * time.Second))
	var msg [8]byte
	if _, err := io.ReadFull(c, msg[:]); err != nil || string(msg[:]) != raceMagic+l.Code {
		return false
	}
	msg[4], msg[5] = byte(cfg.Level), byte(cfg.Difficulty)
	_, err := c.Write(msg[:6])
	return err == nil
}
func (l *Link) joinHello(c net.Conn) (RaceConfig, bool) {
	c.SetDeadline(time.Now().Add(4 * time.Second))
	var msg [6]byte
	if _, err := io.WriteString(c, raceMagic+l.Code); err != nil {
		return RaceConfig{}, false
	}
	if _, err := io.ReadFull(c, msg[:]); err != nil || string(msg[:4]) != raceMagic {
		return RaceConfig{}, false
	}
	cfg := RaceConfig{int(msg[4]), int(msg[5])}
	return cfg, validRace(cfg)
}

// 固定长度状态包。首字节 0 是保活包，1 是飞行快照。
type racePacket [35]byte

func packState(s RaceState) (p racePacket) {
	p[0] = 1
	binary.LittleEndian.PutUint64(p[1:9], math.Float64bits(s.X))
	binary.LittleEndian.PutUint64(p[9:17], math.Float64bits(s.Y))
	binary.LittleEndian.PutUint64(p[17:25], math.Float64bits(s.Distance))
	p[25] = byte(s.HP)
	binary.LittleEndian.PutUint16(p[26:28], uint16(s.Hits))
	binary.LittleEndian.PutUint32(p[28:32], uint32(s.Score))
	p[32], p[33] = byte(s.Plane), byte(s.Paint)
	if s.Done {
		p[34] |= 1
	}
	if s.Win {
		p[34] |= 2
	}
	return p
}
func (p *racePacket) state() (RaceState, bool) {
	s := RaceState{
		X:        math.Float64frombits(binary.LittleEndian.Uint64(p[1:9])),
		Y:        math.Float64frombits(binary.LittleEndian.Uint64(p[9:17])),
		Distance: math.Float64frombits(binary.LittleEndian.Uint64(p[17:25])),
		HP:       int(p[25]), Hits: int(binary.LittleEndian.Uint16(p[26:28])), Score: int(binary.LittleEndian.Uint32(p[28:32])),
		Plane: int(p[32]), Paint: int(p[33]), Done: p[34]&1 != 0, Win: p[34]&2 != 0}
	return s, p[0] == 1 && p[34] <= 3 && validSnapshot(s)
}
func (l *Link) writeStates(c net.Conn) {
	defer c.Close()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		var p racePacket
		select {
		case <-l.ctx.Done():
			return
		case <-ticker.C:
		case s := <-l.out:
			p = packState(s)
		}
		c.SetWriteDeadline(time.Now().Add(4 * time.Second))
		if _, err := c.Write(p[:]); err != nil {
			return
		}
	}
}
func (l *Link) play(c net.Conn, cfg RaceConfig) {
	if l.ctx.Err() != nil {
		return
	}
	l.Events <- NetEvent{Kind: "start", Config: cfg}
	go l.writeStates(c)
	// 防止异常对端造成无限堆积。给结算和断线通知保留队列位置。
	defer c.Close()
	var p racePacket
	final := false
	for {
		c.SetReadDeadline(time.Now().Add(10 * time.Second))
		if _, err := io.ReadFull(c, p[:]); err != nil {
			return
		}
		if p[0] == 0 {
			continue
		}
		s, ok := p.state()
		if !ok {
			return
		}
		if final {
			continue
		}
		if s.Done || len(l.Events) < cap(l.Events)-2 {
			l.Events <- NetEvent{Kind: "peer", State: s}
		}
		final = s.Done
	}
}
