package main

import (
	"embed"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

//go:embed web/*
var site embed.FS

type action struct {
	Action string
	credential
}
type portal struct {
	setupClock
	preview  bool
	token    string
	message  string
	mu       sync.Mutex
	networks []network
	busy     bool
	submit   chan action
}

func newPortal(list []network, msg string) *portal {
	if list == nil {
		list = []network{}
	}
	now := time.Now()
	return &portal{setupClock: setupClock{lastActivity: now, nextCheck: now.Add(retryPeriod)}, networks: list, message: msg, token: randomID(), submit: make(chan action, 1)}
}
func reply(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
func (p *portal) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	if !p.preview {
		remote, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !strings.HasPrefix(remote, "192.168.4.") {
			w.WriteHeader(403)
			return
		}
		if r.Host != host && r.Host != host+":80" {
			if r.Method == "GET" || r.Method == "HEAD" {
				http.Redirect(w, r, "http://"+host+"/", 302)
			} else {
				w.WriteHeader(403)
			}
			return
		}
	}
	if r.Method == "GET" || r.Method == "HEAD" {
		switch r.URL.Path {
		case "/api/status":
			p.mu.Lock()
			if r.Method == "GET" {
				p.recordActivity()
			}
			status := map[string]any{"networks": p.networks, "message": p.message, "token": p.token, "busy": p.busy, "preview": p.preview}
			p.mu.Unlock()
			reply(w, 200, status)
			return
		case "/", "/style.css", "/app.js":
			path := r.URL.Path
			if path == "/" {
				path = "/index.html"
			}
			b, _ := site.ReadFile("web" + path)
			w.Header().Set("Content-Type", map[string]string{"/index.html": "text/html; charset=utf-8", "/app.js": "text/javascript; charset=utf-8", "/style.css": "text/css; charset=utf-8"}[path])
			_, _ = w.Write(b)
			return
		case "/favicon.ico":
			w.WriteHeader(204)
			return
		default:
			http.Redirect(w, r, "http://"+r.Host+"/", 302)
			return
		}
	}
	if r.Method != "POST" || r.URL.Path != "/api/action" {
		w.WriteHeader(405)
		return
	}
	if r.Header.Get("X-Setup-Token") != p.token || r.Header.Get("Content-Type") != "application/json" ||
		(r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host) {
		w.WriteHeader(403)
		return
	}
	var a action
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	dec.DisallowUnknownFields()
	if dec.Decode(&a) != nil || dec.Decode(&struct{}{}) != io.EOF {
		w.WriteHeader(400)
		return
	}
	switch a.Action {
	case "join":
		if !valid(a.credential) {
			w.WriteHeader(422)
			return
		}
	case "refresh", "rescan", "retry", "activity":
		if a.SSID != "" || a.Password != "" {
			w.WriteHeader(400)
			return
		}
	default:
		w.WriteHeader(400)
		return
	}
	p.mu.Lock()
	if p.busy {
		p.mu.Unlock()
		w.WriteHeader(409)
		return
	}
	p.recordActivity()
	if !p.preview && a.Action != "activity" {
		p.busy = true
		p.submit <- a
	}
	p.mu.Unlock()
	reply(w, 202, map[string]bool{"preview": p.preview})
}
func webServer(p *portal) *http.Server {
	return &http.Server{Handler: p, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192}
}
