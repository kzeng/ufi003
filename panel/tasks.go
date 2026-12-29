package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type task struct {
	ID, Name, At, Action string
	Day                  int
	Enabled              bool
	Last, Result         string
}
type edit struct {
	Op, Confirm string
	Task        task
}
type schedule struct {
	mu    sync.Mutex
	items []task
	file  string
}

func (s *schedule) list() []task {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]task{}, s.items...)
}
func (t task) valid() bool {
	_, err := time.Parse("15:04", t.At)
	return err == nil && len(t.At) == 5 && t.Day >= 0 && t.Day <= 7 && strings.TrimSpace(t.Name) != "" && len([]rune(t.Name)) <= 32 && (t.Action == "reboot" || t.Action == "health")
}
func (s *schedule) load() error {
	b, e := os.ReadFile(s.file)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if e = json.Unmarshal(b, &s.items); e != nil {
		return e
	}
	for _, t := range s.items {
		if !t.valid() {
			return errors.New("invalid task data")
		}
	}
	return nil
}
func (s *schedule) save(items []task) error {
	if s.file != "" {
		b, e := json.Marshal(items)
		if e != nil {
			return e
		}
		f, e := os.CreateTemp(filepath.Dir(s.file), "tasks-*")
		if e != nil {
			return e
		}
		defer os.Remove(f.Name())
		_, e = f.Write(b)
		if e == nil {
			e = f.Sync()
		}
		closeErr := f.Close()
		if e != nil {
			return e
		}
		if closeErr != nil {
			return closeErr
		}
		if e = os.Rename(f.Name(), s.file); e != nil {
			return e
		}
	}
	s.items = items
	return nil
}
func (s *schedule) change(c edit) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := append([]task{}, s.items...)
	t := c.Task
	idx := -1
	for i, v := range items {
		if v.ID == t.ID {
			idx = i
			break
		}
	}
	if idx < 0 && t.ID != "" {
		return errors.New("任务已变化，请刷新")
	}
	switch c.Op {
	case "delete":
		if idx < 0 {
			return errors.New("任务不存在")
		}
		items = append(items[:idx], items[idx+1:]...)
	case "save":
		if !t.valid() {
			return errors.New("请检查名称、日期、时间和操作")
		}
		if t.Action == "reboot" && t.Enabled && c.Confirm != "REBOOT" {
			return errors.New("请确认计划重启")
		}
		if idx < 0 {
			if len(items) >= 32 {
				return errors.New("最多保存 32 个任务")
			}
			t.ID = secret()[:16]
			t.Last = ""
			t.Result = ""
			items = append(items, t)
		} else {
			t.Last = items[idx].Last
			t.Result = items[idx].Result
			items[idx] = t
		}
	default:
		return errors.New("未知操作")
	}
	return s.save(items)
}
func reboot() bool {
	_, ok := command("/usr/bin/sudo", "-n", "/usr/bin/systemctl", "--no-block", "reboot")
	return ok
}

func (s *schedule) tick(now time.Time, ready bool, exec func(string) string) {
	if !ready {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items := append([]task{}, s.items...)
	stamp := now.Format("2006-01-02 15:04")
	for i, t := range items {
		if !t.Enabled || t.At != now.Format("15:04") || (t.Day != 0 && t.Day != int(now.Weekday()+6)%7+1) || t.Last >= stamp {
			continue
		}
		// Record the claim before execution, including before a restart.
		items[i].Last = stamp
		items[i].Result = "已请求"
		if e := s.save(append([]task{}, items...)); e != nil {
			log.Print("task skipped: ", e)
			return
		}
		items[i].Result = exec(t.Action)
		log.Print("task ", t.ID, " ", items[i].Result)
		if e := s.save(append([]task{}, items...)); e != nil {
			log.Print("task result: ", e)
		}
	}
}
func (s *schedule) run() {
	for {
		s.tick(time.Now(), synced(), func(action string) string {
			if action == "health" {
				d, _, _ := measure()
				return fmt.Sprintf("可用内存 %d MiB · 进程 %d · 负载 %s", d.Available/1024, d.Processes, d.Load)
			}
			if action == "reboot" && reboot() {
				return "已请求重启"
			}
			return "操作失败"
		})
		time.Sleep(10 * time.Second)
	}
}
