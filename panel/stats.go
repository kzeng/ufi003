package main

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type process struct {
	PID, Name string
	KB        int
}
type zone struct {
	Name    string
	Celsius float64
}
type disk struct {
	Path        string
	Total, Used int
}
type device struct {
	History                                                                    []int
	Host, OS, Kernel, Model, Clock, WiFi, IPv4, USB, Load                      string
	Total, Available, Swap, SwapFree, Uptime, Cores, Processes, Frequency, CPU int
	Temps                                                                      []zone
	Disks                                                                      []disk
	Top                                                                        []process
	Synced                                                                     bool
}
type collector struct {
	mu   sync.Mutex
	data device
}

func (c *collector) get() device { c.mu.Lock(); defer c.mu.Unlock(); return c.data }
func read(path string) string {
	b, _ := os.ReadFile(path)
	return strings.Trim(string(b), "\x00 \n\r\t")
}
func number(s string) int { i, _ := strconv.Atoi(s); return i }
func command(name string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	b, err := cmd.Output()
	return strings.TrimSpace(string(b)), err == nil
}
func synced() bool { _, e := os.Stat("/run/systemd/timesync/synchronized"); return e == nil }
func measure() (d device, total, idle int) {
	d.Host, _ = os.Hostname()
	d.Kernel = read("/proc/sys/kernel/osrelease")
	d.Model = read("/sys/firmware/devicetree/base/model")
	for _, s := range strings.Split(read("/etc/os-release"), "\n") {
		if strings.HasPrefix(s, "PRETTY_NAME=") {
			d.OS = strings.Trim(strings.TrimPrefix(s, "PRETTY_NAME="), `"`)
		}
	}
	d.Cores = runtime.NumCPU()
	d.CPU = -1
	d.Frequency = number(read("/sys/devices/system/cpu/cpu0/cpufreq/scaling_cur_freq")) / 1000
	d.Clock = time.Now().Format("2006-01-02 15:04:05 MST")
	d.Synced = synced()
	if i, err := net.InterfaceByName("wlan0"); err == nil {
		addresses, _ := i.Addrs()
		for _, addr := range addresses {
			if ip, _, _ := net.ParseCIDR(addr.String()); ip.To4() != nil {
				d.IPv4 = ip.String()
			}
		}
	}
	if i, err := net.InterfaceByName("usb0"); err == nil {
		addresses, _ := i.Addrs()
		for _, addr := range addresses {
			if ip, _, _ := net.ParseCIDR(addr.String()); ip.To4() != nil {
				d.USB = ip.String()
			}
		}
	}
	d.Uptime = number(strings.Split(read("/proc/uptime"), ".")[0])
	if f := strings.Fields(read("/proc/loadavg")); len(f) >= 3 {
		d.Load = strings.Join(f[:3], "  ")
	}
	if f := strings.Fields(strings.Split(read("/proc/stat"), "\n")[0]); len(f) >= 9 {
		for _, v := range f[1:9] {
			total += number(v)
		}
		idle = number(f[4]) + number(f[5])
	}
	m := map[string]int{}
	for _, line := range strings.Split(read("/proc/meminfo"), "\n") {
		if f := strings.Fields(line); len(f) > 1 {
			m[f[0]] = number(f[1])
		}
	}
	d.Total = m["MemTotal:"]
	d.Available = m["MemAvailable:"]
	d.Swap = m["SwapTotal:"]
	d.SwapFree = m["SwapFree:"]
	zones, _ := filepath.Glob("/sys/class/thermal/thermal_zone*")
	for _, z := range zones {
		if v, e := strconv.Atoi(read(z + "/temp")); e == nil {
			d.Temps = append(d.Temps, zone{read(z + "/type"), float64(v) / 1000})
		}
	}
	if out, ok := command("/usr/bin/df", "-Pk", "/", "/boot"); ok {
		for _, line := range strings.Split(out, "\n") {
			f := strings.Fields(line)
			if len(f) == 6 && number(f[1]) > 0 {
				d.Disks = append(d.Disks, disk{f[5], number(f[1]), number(f[2])})
			}
		}
	}
	files, _ := filepath.Glob("/proc/[0-9]*/status")
	for _, path := range files {
		txt := read(path)
		if txt == "" {
			continue
		}
		d.Processes++
		var p process
		for _, line := range strings.Split(txt, "\n") {
			a := strings.Fields(line)
			if len(a) < 2 {
				continue
			}
			switch a[0] {
			case "Name:":
				p.Name = strings.Join(a[1:], " ")
			case "Pid:":
				p.PID = a[1]
			case "VmRSS:":
				p.KB = number(a[1])
			}
		}
		if p.KB > 0 {
			d.Top = append(d.Top, p)
		}
	}
	sort.Slice(d.Top, func(i, j int) bool { return d.Top[i].KB > d.Top[j].KB })
	return
}
func (c *collector) run() {
	t, i := 0, 0
	var changed time.Time
	var wifi string
	var history []int
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		d, total, idle := measure()
		if total > t && t > 0 {
			d.CPU = max(0, min(100, 100-100*(idle-i)/(total-t)))
		}
		if d.CPU >= 0 {
			history = append(history, d.CPU)
			if len(history) > 25 {
				history = history[1:]
			}
			d.History = append([]int(nil), history...)
		}
		// The portal state is root-only. Check its mtime before invoking
		// the single fixed read command to avoid repeated sudo audit logs.
		if info, err := os.Stat("/run/ufi003/state"); err != nil {
			changed = time.Time{}
			wifi = ""
		} else if !info.ModTime().Equal(changed) {
			wifi = read("/run/ufi003/state")
			if wifi == "" {
				wifi, _ = command("/usr/bin/sudo", "-n", "/usr/bin/cat", "/run/ufi003/state")
			}
			changed = info.ModTime()
		}
		d.WiFi = wifi
		t, i = total, idle
		c.mu.Lock()
		c.data = d
		c.mu.Unlock()
		<-ticker.C
	}
}
func sample() device {
	return device{History: []int{12, 8, 12, 11, 23, 11, 29, 35, 22, 11, 14, 7, 8, 9, 9, 19, 22, 47, 35, 17, 15, 24, 14, 13, 18}, Host: "ufi003-node", Model: "ufi-001c/ufi-001b 4G Modem Stick", OS: "Debian GNU/Linux 12 (bookworm)", Kernel: "6.6.0-msm8916", Cores: 4, Frequency: 998, CPU: 18, Load: "0.08  0.12  0.14", Uptime: 193028, USB: "192.168.5.1", IPv4: "192.168.4.1", WiFi: "standby", Total: 324608, Available: 237568, Clock: "2026-12-29 14:06:08 CST", Synced: true, Processes: 104, Temps: []zone{{"modem-thermal", 58}, {"camera-thermal", 56}, {"gpu-thermal", 55}, {"cpu2-3-thermal", 59}, {"cpu0-1-thermal", 60}}, Disks: []disk{{"/", 6081740, 544001}, {"/boot", 15360, 7168}}, Top: []process{{"352", "NetworkManager", 18432}, {"517", "ufi003-panel", 10652}, {"438", "ufi003-portal", 9216}, {"1", "systemd", 8192}, {"627", "sshd", 4920}}}
}
