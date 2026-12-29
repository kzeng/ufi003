package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	worker   = "ufi003-python.service"
	snapshot = "/var/lib/ufi003-scripts/current.py"
	output   = "/run/ufi003-python/output.log"
	python   = "/opt/ufi003-python/bin/python"
)

type script struct {
	ID, Name, Code, Revision string
	Auto                     bool
	Day                      int
	At, Last, Result         string
}
type library struct {
	Items                               []script
	Current, Boot, Started, RunRevision string
}
type job struct {
	Active      bool
	Status      string
	Memory, CPU int64
}
type scripts struct {
	sync.Mutex
	lib                 library
	file, version, boot string
	status              func() (job, error)
	control             func(string) bool
}
type scriptChange struct {
	Op     string
	Script script
}

var pyName = regexp.MustCompile("^[\\p{L}\\p{N}_-][\\p{L}\\p{N}_. -]{0,58}\\.py$")

func (t script) valid() bool {
	if !pyName.MatchString(t.Name) || len(t.Code) > 64<<10 || strings.TrimSpace(t.Code) == "" || strings.ContainsRune(t.Code, 0) || t.Day < 0 || t.Day > 7 {
		return false
	}
	_, err := time.Parse("15:04", t.At)
	return t.At == "" || (len(t.At) == 5 && err == nil)
}

func atomicFile(path string, data []byte, mode os.FileMode) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".python-*")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	if _, e = f.Write(data); e == nil {
		e = f.Chmod(mode)
	}
	if e == nil {
		e = f.Sync()
	}
	cerr := f.Close()
	if e != nil {
		return e
	}
	if cerr != nil {
		return cerr
	}
	return os.Rename(f.Name(), path)
}
func (s *scripts) save(l library) error {
	if s.file != "" {
		b, e := json.Marshal(l)
		if e != nil || atomicFile(s.file, b, 0600) != nil {
			return errors.New("无法写入脚本库，请检查磁盘和权限")
		}
	}
	s.lib = l
	return nil
}
func workerStatus() (job, error) {
	b, ok := command("/usr/bin/systemctl", "show", worker, "-p", "LoadState,ActiveState,MemoryCurrent,CPUUsageNSec,ExecMainStatus,Result")
	m := map[string]string{}
	for _, line := range strings.Split(b, "\n") {
		k, v, _ := strings.Cut(line, "=")
		m[k] = v
	}
	if !ok || m["LoadState"] != "loaded" || m["ActiveState"] == "" {
		return job{}, errors.New("无法读取 Python 服务，请检查安装")
	}
	j := job{}
	switch m["ActiveState"] {
	case "inactive":
		j.Status = "已结束"
	case "failed":
		j.Status = fmt.Sprintf("运行失败 · %s (%s)", m["Result"], m["ExecMainStatus"])
	default:
		j.Active = true
		j.Status = "运行中"
		j.Memory, _ = strconv.ParseInt(m["MemoryCurrent"], 10, 64)
		j.CPU, _ = strconv.ParseInt(m["CPUUsageNSec"], 10, 64)
	}
	return j, nil
}
func tail(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return ""
	}
	const limit = 24 << 10
	b, _ := io.ReadAll(io.NewSectionReader(f, max(0, st.Size()-limit), limit))
	return string(b)
}
func (s *scripts) start(l library, i int) error {
	t := l.Items[i]
	if !t.valid() {
		return errors.New("脚本无效")
	}
	if s.file != "" && atomicFile(snapshot, []byte(t.Code), 0640) != nil {
		return errors.New("无法生成运行副本")
	}
	l.Current = t.ID
	l.RunRevision = t.Revision
	l.Started = time.Now().Format("2006-01-02 15:04:05")
	if e := s.save(l); e != nil {
		return e
	}
	if !s.control("start") {
		l.Current = ""
		if e := s.save(l); e != nil {
			return e
		}
		return errors.New("启动失败，请稍后重试或检查 Python 服务")
	}
	return nil
}
func (s *scripts) change(c scriptChange) (string, error) {
	l, t := s.lib, c.Script
	l.Items = append([]script{}, l.Items...)
	idx := -1
	for i, v := range l.Items {
		if v.ID == t.ID {
			idx = i
		}
	}
	if c.Op == "stop" {
		if t.ID == "" || t.ID != l.Current {
			return "", errors.New("当前运行的脚本已变化")
		}
		if !s.control("stop") {
			return "", errors.New("停止失败，请刷新后检查")
		}
		return t.ID, nil
	}
	if (idx < 0 && (t.ID != "" || c.Op != "save")) || (idx >= 0 && t.Revision != l.Items[idx].Revision) {
		return "", errors.New("脚本已变化，请重新打开")
	}
	switch c.Op {
	case "save":
		// Enabling auto-start takes effect on the next boot.
		if t.Auto {
			l.Boot = s.boot
		}
		if !t.valid() {
			return "", errors.New("请检查文件名、代码和运行时间。支持非空 UTF-8 .py 文件，最大 64 KiB")
		}
		for i, v := range l.Items {
			if i == idx {
				continue
			}
			if strings.EqualFold(v.Name, t.Name) {
				return "", errors.New("已存在同名脚本")
			}
			if t.Auto && v.Auto {
				return "", errors.New("请先取消 " + v.Name + " 的开机自启")
			}
			if t.At != "" && t.At == v.At && (v.Day == 0 || t.Day == 0 || v.Day == t.Day) {
				return "", errors.New("运行时间与 " + v.Name + " 冲突")
			}
		}
		t.Last, t.Result, t.Revision = "", "", secret()[:16]
		if idx < 0 {
			if len(l.Items) >= 16 {
				return "", errors.New("最多保存 16 个脚本")
			}
			t.ID = secret()[:16]
			l.Items = append(l.Items, t)
		} else {
			t.Last, t.Result = l.Items[idx].Last, l.Items[idx].Result
			l.Items[idx] = t
		}
	case "delete", "start":
		j, e := s.status()
		if e != nil {
			return "", e
		}
		if j.Active && (c.Op == "start" || l.Current == t.ID) {
			return "", errors.New("请先停止正在运行的脚本")
		}
		if c.Op == "start" {
			return t.ID, s.start(l, idx)
		}
		if l.Current == t.ID {
			if s.file != "" {
				if e = os.Remove(snapshot); e != nil && !os.IsNotExist(e) {
					return "", errors.New("无法移除运行副本")
				}
			}
			l.Current = ""
		}
		l.Items = append(l.Items[:idx], l.Items[idx+1:]...)
	default:
		return "", errors.New("不支持此操作")
	}
	return t.ID, s.save(l)
}

func (s *scripts) tick(now time.Time, ready bool) {
	s.Lock()
	defer s.Unlock()
	if s.version == "" {
		return
	}
	stamp := now.Format("2006-01-02 15:04")
	for i, t := range s.lib.Items {
		boot := t.Auto && s.boot != "" && s.lib.Boot != s.boot
		due := ready && t.At == now.Format("15:04") && t.Last < stamp && (t.Day == 0 || t.Day == int(now.Weekday()+6)%7+1)
		if !boot && !due {
			continue
		}
		l := s.lib
		l.Items = append([]script{}, l.Items...)
		if boot {
			l.Boot = s.boot
		}
		if due {
			l.Items[i].Last = stamp
		}
		l.Items[i].Result = "已请求"
		if e := s.save(l); e != nil {
			log.Print(e)
			return
		}
		j, e := s.status()
		result := "已启动"
		switch {
		case e != nil:
			result = "无法读取服务"
		case j.Active:
			result = "忙碌，已跳过"
		case s.start(l, i) != nil:
			result = "启动失败"
		}
		l = s.lib
		l.Items = append([]script{}, l.Items...)
		l.Items[i].Result = result
		if e := s.save(l); e != nil {
			log.Print(e)
			return
		}
	}
}
func (s *scripts) run() {
	s.Lock()
	s.file = stateDir + "/scripts.json"
	s.status = workerStatus
	s.control = func(op string) bool {
		_, ok := command("/usr/bin/sudo", "-n", "/usr/bin/systemctl", op, worker)
		return ok
	}
	b, e := os.ReadFile(s.file)
	if !os.IsNotExist(e) && (e != nil || json.Unmarshal(b, &s.lib) != nil) {
		log.Print("cannot read scripts.json, disabling scripts")
		s.Unlock()
		return
	}
	s.boot = read("/proc/sys/kernel/random/boot_id")
	if v, ok := command(python, "-I", "-S", "-V"); ok {
		s.version = v
	}
	s.Unlock()
	for {
		s.tick(time.Now(), synced())
		time.Sleep(10 * time.Second)
	}
}
func (s *scripts) serve(w http.ResponseWriter, r *http.Request, demo bool) {
	var c scriptChange
	if r.Method == "POST" && !readJSON(w, r, &c) {
		return
	}
	s.Lock()
	defer s.Unlock()
	if demo && s.version == "" {
		s.version = "Python 3.11 · 演示"
		s.status = func() (job, error) { return job{Status: "仅预览"}, nil }
		s.control = func(string) bool { return true }
	}
	if s.version == "" {
		fail(w, 503, "脚本服务未就绪，请检查 python3-venv、python.sh 和面板日志")
		return
	}
	if r.Method == "POST" {
		id, e := s.change(c)
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		if c.Op == "save" {
			// Return exactly the revision that was saved, even with multiple browser tabs.
			for _, t := range s.lib.Items {
				if t.ID == id {
					reply(w, 200, t)
					return
				}
			}
		}
		reply(w, 200, id)
		return
	}
	id := r.URL.Query().Get("id")
	if id != "" {
		for _, v := range s.lib.Items {
			if v.ID == id {
				reply(w, 200, v)
				return
			}
		}
		fail(w, 404, "找不到此脚本")
		return
	}
	j, e := s.status()
	if e != nil {
		fail(w, 503, e.Error())
		return
	}
	l := s.lib
	l.Items = append([]script{}, l.Items...)
	for i := range l.Items {
		l.Items[i].Code = ""
	}
	out := ""
	if l.Current != "" && !demo {
		out = tail(output)
	}
	reply(w, 200, map[string]any{"Library": l, "Job": j, "Version": s.version, "Log": out, "Synced": demo || synced()})
}
