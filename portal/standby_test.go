package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestStandbyTiming(t *testing.T) {
	p := newPortal(nil, "")
	start := p.lastActivity
	checks := 0
	check := func(ctx context.Context) bool { checks++; return false }
	for _, tc := range []struct {
		sec    int
		state  phase
		checks int
	}{
		{0, setup, 0}, {29, setup, 0}, {30, standby, 0}, {59, standby, 0},
		{60, standby, 1}, {119, standby, 1}, {120, standby, 2},
	} {
		state, auto := p.poll(context.Background(), start.Add(time.Duration(tc.sec)*time.Second), check)
		if state != tc.state || auto || checks != tc.checks {
			t.Fatalf("t=%d: state %d auto %v checks %d", tc.sec, state, auto, checks)
		}
	}
	if waves[standby].wave != "1000000000000000000000000" || waves[standby].color != "blue" {
		t.Fatal("wrong standby indication")
	}
	if reconnectBudget != 30*time.Second {
		t.Fatal("boot retry deadline")
	}
}

func TestPortalProtection(t *testing.T) {
	for _, event := range []string{"status", "activity", "join", "refresh", "none"} {
		t.Run(event, func(t *testing.T) {
			p := newPortal(nil, "")
			ip := "192.168.4.21"
			now := time.Now()
			p.lastActivity = now.Add(-time.Minute)
			p.nextCheck = now
			post := func(body string) int {
				return request(p, "POST", "/api/action", body, p.token, "http://"+host, ip).Code
			}
			if post(`{"Action":"auto"}`) != 400 || post(`{"Action":"activity","Password":"invalid"}`) != 400 {
				t.Fatal("internal switch or invalid activity accepted")
			}
			state, auto := p.poll(context.Background(), now, func(ctx context.Context) bool {
				switch event {
				case "status":
					if request(p, "GET", "/api/status", "", "", "", ip).Code != 200 {
						t.Fatal("status")
					}
				case "activity", "refresh":
					if post(`{"Action":"`+event+`"}`) != 202 {
						t.Fatal(event)
					}
				case "join":
					if post(`{"Action":"join","SSID":"Home","Password":"test-only"}`) != 202 {
						t.Fatal(event)
					}
				}
				if event != "none" && ctx.Err() == nil {
					t.Fatal("scan still pending during interaction")
				}
				return true
			})
			if event == "none" {
				if !auto || state != offline || !p.busy || post(`{"Action":"retry"}`) != 409 {
					t.Fatal("automatic switch not reserved")
				}
				return
			}
			if auto || state != setup {
				t.Fatal("took AP away from a user")
			}
			queued := event == "join" || event == "refresh"
			if p.busy != queued || (len(p.submit) > 0) != queued {
				t.Fatal("bad submission state")
			}
			if st, _ := p.poll(context.Background(), p.lastActivity.Add(29*time.Second), func(ctx context.Context) bool { t.Fatal("premature retry"); return true }); st != setup {
				t.Fatal("idle too early")
			}
		})
	}
}

func TestDeferredRetry(t *testing.T) {
	p := newPortal(nil, "")
	due := p.nextCheck
	p.lastActivity = due.Add(-5 * time.Second)
	called := 0
	check := func(ctx context.Context) bool { called++; return true }
	if state, auto := p.poll(context.Background(), due, check); state != setup || auto || called != 0 {
		t.Fatal("interrupted input")
	}
	if _, auto := p.poll(context.Background(), due.Add(25*time.Second), check); !auto || called != 1 {
		t.Fatal("did not resume after inactivity")
	}
}

func TestAutomaticRecovery(t *testing.T) {
	for _, tc := range []struct {
		name, scan        string
		switchAP, connect bool
	}{
		{"no-profiles", "", false, false},
		{"absent", "Other:70:WPA2", false, false},
		{"visible", "Home:75:WPA2", true, true},
		{"unsupported", "", true, true},
		{"only-ap", apName + ":70:WPA2", true, false},
		{"empty", "", true, false},
		{"stale", "Home:80:WPA2", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uuid := randomID()
			var active string
			switched := false
			r := radio{ctx: context.Background(), ipFn: func() string { return "192.168.1.3" }}
			r.execFn = func(cmd string, args ...string) (string, error) {
				s := strings.Join(args, " ")
				if strings.Contains(s, "usb0") {
					t.Fatal("USB touched")
				}
				switch {
				case cmd == "ip":
					return "default via 192.168.1.1 dev wlan0", nil
				case strings.Contains(s, "NAME,UUID,TYPE"):
					if tc.name == "no-profiles" {
						return "", nil
					}
					return "home:" + uuid + ":wifi", nil
				case strings.Contains(s, "802-11-wireless.mode"):
					return "infrastructure\nHome\nyes\nwlan0", nil
				case strings.Contains(s, "UUID,DEVICE"):
					return active + ":wlan0", nil
				case strings.Contains(s, "device disconnect wlan0"):
					switched = true
					return "", nil
				case strings.Contains(s, "device wifi list"):
					if tc.name == "no-profiles" {
						t.Fatal("unnecessary scan")
					}
					if tc.name == "unsupported" {
						if !switched {
							return "", errors.New("AP scan unsupported")
						}
						return "Home:60:WPA2", nil
					}
					if tc.name == "stale" && switched {
						return "Other:70:WPA2", nil
					}
					return tc.scan, nil
				case strings.Contains(s, "con up uuid "+uuid+" ifname wlan0"):
					active = uuid
					return "", nil
				default:
					t.Fatal(s)
					return "", nil
				}
			}
			retry := r.shouldRetry(r.ctx)
			if retry != tc.switchAP || switched {
				t.Fatal("incorrect live AP check", retry)
			}
			if retry {
				c := controller{r, &indicators{}}
				ok, _ := c.reconnect(true)
				if ok != tc.connect || !switched || (active != "") != tc.connect || c.ctx.Err() != nil {
					t.Fatal("station recovery", ok)
				}
			}
		})
	}
}
