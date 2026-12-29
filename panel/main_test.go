package main

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAccess(t *testing.T) {
	key := secret()
	sum := sha256.Sum256([]byte(key))
	p := &panel{password: sum[:], stats: &collector{}, tasks: &schedule{}, sessions: map[string]session{}, terminal: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Fatal("credential forwarded")
		}
		w.WriteHeader(200)
	})}
	origin := "https://" + domain
	var cookie *http.Cookie
	query := func(path, body, source string, ws bool) *httptest.ResponseRecorder {
		method := "GET"
		if body != "" {
			method = "POST"
		}
		r := httptest.NewRequest(method, origin+path, strings.NewReader(body))
		r.Header.Set("X-Forwarded-Proto", "https")
		r.Header.Set("Origin", source)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Panel", "1")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if ws {
			r.Header.Set("Upgrade", "websocket")
		}
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		return w
	}
	if query("/api/status", "", "", false).Code != 401 || query("/console/ws", "", origin, true).Code != 401 {
		t.Fatal("unauthenticated access")
	}
	if query("/api/login", `{"Key":"wrong"}`, origin, false).Code != 401 {
		t.Fatal("accepted wrong key")
	}
	data := `{"Key":"` + key + `"}`
	if query("/api/login", data, "https://invalid.test", false).Code != 403 {
		t.Fatal("cross site login")
	}
	res := query("/api/login", data, origin, false).Result()
	cookie = res.Cookies()[0]
	if !cookie.Secure || !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatal("insecure session")
	}
	if query("/api/status", "", "", false).Code != 200 {
		t.Fatal("status inaccessible")
	}
	if query("/console/ws", "", "https://invalid.test", true).Code != 403 || query("/console/ws?arg=foo", "", origin, true).Code != 400 || query("/console/ws", "", origin, true).Code != 200 {
		t.Fatal("terminal restrictions")
	}
	if query("/api/reboot", "{}", origin, false).Code != 400 || query("/api/tasks", "{}", "", false).Code != 403 {
		t.Fatal("operation protection")
	}
	ctx := p.sessions[cookie.Value].ctx
	if query("/api/logout", "{}", origin, false).Code != 200 || ctx.Err() == nil || query("/api/status", "", "", false).Code != 401 {
		t.Fatal("revocation failed")
	}
}
func TestSchedule(t *testing.T) {
	s := schedule{file: filepath.Join(t.TempDir(), "tasks.json")}
	c := edit{Op: "save", Task: task{Name: "job", Enabled: true, Day: 1, At: "09:05", Action: "arbitrary"}}
	if s.change(c) == nil {
		t.Fatal("unknown action")
	}
	c.Task.Action = "reboot"
	if s.change(c) == nil {
		t.Fatal("missing confirmation")
	}
	c.Task.Action = "health"
	if s.change(c) != nil {
		t.Fatal("save")
	}
	now := time.Date(2026, 12, 28, 9, 5, 0, 0, time.UTC)
	ran := 0
	exec := func(action string) string { ran++; return "ok" }
	s.tick(now, false, exec)
	s.tick(now.AddDate(0, 0, -1), true, exec)
	if ran != 0 {
		t.Fatal("ignored weekday or unsynchronized clock")
	}
	s.tick(now, true, exec)
	again := schedule{file: s.file}
	if again.load() != nil || again.list()[0].Result != "ok" {
		t.Fatal("persist")
	}
	again.tick(now.Add(20*time.Second), true, exec)
	if ran != 1 {
		t.Fatal("duplicate")
	}
	c.Task = again.list()[0]
	c.Task.Enabled = false
	if again.change(c) != nil {
		t.Fatal("edit")
	}
	again.tick(now.AddDate(0, 0, 7), true, exec)
	if ran != 1 {
		t.Fatal("disabled task")
	}
	c.Op = "delete"
	if again.change(c) != nil || len(again.list()) != 0 {
		t.Fatal("delete")
	}
}
