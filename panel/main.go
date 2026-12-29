package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
)

const domain = "ufi003.mitoto.cn"
const loopback = "localhost:18081"
const cookieName = "__Host-ufi003"
const stateDir = "/var/lib/ufi003-panel"

//go:embed web/*
var web embed.FS

type session struct {
	ctx    context.Context
	cancel context.CancelFunc
}
type panel struct {
	demo     bool
	password []byte
	mu       sync.Mutex
	sessions map[string]session
	attempts int
	reset    time.Time
	tasks    *schedule
	py       scripts
	terminal http.Handler
	stats    *collector
}

func secret() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func reply(w http.ResponseWriter, n int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(n)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, n int, msg string) { reply(w, n, map[string]string{"error": msg}) }
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	limit := int64(2048)
	if r.URL.Path == "/api/python" {
		limit = 400 << 10
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(&struct{}{}) != io.EOF {
		fail(w, 400, "请检查提交内容")
		return false
	}
	return true
}
func (p *panel) login(w http.ResponseWriter, r *http.Request) {
	var data struct{ Key string }
	if !readJSON(w, r, &data) {
		return
	}
	hash := sha256.Sum256([]byte(data.Key))
	p.mu.Lock()
	defer p.mu.Unlock()
	if time.Now().After(p.reset) {
		p.reset = time.Now().Add(time.Minute)
		p.attempts = 0
	}
	if p.attempts >= 8 {
		fail(w, 429, "请求较多，请一分钟后重试")
		return
	}
	if len(data.Key) < 12 || len(data.Key) > 128 || subtle.ConstantTimeCompare(hash[:], p.password) != 1 {
		p.attempts++
		fail(w, 401, "管理密钥不正确")
		return
	}
	for k, s := range p.sessions {
		if s.ctx.Err() != nil {
			delete(p.sessions, k)
		}
	}
	if len(p.sessions) >= 8 {
		fail(w, 429, "会话已满，请先退出其他设备")
		return
	}
	id := secret()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	p.sessions[id] = session{ctx, cancel}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: id, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: 7200})
	reply(w, 200, true)
}
func consoleProxy() http.Handler {
	u, _ := url.Parse("http://terminal")
	proxy := httputil.NewSingleHostReverseProxy(u)
	proxy.Transport = &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		d := net.Dialer{Timeout: 3 * time.Second}
		return d.DialContext(ctx, "unix", "/run/ufi003-console/ttyd.sock")
	}}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, e error) {
		http.Error(w, "终端暂不可用，请通过 USB 检查 ufi003-console 服务。", 502)
	}
	return proxy
}
func (p *panel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	path := r.URL.Path
	local := r.Host == loopback
	origin := "https://" + domain
	if local {
		origin = "http://" + loopback
	}
	if (!local && r.Host != domain) || (local && r.Header.Get("X-Forwarded-For") != "") || (r.Host == domain && r.Header.Get("X-Forwarded-Proto") != "https") {
		fail(w, 403, "请使用专用域名或本地 SSH 转发")
		return
	}
	if r.Method != "GET" && r.Method != "POST" {
		fail(w, 405, "请求方式错误")
		return
	}
	socket := strings.EqualFold(r.Header.Get("Upgrade"), "websocket")
	if (socket || r.Method == "POST") && r.Header.Get("Origin") != origin {
		fail(w, 403, "来源不匹配")
		return
	}
	if r.Method == "POST" && (r.Header.Get("Content-Type") != "application/json" || r.Header.Get("X-Panel") != "1") {
		fail(w, 403, "无效请求")
		return
	}
	if !strings.HasPrefix(path, "/console/") {
		h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
	}
	if r.Method == "GET" {
		switch path {
		case "/", "/app.js", "/style.css":
			if path == "/" {
				path = "/index.html"
			}
			h.Set("Content-Type", map[string]string{"/index.html": "text/html; charset=utf-8", "/app.js": "text/javascript; charset=utf-8", "/style.css": "text/css; charset=utf-8"}[path])
			b, _ := web.ReadFile("web" + path)
			_, _ = w.Write(b)
			return
		case "/favicon.ico":
			w.WriteHeader(204)
			return
		}
	}
	if path == "/api/login" && r.Method == "POST" && !p.demo {
		p.login(w, r)
		return
	}
	var id string
	if c, e := r.Cookie(cookieName); e == nil {
		id = c.Value
	}
	p.mu.Lock()
	s, ok := p.sessions[id]
	p.mu.Unlock()
	if !p.demo && (!ok || s.ctx.Err() != nil) {
		if strings.HasPrefix(path, "/console/") && !socket {
			http.Redirect(w, r, "/", 303)
			return
		}
		fail(w, 401, "请登录")
		return
	}
	if path == "/api/python" {
		p.py.serve(w, r, p.demo)
		return
	}
	if r.Method == "GET" {
		switch path {
		case "/api/status":
			stats := p.stats.get()
			reply(w, 200, map[string]any{"demo": p.demo, "system": stats, "tasks": p.tasks.list()})
		case "/console/", "/console/token", "/console/ws":
			if p.demo {
				http.Error(w, "演示环境不连接 SSH", 403)
				return
			}
			if (path == "/console/ws") != socket || r.URL.RawQuery != "" {
				http.Error(w, "Invalid terminal request", 400)
				return
			}
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			stop := context.AfterFunc(s.ctx, cancel)
			defer stop()
			r.Header.Del("Authorization")
			r.Header.Del("Cookie")
			p.terminal.ServeHTTP(w, r.WithContext(ctx))
		default:
			http.NotFound(w, r)
		}
		return
	}
	switch path {
	case "/api/logout":
		p.mu.Lock()
		if ok {
			s.cancel()
			delete(p.sessions, id)
		}
		p.mu.Unlock()
		http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
		reply(w, 200, true)
	case "/api/tasks":
		var change edit
		if !readJSON(w, r, &change) {
			return
		}
		if err := p.tasks.change(change); err != nil {
			fail(w, 400, err.Error())
			return
		}
		reply(w, 200, p.tasks.list())
	case "/api/reboot":
		var body struct{ Confirm string }
		if !readJSON(w, r, &body) {
			return
		}
		if body.Confirm != "REBOOT" {
			fail(w, 400, "请确认重启")
			return
		}
		if !p.demo {
			log.Print("manual reboot requested")
			if !reboot() {
				fail(w, 503, "未能请求重启，请检查 sudo 规则")
				return
			}
		}
		reply(w, 200, true)
	default:
		http.NotFound(w, r)
	}
}

func main() {
	demo := flag.Bool("demo", false, "isolated preview with sample data")
	gen := flag.Bool("keygen", false, "print a new random key")
	flag.Parse()
	if *gen {
		os.Stdout.WriteString(secret() + "\n")
		return
	}
	p := &panel{demo: *demo, sessions: map[string]session{}, terminal: consoleProxy(), stats: &collector{}}
	p.tasks = &schedule{}
	if *demo {
		p.stats.data = sample()
		p.tasks.items = []task{{ID: "sample", Name: "每日健康检查", At: "09:00", Day: 0, Action: "health", Enabled: true}}
	} else {
		if os.Geteuid() == 0 {
			log.Fatal("run under the dedicated service account")
		}
		b, err := os.ReadFile("/etc/ufi003-panel/key.sha256")
		if err != nil {
			log.Fatal(err)
		}
		p.password, err = hex.DecodeString(strings.TrimSpace(string(b)))
		if err != nil || len(p.password) != 32 {
			log.Fatal("bad key digest")
		}
		p.tasks.file = stateDir + "/tasks.json"
		if err := p.tasks.load(); err != nil {
			log.Fatal(err)
		}
		go p.py.run()
		go p.tasks.run()
		go p.stats.run()
	}
	log.Print("listening on 127.0.0.1:18081")
	srv := http.Server{Addr: "127.0.0.1:18081", Handler: p, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 15 * time.Second, IdleTimeout: 40 * time.Second, MaxHeaderBytes: 16384}
	log.Fatal(srv.ListenAndServe())
}
