package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// ---------- log ring buffer ----------

type LogEntry struct {
	Seq  int64  `json:"seq"`
	Time string `json:"time"`
	Text string `json:"text"`
}

type LogBuffer struct {
	mu      sync.Mutex
	lines   []LogEntry
	seq     int64
	max     int
	partial string
	file    *os.File
}

func NewLogBuffer(filePath string, max int) *LogBuffer {
	lb := &LogBuffer{max: max}
	if filePath != "" {
		_ = os.MkdirAll(filepath.Dir(filePath), 0755)
		if st, err := os.Stat(filePath); err == nil && st.Size() > 4*1024*1024 {
			_ = os.Remove(filePath)
		}
		if f, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644); err == nil {
			lb.file = f
			fmt.Fprintf(f, "\n===== %s =====\n", time.Now().Format("2006-01-02 15:04:05"))
		}
	}
	return lb
}

func (lb *LogBuffer) Add(text string) {
	now := time.Now().Format("15:04:05")
	lb.mu.Lock()
	defer lb.mu.Unlock()
	lb.seq++
	lb.lines = append(lb.lines, LogEntry{Seq: lb.seq, Time: now, Text: text})
	if len(lb.lines) > lb.max {
		lb.lines = append([]LogEntry(nil), lb.lines[len(lb.lines)-lb.max:]...)
	}
	if lb.file != nil {
		fmt.Fprintf(lb.file, "%s %s\n", now, text)
	}
}

func (lb *LogBuffer) Write(p []byte) (int, error) {
	lb.mu.Lock()
	data := lb.partial + string(p)
	lb.mu.Unlock()
	parts := strings.Split(data, "\n")
	partial := parts[len(parts)-1]
	for _, ln := range parts[:len(parts)-1] {
		ln = strings.TrimRight(ln, "\r")
		if strings.TrimSpace(ln) != "" {
			lb.Add(ln)
		}
	}
	lb.mu.Lock()
	lb.partial = partial
	lb.mu.Unlock()
	return len(p), nil
}

func (lb *LogBuffer) Since(after int64) ([]LogEntry, int64) {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	out := make([]LogEntry, 0, 64)
	for _, e := range lb.lines {
		if e.Seq > after {
			out = append(out, e)
		}
	}
	return out, lb.seq
}

func (lb *LogBuffer) Tail(n int) []LogEntry {
	lb.mu.Lock()
	defer lb.mu.Unlock()
	if n <= 0 || n > len(lb.lines) {
		n = len(lb.lines)
	}
	out := make([]LogEntry, n)
	copy(out, lb.lines[len(lb.lines)-n:])
	return out
}

// ---------- core runner ----------

type Status struct {
	Running   bool   `json:"running"`
	Pid       int    `json:"pid"`
	Uptime    int64  `json:"uptime"`
	MemBytes  int64  `json:"memBytes"`
	CoreVer   string `json:"coreVer"`
	LastError string `json:"lastError"`
	Mode      string `json:"mode"`
	APIPort   string `json:"apiPort"`
}

type Runner struct {
	mu        sync.Mutex
	store     *Store
	corePath  string
	dataDir   string
	cmd       *exec.Cmd
	done      chan struct{}
	stopping  bool
	startedAt time.Time
	lastErr   string
	Logs      *LogBuffer
}

func NewRunner(store *Store, corePath, dataDir string) *Runner {
	return &Runner{
		store:    store,
		corePath: corePath,
		dataDir:  dataDir,
		Logs:     NewLogBuffer(filepath.Join(dataDir, "core.log"), 600),
	}
}

func (r *Runner) cfgPath() string { return filepath.Join(r.dataDir, "config.json") }

func (r *Runner) writeConfig() (string, error) {
	cfg := r.store.BuildConfig()
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	p := r.cfgPath()
	if err := os.WriteFile(p, b, 0644); err != nil {
		return "", err
	}
	return p, nil
}

// CheckCore runs `sing-box check` against the generated config.
func (r *Runner) CheckCore() error {
	p, err := r.writeConfig()
	if err != nil {
		return err
	}
	return r.checkFile(p)
}

func (r *Runner) checkFile(cfgPath string) error {
	cmd := exec.Command(r.corePath, "check", "-c", cfgPath)
	cmd.Dir = r.dataDir
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	setProcAttr(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("无法执行内核: %v", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			msg := strings.TrimSpace(out.String())
			if len(msg) > 1200 {
				msg = msg[len(msg)-1200:]
			}
			if msg == "" {
				msg = err.Error()
			}
			return fmt.Errorf("配置校验失败: %s", msg)
		}
		return nil
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		return fmt.Errorf("配置校验超时")
	}
}

func (r *Runner) Start() error {
	r.mu.Lock()
	cmd, done, err := r.startLocked()
	r.mu.Unlock()
	if err != nil {
		return err
	}
	if err := r.waitReady(cmd, done); err != nil {
		return err
	}
	// auto-run the overseas service reachability checks once the core is up;
	// give the urltest group a moment to pick its first node first
	go func() {
		time.Sleep(2500 * time.Millisecond)
		if r.Running() {
			StartServiceTests(r)
		}
	}()
	return nil
}

// waitReady blocks until the core's Clash API answers (or the process dies).
func (r *Runner) waitReady(cmd *exec.Cmd, done chan struct{}) error {
	deadline := time.NewTimer(6 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(120 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-done:
			r.mu.Lock()
			e := r.lastErr
			r.mu.Unlock()
			if e == "" {
				e = "内核启动后立即退出，请查看日志"
			}
			return fmt.Errorf("%s", e)
		case <-tick.C:
			if clashPing() {
				return nil
			}
		case <-deadline.C:
			if r.Running() {
				return nil // process alive; give the API a little more time
			}
			return fmt.Errorf("内核启动超时")
		}
	}
}

func clashPing() bool {
	cli := &http.Client{Timeout: 800 * time.Millisecond}
	req, err := http.NewRequest(http.MethodGet, "http://"+clashAPIAddr+"/version", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+clashAPISecret)
	resp, err := cli.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
	return resp.StatusCode == http.StatusOK
}

func (r *Runner) startLocked() (*exec.Cmd, chan struct{}, error) {
	if r.cmd != nil {
		return nil, nil, fmt.Errorf("内核已在运行")
	}
	if _, err := os.Stat(r.corePath); err != nil {
		err = fmt.Errorf("内核文件缺失: %s", r.corePath)
		r.lastErr = err.Error()
		r.Logs.Add("[manager] " + err.Error())
		return nil, nil, err
	}
	p, err := r.writeConfig()
	if err != nil {
		r.lastErr = err.Error()
		return nil, nil, err
	}
	r.Logs.Add("[manager] 校验配置 config.json ...")
	if err := r.checkFile(p); err != nil {
		r.lastErr = err.Error()
		r.Logs.Add("[manager] " + err.Error())
		return nil, nil, err
	}
	cmd := exec.Command(r.corePath, "run", "-c", p)
	cmd.Dir = r.dataDir
	cmd.Stdout = r.Logs
	cmd.Stderr = r.Logs
	cmd.Env = append(os.Environ(), "ENABLE_DEPRECATED_SPECIAL_OUTBOUNDS=true")
	setProcAttr(cmd)
	if err := cmd.Start(); err != nil {
		r.lastErr = fmt.Sprintf("启动内核失败: %v", err)
		r.Logs.Add("[manager] " + r.lastErr)
		return nil, nil, fmt.Errorf("%s", r.lastErr)
	}
	r.cmd = cmd
	r.stopping = false
	r.startedAt = time.Now()
	r.lastErr = ""
	r.done = make(chan struct{})
	done := r.done
	r.Logs.Add(fmt.Sprintf("[manager] sing-box 已启动 pid=%d", cmd.Process.Pid))
	go func(c *exec.Cmd, d chan struct{}) {
		err := c.Wait()
		r.mu.Lock()
		if r.cmd == c {
			r.cmd = nil
			if r.stopping {
				r.Logs.Add("[manager] sing-box 已停止")
			} else if r.startedAt.Add(3*time.Second).Before(time.Now()) || err == nil {
				r.Logs.Add(fmt.Sprintf("[manager] sing-box 已退出: %v", err))
			} else {
				r.lastErr = fmt.Sprintf("内核启动后很快退出: %v", err)
				r.Logs.Add("[manager] " + r.lastErr)
			}
		}
		r.mu.Unlock()
		close(d)
	}(cmd, done)
	return cmd, done, nil
}

func (r *Runner) Stop() {
	r.mu.Lock()
	cmd := r.cmd
	done := r.done
	if cmd != nil {
		r.stopping = true
	}
	r.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return
	}
	r.Logs.Add("[manager] 正在停止 sing-box ...")
	_ = terminateProc(cmd)
	select {
	case <-done:
	case <-time.After(6 * time.Second):
		_ = cmd.Process.Kill()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

func (r *Runner) Restart() error {
	r.Stop()
	return r.Start()
}

func (r *Runner) ResetError() {
	r.mu.Lock()
	r.lastErr = ""
	r.mu.Unlock()
}

func (r *Runner) Running() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cmd != nil
}

func (r *Runner) Status() Status {
	r.mu.Lock()
	cmd := r.cmd
	started := r.startedAt
	lastErr := r.lastErr
	r.mu.Unlock()
	st := Status{
		CoreVer:   r.store.coreVer,
		LastError: lastErr,
		APIPort:   clashAPIAddr,
	}
	if cmd != nil && cmd.Process != nil {
		st.Running = true
		st.Pid = cmd.Process.Pid
		st.Uptime = int64(time.Since(started).Seconds())
		st.MemBytes = readMem(st.Pid)
	}
	st.Mode = r.store.GetSettings().Mode
	return st
}
