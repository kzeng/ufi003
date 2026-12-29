package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"sort"
	"strings"
	"syscall"
	"time"
)

func wait(ctx context.Context, d time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

type controller struct {
	radio
	led *indicators
}

func (c controller) ready() bool {
	for c.ctx.Err() == nil {
		if _, e := c.nm(4, "dev", "show", iface); e == nil {
			return true
		}
		wait(c.ctx, 2*time.Second)
	}
	return false
}
func prefer(clients []profile, nets []network) []profile {
	score := map[string]int{}
	for _, n := range nets {
		score[n.SSID] = n.Signal + 1
	}
	sort.SliceStable(clients, func(i, j int) bool { return score[clients[i].SSID] > score[clients[j].SSID] })
	return clients
}
func (c controller) reconnect(automatic bool) (bool, []network) {
	c.led.set(offline)
	// Bound the entire sequence, including discovery, disconnect and DHCP.
	// This receiver owns a copy of radio. The parent service stays alive.
	ctx, cancel := context.WithTimeout(c.ctx, reconnectBudget)
	defer cancel()
	c.ctx = ctx
	deadline, _ := ctx.Deadline()
	clients := c.clients()
	if len(clients) == 0 {
		return false, nil
	}
	if active := c.current(); active != "" {
		for _, p := range clients {
			if p.UUID == active && c.linked() {
				return true, nil
			}
		}
	}
	c.led.set(joining)
	c.disconnect()
	list := c.scan()
	if automatic && list != nil {
		// Recheck after stopping the AP: the earlier list may be cached.
		clients = visible(clients, list)
	}
	for _, p := range prefer(clients, list) {
		if c.ctx.Err() != nil {
			break
		}
		left := int(time.Until(deadline).Seconds())
		if left < 3 {
			break
		}
		if c.up(p.UUID, min(15, left)) {
			return true, list
		}
	}
	return false, list
}
func (c controller) monitor() {
	c.led.set(connected)
	lost, miss := 0, 0
	for i := 0; c.ctx.Err() == nil; i++ {
		if !c.linked() {
			lost++
			if lost >= 3 {
				return
			}
		} else {
			lost = 0
			if i%12 == 0 && os.Getenv("UFI_PROBE") != "off" {
				local := net.ParseIP(c.address())
				d := net.Dialer{LocalAddr: &net.TCPAddr{IP: local}, Timeout: 4 * time.Second}
				conn, err := d.DialContext(c.ctx, "tcp4", "deb.debian.org:443")
				if err == nil {
					conn.Close()
					miss = 0
					c.led.set(connected)
				} else {
					miss++
					if miss >= 2 {
						c.led.set(limited)
					}
				}
			}
		}
		if !wait(c.ctx, 5*time.Second) {
			return
		}
	}
}
func (c controller) serve(list []network, msg string) (action, error) {
	c.disconnect()
	if list == nil {
		list = c.scan()
	}
	custom, readErr := os.ReadFile("/etc/ufi003/ap-password")
	if readErr != nil && !os.IsNotExist(readErr) {
		return action{}, fmt.Errorf("cannot read AP password")
	}
	pass := strings.TrimSuffix(string(custom), "\n")
	if os.IsNotExist(readErr) {
		pass = "12345678"
	}
	uuid, path, err := c.stage(credential{apName, pass}, true)
	if err != nil {
		return action{}, fmt.Errorf("cannot stage setup profile")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		defer cancel()
		systemRadio(cleanup).remove(uuid)
		os.Remove(path)
	}()
	if _, err = c.nm(18, "con", "up", "uuid", uuid, "ifname", iface); err != nil || c.address() != host {
		return action{}, fmt.Errorf("could not start WiFi AP on wlan0")
	}
	// Independent DHCP and captive DNS. Do not alter USB's shared dnsmasq.
	dnsCtx, stop := context.WithCancel(c.ctx)
	defer stop()
	cmd := exec.CommandContext(dnsCtx, "dnsmasq", "--keep-in-foreground", "--conf-file=/dev/null", "--bind-interfaces", "--interface=wlan0", "--except-interface=lo", "--no-hosts", "--no-resolv", "--no-poll", "--address=/#/"+host, "--dhcp-range=192.168.4.20,192.168.4.180,255.255.255.0,10m", "--dhcp-option=3,"+host, "--dhcp-option=6,"+host, "--leasefile-ro", "--user=dnsmasq", "--pid-file=")
	dnsDone := make(chan struct{})
	if cmd.Start() != nil {
		close(dnsDone)
	} else {
		go func() { _ = cmd.Wait(); close(dnsDone) }()
	}
	select {
	case <-dnsDone:
		log.Print("dedicated DHCP/DNS unavailable; trying NetworkManager shared mode, open http://192.168.4.1 manually")
		dnsDone = nil
		if _, e := c.nm(5, "con", "mod", "--temporary", "uuid", uuid, "ipv4.method", "shared"); e != nil {
			return action{}, fmt.Errorf("shared AP profile failed")
		}
		if _, e := c.nm(18, "con", "up", "uuid", uuid, "ifname", iface); e != nil {
			return action{}, fmt.Errorf("shared AP startup failed")
		}
	case <-time.After(800 * time.Millisecond):
	case <-c.ctx.Done():
		return action{}, c.ctx.Err()
	}
	lc := onWifi()
	ln, err := lc.Listen(c.ctx, "tcp4", host+":80")
	if err != nil {
		return action{}, fmt.Errorf("listen on wlan0 port 80 failed: %w", err)
	}
	ui := newPortal(list, msg)
	server := webServer(ui)
	done := make(chan error, 1)
	go func() { done <- server.Serve(ln) }()
	defer server.Close()
	c.led.set(setup)
	log.Print("setup AP ready at http://192.168.4.1")
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	timer := time.NewTicker(10 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-c.ctx.Done():
			return action{}, c.ctx.Err()
		case <-dnsDone:
			return action{}, fmt.Errorf("AP dnsmasq stopped")
		case e := <-done:
			return action{}, e
		case <-tick.C:
			state, retry := ui.poll(c.ctx, time.Now(), c.shouldRetry)
			if phase(c.led.phase.Load()) != state {
				c.led.set(state)
			}
			if retry {
				log.Print("idle setup AP: checking saved WiFi in station mode")
				return action{Action: "auto"}, nil
			}
		case <-timer.C:
			if c.address() != host || c.current() != uuid {
				return action{}, fmt.Errorf("setup AP no longer active")
			}
		case a := <-ui.submit:
			if a.Action == "refresh" {
				nets := c.scan()
				ui.mu.Lock()
				ui.message = "扫描完成"
				if len(nets) > 0 {
					ui.networks = nets
				} else {
					ui.message = "热点运行中未扫到新网络，保留上次结果。可手动输入，或断开热点重新扫描。"
				}
				ui.recordActivity()
				ui.busy = false
				ui.mu.Unlock()
				continue
			}
			// Let the phone receive the instructions before switching radio modes.
			wait(c.ctx, 2200*time.Millisecond)
			return a, nil
		}
	}
}
func (c controller) run() {
	if !c.ready() {
		return
	}
	for c.ctx.Err() == nil {
		ok, list := c.reconnect(false)
		msg := ""
		for !ok && c.ctx.Err() == nil {
			a, e := c.serve(list, msg)
			if c.ctx.Err() != nil {
				return
			}
			if e != nil {
				log.Print(e)
				c.led.set(failed)
				wait(c.ctx, 6*time.Second)
				break
			}
			switch a.Action {
			case "rescan":
				c.led.set(offline)
				list = nil
				msg = "已重新扫描，请选择网络。"
			case "auto":
				ok, list = c.reconnect(true)
			case "retry":
				ok, list = c.reconnect(false)
				msg = "没有连上已保存的网络，请重新选择。"
			case "join":
				c.led.set(joining)
				ok = c.join(a.credential)
				a.Password = ""
				if !ok {
					c.led.set(failed)
					log.Print("connection failed; restoring setup AP")
					wait(c.ctx, 6*time.Second)
					msg = "上次连接失败。请检查密码、信号和路由器 DHCP，再试一次。"
				}
			}
		}
		if ok {
			c.monitor()
		}
	}
}
func main() {
	preview := flag.Bool("preview", false, "serve an offline demo on 127.0.0.1:18080")
	ledTest := flag.Bool("led-test", false, "cycle through LED states only")
	flag.Parse()
	if *preview {
		p := newPortal([]network{{"Home Studio", 94}, {"客厅 WiFi", 80}, {"Garden_2.4G", 58}, {"Loft", 32}}, "")
		p.preview = true
		s := webServer(p)
		s.Addr = "127.0.0.1:18080"
		log.Print("preview http://127.0.0.1:18080")
		log.Fatal(s.ListenAndServe())
	}
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		log.Fatal("run as root on Linux or use -preview")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := os.MkdirAll(runDir, 0755); err != nil {
		log.Fatal(err)
	}
	l := &indicators{statePath: runDir + "/state"}
	done := make(chan struct{})
	go l.run(ctx, done)
	if *ledTest {
		for i, w := range waves {
			fmt.Println(w.label, w.color, w.wave)
			l.set(phase(i))
			duration := 4 * time.Second
			if phase(i) == standby {
				duration = 10 * time.Second
			}
			if !wait(ctx, duration) {
				break
			}
		}
	} else {
		controller{systemRadio(ctx), l}.run()
	}
	cancel()
	<-done
}
