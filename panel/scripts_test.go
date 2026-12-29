package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScripts(t *testing.T) {
	s := scripts{boot: "first", version: "test"}
	starts := 0
	active := false
	s.status = func() (job, error) { return job{Active: active}, nil }
	s.control = func(op string) bool {
		active = op == "start"
		if active {
			starts++
		}
		return true
	}
	for _, name := range []string{"x", "a.py;ls", "../x.py", "/tmp/test.py", "a\n.py"} {
		if (script{Name: name, Code: "pass"}).valid() {
			t.Fatal(name)
		}
	}
	item := script{Name: "采集.py", Code: "print(1)", Auto: true, At: "12:34", Day: 1}
	if _, e := s.change(scriptChange{"save", item}); e != nil {
		t.Fatal(e)
	}
	a := s.lib.Items[0]
	if _, e := s.change(scriptChange{"save", item}); e == nil {
		t.Fatal("duplicate")
	}
	now := time.Date(2026, 12, 28, 12, 34, 0, 0, time.UTC)
	s.tick(now, false)
	if starts != 0 {
		t.Fatal("early")
	}
	s.boot = "second"
	s.tick(now, false)
	s.tick(now, false)
	if starts != 1 {
		t.Fatal("boot")
	}
	s.tick(now, true)
	if !strings.Contains(s.lib.Items[0].Result, "跳过") {
		t.Fatal("conflict")
	}
	if _, e := s.change(scriptChange{"delete", a}); e == nil {
		t.Fatal("active")
	}
	if _, e := s.change(scriptChange{"stop", a}); e != nil {
		t.Fatal(e)
	}
	s.tick(now, true)
	s.tick(now.AddDate(0, 0, 1), true)
	if starts != 1 {
		t.Fatal("duplicate")
	}
	s.tick(now.AddDate(0, 0, 7), true)
	if starts != 2 {
		t.Fatal("weekly")
	}
	a.Code = "pass"
	if _, e := s.change(scriptChange{"save", a}); e != nil {
		t.Fatal(e)
	}
	if _, e := s.change(scriptChange{"start", a}); e == nil {
		t.Fatal("stale revision")
	}
	if s.lib.RunRevision == s.lib.Items[0].Revision {
		t.Fatal("snapshot")
	}
	a = s.lib.Items[0]
	if _, e := s.change(scriptChange{"stop", a}); e != nil {
		t.Fatal(e)
	}
	if _, e := s.change(scriptChange{"delete", a}); e != nil || len(s.lib.Items) != 0 {
		t.Fatal(e)
	}
}
func TestPythonAccess(t *testing.T) {
	p := panel{}
	for _, tc := range []struct {
		method, origin string
		demo           bool
		want           int
	}{
		{"GET", "", false, 401}, {"POST", "", true, 403}, {"POST", "http://" + loopback, false, 401}, {"POST", "http://" + loopback, true, 200},
	} {
		p.demo = tc.demo
		r := httptest.NewRequest(tc.method, "http://"+loopback+"/api/python", strings.NewReader(`{"Op":"save","Script":{"Name":"file.py","Code":"`+strings.Repeat("a", 3000)+`"}}`))
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("X-Panel", "1")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		p.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("%d %s", w.Code, w.Body.String())
		}
	}
	if (script{Name: "x.py", Code: strings.Repeat("x", 65537)}).valid() {
		t.Fatal("oversize")
	}
}
func TestPythonLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test")
	if err := os.WriteFile(path, []byte(strings.Repeat("x", 25000)+"END"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := tail(path); len(got) != 24<<10 || !strings.HasSuffix(got, "END") {
		t.Fatal(len(got))
	}
}
