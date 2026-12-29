package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	iface    = "wlan0"
	host     = "192.168.4.1"
	apName   = "ufi003-node"
	apID     = "ufi003-setup"
	profiles = "/etc/NetworkManager/system-connections"
	runDir   = "/run/ufi003"
)

type network struct {
	SSID   string
	Signal int
}
type credential struct{ SSID, Password string }
type profile struct{ ID, UUID, SSID string }
type radio struct {
	ctx                       context.Context
	execFn                    func(string, ...string) (string, error)
	ipFn                      func() string
	runtimeDir, persistentDir string
}

func systemRadio(ctx context.Context) radio {
	return radio{ctx: ctx, runtimeDir: "/run/NetworkManager/system-connections", persistentDir: profiles}
}

var uuidPattern = regexp.MustCompile("^[a-fA-F0-9-]{36}$")

func (r radio) run(sec int, name string, args ...string) (string, error) {
	if r.execFn != nil {
		return r.execFn(name, args...)
	}
	c, cancel := context.WithTimeout(r.ctx, time.Duration(sec)*time.Second)
	defer cancel()
	command := exec.CommandContext(c, name, args...)
	command.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "PAGER=cat")
	b, e := command.Output()
	return strings.TrimSuffix(string(b), "\n"), e
}
func (r radio) nm(sec int, args ...string) (string, error) {
	flags := []string{"-w", strconv.Itoa(sec), "-c", "no"}
	for _, a := range args {
		if a == "-g" {
			return r.run(sec+2, "nmcli", append(flags, args...)...)
		}
	}
	return r.run(sec+2, "nmcli", append(append(flags, "-t"), args...)...)
}
func split(s string) []string {
	fields := []string{""}
	esc := false
	for _, ch := range s {
		if esc {
			esc = false
		} else if ch == '\\' {
			esc = true
			continue
		} else if ch == ':' {
			fields = append(fields, "")
			continue
		}
		fields[len(fields)-1] += string(ch)
	}
	return fields
}
func validSSID(s string) bool {
	return utf8.ValidString(s) && len(s) > 0 && len(s) <= 32 && !strings.ContainsAny(s, "\r\n\x00") && strings.TrimSpace(s) != ""
}
func valid(c credential) bool {
	if !validSSID(c.SSID) || len(c.Password) < 8 || len(c.Password) > 63 {
		return false
	}
	for _, ch := range c.Password {
		if ch < 32 || ch > 126 {
			return false
		}
	}
	return true
}
func parseScan(out string) []network {
	best := map[string]int{}
	for _, line := range strings.Split(out, "\n") {
		f := split(line)
		if len(f) != 3 || !validSSID(f[0]) || !strings.Contains(f[2], "WPA2") || strings.Contains(f[2], "802.1X") || strings.Contains(f[2], "EAP") {
			continue
		}
		v, e := strconv.Atoi(f[1])
		if e != nil || v < 0 || v > 100 {
			continue
		}
		if prev, ok := best[f[0]]; !ok || prev < v {
			best[f[0]] = v
		}
	}
	a := []network{}
	for s, v := range best {
		a = append(a, network{s, v})
	}
	sort.Slice(a, func(i, j int) bool {
		if a[i].Signal == a[j].Signal {
			return a[i].SSID < a[j].SSID
		}
		return a[i].Signal > a[j].Signal
	})
	return a
}
func (r radio) scan() []network {
	s, e := r.nm(9, "-e", "yes", "-f", "SSID,SIGNAL,SECURITY", "device", "wifi", "list", "ifname", iface, "--rescan", "yes")
	if e != nil {
		return nil
	}
	return parseScan(s)
}
func (r radio) clients() []profile {
	out, e := r.nm(4, "-f", "NAME,UUID,TYPE", "con", "show")
	if e != nil {
		return nil
	}
	var all []profile
	for _, s := range strings.Split(out, "\n") {
		f := split(s)
		if len(f) != 3 || !uuidPattern.MatchString(f[1]) || (f[2] != "802-11-wireless" && f[2] != "wifi") || f[0] == apID || f[0] == "hotspot" {
			continue
		}
		v, e := r.nm(3, "-e", "no", "-g", "802-11-wireless.mode,802-11-wireless.ssid,connection.autoconnect,connection.interface-name", "con", "show", "uuid", f[1])
		a := strings.Split(v, "\n")
		if e != nil || len(a) < 3 || !(a[0] == "infrastructure" || a[0] == "") || !validSSID(a[1]) || a[2] != "yes" {
			continue
		}
		if len(a) > 3 && a[3] != "" && a[3] != iface {
			continue
		}
		all = append(all, profile{f[0], f[1], a[1]})
	}
	return all
}
func (r radio) current() string {
	out, e := r.nm(4, "-f", "UUID,DEVICE", "con", "show", "--active")
	if e != nil {
		return ""
	}
	for _, line := range strings.Split(out, "\n") {
		f := split(line)
		if len(f) == 2 && f[1] == iface {
			return f[0]
		}
	}
	return ""
}
func (r radio) address() string {
	if r.ipFn != nil {
		return r.ipFn()
	}
	i, e := net.InterfaceByName(iface)
	if e != nil {
		return ""
	}
	aa, _ := i.Addrs()
	for _, a := range aa {
		v, _, _ := net.ParseCIDR(a.String())
		if v.To4() != nil && v.IsGlobalUnicast() {
			return v.String()
		}
	}
	return ""
}
func (r radio) linked() bool {
	ip := r.address()
	if ip == "" || strings.HasPrefix(ip, "192.168.5.") {
		return false
	}
	route, e := r.run(3, "ip", "-4", "route", "show", "default", "dev", iface)
	return e == nil && strings.HasPrefix(route, "default ")
}
func (r radio) up(uuid string, sec int) bool {
	_, e := r.nm(sec, "con", "up", "uuid", uuid, "ifname", iface)
	return e == nil && r.current() == uuid && r.linked()
}
func (r radio) disconnect() { _, _ = r.nm(6, "device", "disconnect", iface) }
func (r radio) remove(uuid string) {
	if uuidPattern.MatchString(uuid) {
		_, _ = r.nm(5, "con", "delete", "uuid", uuid)
	}
}
func randomID() string {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		panic("system random unavailable")
	}
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// Encode the SSID as a NetworkManager byte list, not INI or shell syntax.
func keyfile(id string, c credential, ap bool) string {
	var ssid strings.Builder
	for _, b := range []byte(c.SSID) {
		fmt.Fprintf(&ssid, "%d;", b)
	}
	psk := strings.NewReplacer("\\", "\\\\", " ", "\\s").Replace(c.Password)
	mode, ipv4, name := "mode=infrastructure", "method=auto\nmay-fail=false", "ufi003-saved-"+id[:8]
	if ap {
		mode = "mode=ap\nband=bg"
		ipv4 = "method=manual\naddress1=" + host + "/24\nnever-default=true"
		name = apID
	}
	return fmt.Sprintf("[connection]\nid=%s\nuuid=%s\ntype=wifi\ninterface-name=wlan0\nautoconnect=false\n\n[wifi]\n%s\nssid=%s\n\n[wifi-security]\nkey-mgmt=wpa-psk\nproto=rsn;\npsk=%s\n\n[ipv4]\n%s\n\n[ipv6]\nmethod=disabled\n", name, id, mode, ssid.String(), psk, ipv4)
}

// New credentials remain in /run until confirmed. No secrets in argv or logs.
func (r radio) stage(c credential, ap bool) (string, string, error) {
	if !valid(c) {
		return "", "", fmt.Errorf("invalid input")
	}
	uuid := randomID()
	dir := r.runtimeDir
	if e := os.MkdirAll(dir, 0700); e != nil {
		return "", "", e
	}
	path := filepath.Join(dir, "ufi003-"+uuid+".nmconnection")
	if e := os.WriteFile(path, []byte(keyfile(uuid, c, ap)), 0600); e != nil {
		return "", "", e
	}
	if _, e := r.nm(5, "con", "load", path); e != nil {
		os.Remove(path)
		return "", "", e
	}
	return uuid, path, nil
}
func (r radio) join(c credential) bool {
	old := r.clients()
	uuid, path, e := r.stage(c, false)
	if e != nil {
		return false
	}
	dst := filepath.Join(r.persistentDir, filepath.Base(path))
	ok := false
	defer func() {
		if !ok {
			r.remove(uuid)
			os.Remove(dst)
		}
		os.Remove(path)
	}()
	if !r.up(uuid, 20) {
		return false
	}
	// Use a persistent keyfile only after DHCP succeeded, then reload this UUID.
	data := strings.Replace(keyfile(uuid, c, false), "autoconnect=false", "autoconnect=true\nautoconnect-priority=100", 1)
	tmp := dst + ".tmp"
	defer os.Remove(tmp)
	if os.WriteFile(tmp, []byte(data), 0600) != nil || os.Rename(tmp, dst) != nil {
		return false
	}
	if os.Remove(path) != nil {
		return false
	}
	if _, e = r.nm(6, "con", "load", dst); e != nil {
		return false
	}
	if r.current() != uuid || !r.linked() {
		if !r.up(uuid, 18) {
			return false
		}
	}
	ok = true
	for _, p := range old {
		if p.SSID == c.SSID && p.ID == "ufi003-saved-"+p.UUID[:8] {
			r.remove(p.UUID)
		}
	}
	return true
}
