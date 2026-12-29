package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScan(t *testing.T) {
	out := "Desk\\:5G:35:WPA2\nDesk\\:5G:88:WPA2 WPA3\n客厅:50:WPA2\nbad:93:WPA2 802.1X\nopen:70:--\n:55:WPA2\ninvalid:108:WPA2"
	a := parseScan(out)
	if len(a) != 2 || a[0].SSID != "Desk:5G" || a[0].Signal != 88 || a[1].SSID != "客厅" {
		t.Fatal(a)
	}
	p := prefer([]profile{{SSID: "not here"}, {SSID: "客厅"}, {SSID: "Desk:5G"}}, a)
	if p[0].SSID != "Desk:5G" || p[2].SSID != "not here" {
		t.Fatal(p)
	}
}
func TestKeyfile(t *testing.T) {
	c := credential{"A;B", " x\\y#;12 "}
	if !valid(c) {
		t.Fatal("valid input rejected")
	}
	s := keyfile(randomID(), c, false)
	for _, part := range []string{"ssid=65;59;66;", "psk=\\sx\\\\y#;12\\s", "mode=infrastructure", "autoconnect=false", "may-fail=false"} {
		if !strings.Contains(s, part) {
			t.Error("missing keyfile field", part)
		}
	}
	ap := keyfile(randomID(), credential{apName, "12345678"}, true)
	if !strings.Contains(ap, "mode=ap\nband=bg") || !strings.Contains(ap, host+"/24") || strings.Contains(ap, "usb0") {
		t.Fatal("invalid AP")
	}
	for _, bad := range []credential{{"", "longpassword"}, {"a\n[other]", "longpassword"}, {strings.Repeat("中", 11), "longpassword"}, {"ok", "short"}, {"ok", "bad\npassword"}} {
		if valid(bad) {
			t.Error("invalid input accepted")
		}
	}
}
func request(p *portal, method, path, body, token, origin, remote string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
	r.RemoteAddr = remote + ":34000"
	r.Header.Set("X-Setup-Token", token)
	r.Header.Set("Origin", origin)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)
	return w
}
func TestPortal(t *testing.T) {
	p := newPortal([]network{{"<script>", 80}}, "")
	for _, path := range []string{"/", "/app.js", "/style.css", "/api/status"} {
		w := request(p, "GET", path, "", "", "", "192.168.4.12")
		if w.Code != 200 || w.Body.Len() == 0 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(path, w.Code)
		}
		if path == "/api/status" && strings.Contains(w.Body.String(), "<script>") {
			t.Fatal("unescaped SSID")
		}
	}
	r := httptest.NewRequest(http.MethodGet, "http://example.test/generate_204", nil)
	r.RemoteAddr = "192.168.4.2:32000"
	w := httptest.NewRecorder()
	p.ServeHTTP(w, r)
	if w.Code != 302 || w.Header().Get("Location") != "http://192.168.4.1/" {
		t.Fatal("probe redirect")
	}
	payload := `{"Action":"join","SSID":"test","Password":"unit-test-only"}`
	post := func(body, key, origin, ip string) int {
		return request(p, "POST", "/api/action", body, key, origin, ip).Code
	}
	local, ip := "http://"+host, "192.168.4.15"
	if post(payload, "wrong", local, ip) != 403 || post(payload, p.token, "http://bad.test", ip) != 403 || post(payload, p.token, local, "192.168.5.1") != 403 {
		t.Fatal("origin/token/source gate")
	}
	if post("{}", p.token, local, ip) != 400 || post(`{"Action":"join","SSID":"a","Password":"x"}`, p.token, local, ip) != 422 || post(strings.Repeat(" ", 2300)+payload, p.token, local, ip) != 400 {
		t.Fatal("input validation")
	}
	if post(payload, p.token, local, ip) != 202 || post(payload, p.token, local, ip) != 409 {
		t.Fatal("busy protection")
	}
	if a := <-p.submit; a.SSID != "test" || a.Password != "unit-test-only" {
		t.Fatal("credential not delivered")
	}
	if strings.Contains(request(p, "GET", "/api/status", "", "", "", ip).Body.String(), "unit-test-only") {
		t.Fatal("secret leaked")
	}
}
func TestDemoDoesNotSubmit(t *testing.T) {
	p := newPortal(nil, "")
	p.preview = true
	w := request(p, "POST", "/api/action", `{"Action":"refresh"}`, p.token, "", "127.0.0.1")
	if w.Code != 202 || p.busy || len(p.submit) > 0 {
		t.Fatal("unsafe preview")
	}
}
func TestLEDPatternsAndRestore(t *testing.T) {
	set := map[string]bool{}
	for _, w := range waves {
		if set[w.wave] || !strings.Contains(w.wave, "1") {
			t.Error(w.label)
		}
		set[w.wave] = true
	}
	if len(set) != 7 {
		t.Fatal("need seven distinct rhythms")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "user")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	for n, val := range map[string]string{"brightness": "1", "trigger": "none [heartbeat]", "max_brightness": "255"} {
		if e := writeAttr(filepath.Join(path, n), val); e != nil {
			t.Fatal(e)
		}
	}
	lamps := detectLEDs(dir)
	if len(lamps) != 1 {
		t.Fatal("user LED discovery")
	}
	l := lamps["user"]
	l.show(l.max)
	if read(path+"/brightness") != "255" {
		t.Fatal("max brightness")
	}
	l.restore()
	if read(path+"/brightness") != "1" || read(path+"/trigger") != "heartbeat" {
		t.Fatal("restore")
	}
}
func TestJoinTransaction(t *testing.T) {
	for _, scenario := range []string{"success", "wrong-password", "no-gateway", "overlap", "persist-failure"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			r := radio{ctx: context.Background(), runtimeDir: filepath.Join(dir, "run"), persistentDir: filepath.Join(dir, "etc")}
			if err := os.Mkdir(r.persistentDir, 0700); err != nil {
				t.Fatal(err)
			}
			keep := filepath.Join(r.persistentDir, "original.nmconnection")
			if err := os.WriteFile(keep, []byte("keep"), 0600); err != nil {
				t.Fatal(err)
			}
			var active string
			fail := errors.New("mock failure")
			r.ipFn = func() string {
				if scenario == "overlap" {
					return "192.168.5.9"
				}
				return "192.168.2.9"
			}
			r.execFn = func(cmd string, args ...string) (string, error) {
				s := strings.Join(args, " ")
				if strings.Contains(s, "unit-test-only") || strings.Contains(s, "usb0") {
					t.Fatal("secret or USB command")
				}
				switch {
				case cmd == "ip":
					if scenario == "no-gateway" {
						return "", nil
					}
					return "default via 192.168.2.1 dev wlan0", nil
				case strings.Contains(s, "NAME,UUID,TYPE"):
					return "", nil
				case strings.Contains(s, "con load"):
					if scenario == "persist-failure" && strings.Contains(s, r.persistentDir) {
						return "", fail
					}
					return "", nil
				case strings.Contains(s, "con up uuid"):
					if scenario == "wrong-password" {
						return "", fail
					}
					active = args[len(args)-3]
					return "", nil
				case strings.Contains(s, "UUID,DEVICE"):
					return active + ":wlan0", nil
				case strings.Contains(s, "con delete"):
					return "", nil
				default:
					t.Fatalf("unexpected command %s", s)
				}
				return "", nil
			}
			ok := r.join(credential{"demo", "unit-test-only"})
			if ok != (scenario == "success") {
				t.Fatal("unexpected result", ok)
			}
			if b, _ := os.ReadDir(r.runtimeDir); len(b) != 0 {
				t.Fatal("stale runtime credentials")
			}
			if read(keep) != "keep" {
				t.Fatal("old profile damaged")
			}
			b, _ := os.ReadDir(r.persistentDir)
			if !ok && len(b) != 1 {
				t.Fatal("stale disk credentials")
			}
			if ok && (len(b) != 2 || !strings.Contains(read(filepath.Join(r.persistentDir, "ufi003-"+active+".nmconnection")), "autoconnect=true")) {
				t.Fatal("not committed")
			}
		})
	}
}
