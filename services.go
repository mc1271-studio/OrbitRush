package main

import (
	"context"
	"time"
)

// Only explicit online actions query health. Offline boot, guest play and LAN
// make no public requests. Health is anonymous, even for a signed-in pilot.
type ServiceFlags struct {
	OK        bool `json:"ok"`
	Orbit     bool `json:"orbit"`
	Email     bool `json:"email"`
	Google    bool `json:"google"`
	Microsoft bool `json:"microsoft"`
	Feedback  bool `json:"feedback"`
}

func checkServices(ctx context.Context) (ServiceFlags, string) {
	ctx, stop := context.WithTimeout(ctx, 6*time.Second)
	defer stop()
	r, f := cloudRequest(ctx, "GET", "health", "", nil)
	if f != "" || !r.OK {
		return ServiceFlags{}, "unavailable"
	}
	return r.ServiceFlags, ""
}

// Keep email, codes, and suggestion text on the PC pending a successful
// provider check. Always re-check so operators can enable services live.
func checkProvider(ctx context.Context, kind string, body any) (ServiceFlags, string) {
	if kind != "oauth" && kind != "sendCode" && kind != "login" && kind != "feedback" && kind != "health" {
		return ServiceFlags{}, ""
	}
	s, err := checkServices(ctx)
	if err != "" {
		return s, err
	}
	var allowed bool
	switch kind {
	case "health":
		return s, ""
	case "login", "sendCode":
		allowed = s.Email
	case "feedback":
		allowed = s.Feedback
	case "oauth":
		data, _ := body.(map[string]string)
		allowed = data["provider"] == "google" && s.Google || data["provider"] == "microsoft" && s.Microsoft
	}
	if !allowed {
		return s, "providerOff"
	}
	return s, ""
}

func (g *Game) checkConnection() {
	g.request("health", "GET", "health", nil)
}
func (g *Game) drawServices() {
	u, t, s := &g.ui, g.t, g.desk.services
	c := uint32(cyan)
	if !s.OK {
		c = amber
	}
	u.fit(640, 186, 19, 565, c, serviceOrigin, 0)
	for i, row := range []struct {
		name   string
		active bool
	}{
		{"Orbit ID", s.Orbit}, {t("signup"), s.Email}, {"Google", s.Google}, {"Microsoft", s.Microsoft}, {t("feedback"), s.Feedback},
	} {
		y := 249 + 53*i
		label, color := "on", uint32(cyan)
		if !s.OK {
			label, color = "unavailable", uint32(amber)
		} else if !row.active {
			label, color = "providerOff", uint32(muted)
		}
		u.tile(348, y-22, 584, 44, 7, 0x112949, 215)
		u.circle(370, float64(y), 4, 5, color, 250)
		u.fit(387, y, 18, 287, white, row.name, -1)
		u.fit(907, y, 17, 218, color, t(label), 1)
	}
}
