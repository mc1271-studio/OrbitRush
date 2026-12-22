package main

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

type raceEnvelope struct {
	Type    string      `json:"type"`
	ID      string      `json:"id,omitempty"`
	Players []PilotInfo `json:"players,omitempty"`
	Seconds int         `json:"seconds,omitempty"`
	State   RaceState   `json:"state"`
	Ts      int64       `json:"ts,omitempty"`
}
type rival struct {
	PilotInfo
	aim, show  RaceState
	seen, left bool
}
type openRace struct {
	cancel           context.CancelFunc
	incoming         chan raceEnvelope
	outgoing         chan RaceState
	seconds, ms      int
	roster           []rival
	started, offline bool
}

func (g *Game) closeOnline() {
	if a := g.netRace; a != nil && a.cancel != nil {
		a.cancel()
	}
	g.netRace = nil
}
func (g *Game) findRace() {
	if !g.logged() {
		g.notify("needLogin")
		return
	}
	g.closeOnline()
	g.disconnect()
	ctx, cancel := context.WithCancel(context.Background())
	a := &openRace{cancel: cancel, incoming: make(chan raceEnvelope, 180), outgoing: make(chan RaceState, 1), seconds: -1}
	g.netRace = a
	g.enterDesk(SearchPage)
	endpoint := fmt.Sprintf("%s/v1/race?level=%d&difficulty=%d&region=%s", strings.Replace(serviceOrigin, "http", "ws", 1), g.Level, g.Difficulty, regions[g.desk.region])
	go runSocket(ctx, a, endpoint, g.desk.token)
}

// A single writer and a single reader. Only the game loop mutates the roster.
func runSocket(ctx context.Context, a *openRace, endpoint, token string) {
	inner, stop := context.WithCancel(ctx)
	defer stop()
	defer func() {
		select {
		case a.incoming <- raceEnvelope{Type: "closed"}:
		case <-ctx.Done():
		}
	}()
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second, Proxy: http.ProxyFromEnvironment}
	c, resp, err := dialer.DialContext(inner, endpoint, http.Header{"Authorization": {"Bearer " + token}})
	if err != nil {
		if resp != nil {
			resp.Body.Close()
		}
		return
	}
	defer c.Close()
	c.SetReadLimit(16384)
	go func() {
		defer stop()
		for {
			_ = c.SetReadDeadline(time.Now().Add(18 * time.Second))
			var ev raceEnvelope
			if c.ReadJSON(&ev) != nil {
				return
			}
			select {
			case a.incoming <- ev:
			case <-inner.Done():
				return
			}
		}
	}()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		var msg raceEnvelope
		select {
		case <-inner.Done():
			return
		case <-ticker.C:
			msg = raceEnvelope{Type: "ping", Ts: time.Now().UnixMilli()}
		case state := <-a.outgoing:
			msg = raceEnvelope{Type: "state", State: state}
		}
		_ = c.SetWriteDeadline(time.Now().Add(4 * time.Second))
		if c.WriteJSON(msg) != nil {
			return
		}
	}
}
func (g *Game) localSnapshot() RaceState {
	r := &g.run
	return RaceState{X: r.Player.X, Y: r.Player.Y, Distance: r.Distance, HP: max(0, r.HP), Hits: r.Hits, Score: r.Score, Plane: g.Plane, Paint: g.Paint, Done: g.scene == Result, Win: r.Win}
}
func (g *Game) sendOnline() {
	a := g.netRace
	if a == nil || !a.started || a.offline {
		return
	}
	// Supersede an unsent position instead of queueing an increasingly stale trail.
	select {
	case <-a.outgoing:
	default:
	}
	a.outgoing <- g.localSnapshot()
}
func (g *Game) pollOnline() {
	a := g.netRace
	for k := 0; k < 180; k++ {
		select {
		case ev := <-a.incoming:
			switch ev.Type {
			case "closed":
				if g.scene == SearchPage {
					g.closeOnline()
					g.enterDesk(WorldPage)
					g.notify("unavailable")
					return
				}
				a.offline = true
				g.notify("lost")
			case "pong":
				if n := time.Now().UnixMilli() - ev.Ts; n >= 0 && n < 60000 {
					a.ms = int(n)
				}
			case "lobby", "start":
				if a.started || g.scene != SearchPage || len(ev.Players) > 8 {
					continue
				}
				roster := make([]rival, 0, 8)
				me := false
				for _, p := range ev.Players {
					if !validID.MatchString(p.ID) || p.Avatar < 0 || p.Avatar > 11 || !validName(p.Name) {
						continue
					}
					if p.ID == g.desk.user.ID {
						me = true
					}
					roster = append(roster, rival{PilotInfo: p})
				}
				if !me {
					continue
				}
				a.roster = roster
				a.seconds = ev.Seconds
				if ev.Type == "start" {
					a.started = true
					g.mode = Duel
					g.desk.recent = nil
					for _, r := range a.roster {
						if r.ID != g.desk.user.ID {
							g.desk.recent = append(g.desk.recent, r.PilotInfo)
						}
					}
					g.start()
					g.sendOnline()
				}
			case "state", "left":
				if !a.started || ev.ID == g.desk.user.ID || !validSnapshot(ev.State) {
					continue
				}
				for i := range a.roster {
					p := &a.roster[i]
					if p.ID != ev.ID {
						continue
					}
					if ev.Type == "left" {
						p.left = true
						continue
					}
					p.aim = ev.State
					if !p.seen {
						p.show = p.aim
						p.seen = true
					}
				}
			}
		default:
			k = 180
		}
	}
	for i := range a.roster {
		p := &a.roster[i]
		if p.ID == g.desk.user.ID {
			p.show = g.localSnapshot()
			p.aim = p.show
			p.seen = true
			continue
		}
		if !p.seen {
			continue
		}
		old := p.show
		p.show = p.aim
		p.show.X = old.X + (p.aim.X-old.X)*.26
		p.show.Y = old.Y + (p.aim.Y-old.Y)*.26
		p.show.Distance = old.Distance + (p.aim.Distance-old.Distance)*.28
	}
}
func (g *Game) renderRivals() {
	r, e := &g.run, &g.e
	for j, p := range g.netRace.roster {
		if !p.seen || p.left || p.show.Done || p.ID == g.desk.user.ID {
			continue
		}
		enemy := p.show
		g.art.prepareFleet(enemy.Plane, enemy.Paint)
		d := clamp(enemy.Distance-r.Distance, -5, 90)
		side := float64(j%4) - 1.5
		place := V{enemy.X + side*2.7, enemy.Y + .85 + float64(j/4)*1.7, r.Distance + 10 + d + float64(j/4)*3}
		e.mesh(g.art.fleet[enemy.Plane][enemy.Paint], pose(place, 0, .04, 0), .56)
		e.glow(place.add(V{0, .8, 0}), 1.55, 1, .55, themes[j%6])
	}
}
func (g *Game) drawRoom() {
	u, a := &g.ui, g.netRace
	if a == nil {
		return
	}
	label := g.t("busy")
	if len(a.roster) > 0 {
		label = fmt.Sprintf("%s    %d / 8", g.t("players"), len(a.roster))
	}
	if a.seconds >= 0 {
		label += fmt.Sprintf("      /      %d s", a.seconds)
	}
	u.fit(640, 182, 23, 790, cyan, label, 0)
	for i, p := range a.roster {
		x, y := 205+(i%2)*444, 226+(i/2)*76
		u.tile(x, y, 421, 63, 12, ink, 225)
		u.pilotIcon(x+39, y+31, 21, p.Avatar)
		c := uint32(white)
		if p.ID == g.desk.user.ID {
			c = cyan
		}
		u.fit(x+85, y+31, 21, 310, c, p.Name, -1)
	}
	if a.ms > 0 {
		u.center(640, 544, 18, muted, fmt.Sprintf("%d ms", a.ms))
	}
}
func (g *Game) drawStandings(final bool) {
	u, a := &g.ui, g.netRace
	row := append([]rival{}, a.roster...)
	for i := range row {
		if row[i].ID == g.desk.user.ID {
			row[i].show = g.localSnapshot()
		}
	}
	sort.SliceStable(row, func(i, j int) bool {
		x, y := row[i].show, row[j].show
		if x.Win != y.Win {
			return x.Win
		}
		if x.Score != y.Score {
			return x.Score > y.Score
		}
		return row[i].ID < row[j].ID
	})
	x, y, w, h := 32, 111, 246, 28
	if final {
		x, y, w, h = 281, 76, 718, 42
		u.tile(x-18, y-15, w+36, 540, 20, ink, 238)
	}
	u.tile(x, y, w, h*(1+len(row))+6, 8, ink, 206)
	title := g.t("onlineRank")
	if a.offline {
		title = g.t("hudDisconnected")
	}
	u.fit(x+14, y+h/2, 16, w-113, cyan, title, -1)
	if !final {
		u.right(x+w-13, y+h/2, 14, muted, fmt.Sprintf("%d ms", a.ms))
	} else {
		u.right(x+w-13, y+h/2, 17, amber, fmt.Sprintf("+%d G", g.run.Reward))
	}
	for i, p := range row {
		cy := y + h*(i+1) + h/2
		c := uint32(white)
		if p.ID == g.desk.user.ID {
			c = cyan
		}
		u.pilotIcon(x+21, cy, h/3, p.Avatar)
		u.fit(x+43, cy, h/2, w-124, c, fmt.Sprintf("%d   %s", i+1, p.Name), -1)
		score := fmt.Sprintf("%06d", p.show.Score)
		if p.left && !p.show.Done {
			score = "--"
		} else if p.show.Done {
			if p.show.Win {
				c = 0x77ffba
			} else {
				c = amber
			}
		} else if final {
			score = "..."
		}
		u.right(x+w-10, cy, 16, c, score)
	}
}
