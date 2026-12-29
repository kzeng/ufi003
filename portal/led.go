package main

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type phase int32

const (
	offline phase = iota
	setup
	standby
	joining
	failed
	connected
	limited
)

type pattern struct{ label, color, wave string }

// One character = 200 ms. Rhythms are also distinct on a monochrome LED.
var waves = []pattern{
	{"no-network", "red", "1100000000"},
	{"setup", "blue", "1111100000"},
	{"standby", "blue", "1000000000000000000000000"},
	{"connecting", "green", "10"},
	{"failed", "red", "1010100000"},
	{"connected", "green", "1"},
	{"limited", "blue", "1010000000"},
}

type indicators struct {
	phase     atomic.Int32
	statePath string
}

func (l *indicators) set(p phase) {
	if l.phase.Swap(int32(p)) != int32(p) {
		log.Print("state=", waves[p].label)
	}
	if l.statePath != "" {
		_ = os.WriteFile(l.statePath, []byte(waves[p].label+"\n"), 0644)
	}
}

type lamp struct{ path, trigger, brightness, max, last string }

func read(path string) string        { b, _ := os.ReadFile(path); return strings.TrimSpace(string(b)) }
func writeAttr(path, v string) error { return os.WriteFile(path, []byte(v+"\n"), 0644) }
func (l *lamp) show(v string) {
	if l.last != v {
		if writeAttr(l.path+"/brightness", v) == nil {
			l.last = v
		}
	}
}
func (l *lamp) restore() {
	l.show(l.brightness)
	if l.trigger != "" {
		_ = writeAttr(l.path+"/trigger", l.trigger)
	}
}
func detectLEDs(base string) map[string]*lamp {
	result := map[string]*lamp{}
	pick := read("/etc/ufi003/led")
	if pick == "off" {
		return result
	}
	entries, _ := os.ReadDir(base)
	for _, e := range entries {
		name := e.Name()
		path := filepath.Join(base, name)
		color := ""
		if pick != "" {
			if pick != name {
				continue
			}
			color = "user"
		} else {
			// Constrain discovery to this board's DT nodes or exact LED class names.
			link, _ := filepath.EvalSymlinks(path + "/of_node")
			switch filepath.Base(link) {
			case "led-r":
				color = "red"
			case "led-g":
				color = "green"
			case "led-b":
				color = "blue"
			default:
				switch name {
				case "red:power":
					color = "red"
				case "green:wlan":
					color = "green"
				case "blue:wan":
					color = "blue"
				case "user", "user-led":
					color = "user"
				}
			}
		}
		if color == "" || result[color] != nil {
			continue
		}
		max := read(path + "/max_brightness")
		if n, err := strconv.Atoi(max); err != nil || n <= 0 {
			continue
		}
		l := &lamp{path: path, brightness: read(path + "/brightness"), max: max}
		for _, t := range strings.Fields(read(path + "/trigger")) {
			if strings.HasPrefix(t, "[") {
				l.trigger = strings.Trim(t, "[]")
			}
		}
		if l.trigger != "" && writeAttr(path+"/trigger", "none") != nil {
			continue
		}
		if writeAttr(path+"/brightness", "0") != nil {
			l.restore()
			continue
		}
		result[color] = l
		log.Printf("LED %s=%s", color, name)
	}
	return result
}
func (l *indicators) run(ctx context.Context, done chan struct{}) {
	defer close(done)
	lamps := detectLEDs("/sys/class/leds")
	if len(lamps) == 0 {
		log.Print("LED disabled or not found; networking continues")
		return
	}
	for _, v := range lamps {
		defer v.restore()
	}
	timer := time.NewTicker(200 * time.Millisecond)
	defer timer.Stop()
	last := -1
	tick := 0
	for {
		p := int(l.phase.Load())
		if p != last {
			last = p
			tick = 0
		}
		w := waves[p]
		selected := lamps[w.color]
		if selected == nil {
			for _, key := range []string{"user", "green", "blue", "red"} {
				if lamps[key] != nil {
					selected = lamps[key]
					break
				}
			}
		}
		for _, v := range lamps {
			if v == selected && w.wave[tick%len(w.wave)] == '1' {
				v.show(v.max)
			} else {
				v.show("0")
			}
		}
		tick++
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}
