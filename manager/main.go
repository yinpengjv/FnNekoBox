package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

var (
	appVersion = "1.1.2"
	store      *Store
	runner     *Runner
	coreVer    = "unknown"
)

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func okData(w http.ResponseWriter, data any) {
	writeJSON(w, 200, map[string]any{"ok": true, "data": data})
}

func okMsg(w http.ResponseWriter, extra map[string]any) {
	resp := map[string]any{"ok": true}
	for k, v := range extra {
		resp[k] = v
	}
	writeJSON(w, 200, resp)
}

func fail(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]any{"ok": false, "error": msg})
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	b, err := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(b)) == 0 {
		return fmt.Errorf("请求体为空")
	}
	return json.Unmarshal(b, v)
}

func clashProxy() http.Handler {
	target, _ := url.Parse("http://" + clashAPIAddr)
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		fail(w, 502, "内核接口不可用（请确认内核已启动）: "+err.Error())
	}
	proxy.FlushInterval = 100 * time.Millisecond
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/api/clash")
		if p == "" {
			p = "/"
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = p
		r2.URL.RawQuery = r.URL.RawQuery
		r2.Header.Set("Authorization", "Bearer "+clashAPISecret)
		r2.Host = target.Host
		proxy.ServeHTTP(w, r2)
	})
}

func subView(s Subscription) map[string]any {
	used := s.Upload + s.Download
	return map[string]any{
		"id":        s.ID,
		"name":      s.Name,
		"url":       s.URL,
		"updatedAt": s.UpdatedAt,
		"upload":    s.Upload,
		"download":  s.Download,
		"total":     s.Total,
		"used":      used,
		"expire":    s.Expire,
		"lastError": s.LastError,
		"count":     len(s.Nodes),
	}
}

func apiHandler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		st := runner.Status()
		nodes := store.AllNodes()
		subs := store.ListSubscriptions()
		okData(w, map[string]any{
			"status":             st,
			"appVersion":         appVersion,
			"coreVersion":        coreVer,
			"nodeCount":          len(nodes),
			"subCount":           len(subs),
			"settings":           store.GetSettings(),
			"groupTag":           groupTag,
			"autoTag":            autoTag,
			"clashApiAddr":       clashAPIAddr,
			"dataDir":            store.dir,
			"configPath":         runner.cfgPath(),
			"platform":           "linux-amd64",
			"subscriptions":      len(subs),
			"disclaimerAccepted": store.DisclaimerAccepted(),
			"disclaimerVersion":  disclaimerVersion,
		})
	})

	mux.HandleFunc("/api/disclaimer/accept", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			fail(w, 405, "method not allowed")
			return
		}
		if err := store.AcceptDisclaimer(); err != nil {
			fail(w, 500, "保存失败: "+err.Error())
			return
		}
		okMsg(w, map[string]any{"disclaimerAccepted": true, "disclaimerVersion": disclaimerVersion})
	})

	mux.HandleFunc("/api/traffic", func(w http.ResponseWriter, r *http.Request) {
		snap := Traffic()
		snap.Running = runner.Running()
		okData(w, snap)
	})

	mux.HandleFunc("/api/services", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if !runner.Running() {
				fail(w, 400, "内核未运行，请先启动内核")
				return
			}
			StartServiceTests(runner)
		}
		testing, results, testedAt := ServicesSnapshot()
		okData(w, map[string]any{
			"running":  runner.Running(),
			"testing":  testing,
			"results":  results,
			"testedAt": testedAt,
		})
	})

	mux.HandleFunc("/api/core/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			fail(w, 405, "method not allowed")
			return
		}
		action := strings.TrimPrefix(r.URL.Path, "/api/core/")
		var err error
		switch action {
		case "start":
			err = runner.Start()
		case "stop":
			runner.Stop()
		case "restart":
			err = runner.Restart()
		case "check":
			err = runner.CheckCore()
		default:
			fail(w, 404, "未知操作")
			return
		}
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		okData(w, runner.Status())
	})

	mux.HandleFunc("/api/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			okData(w, store.GetSettings())
			return
		}
		if r.Method != http.MethodPost {
			fail(w, 405, "method not allowed")
			return
		}
		cur := store.GetSettings()
		var ns Settings
		if err := readJSON(r, &ns); err != nil {
			fail(w, 400, "参数错误: "+err.Error())
			return
		}
		// keep values not sent by the client
		if ns.MixedPort == 0 {
			ns.MixedPort = cur.MixedPort
		}
		if ns.TestURL == "" {
			ns.TestURL = cur.TestURL
		}
		if ns.Mode == "" {
			ns.Mode = cur.Mode
		}
		if err := store.UpdateSettings(ns); err != nil {
			fail(w, 400, err.Error())
			return
		}
		warn := ""
		running := runner.Running()
		if running {
			if err := runner.Restart(); err != nil {
				warn = "设置已保存，但内核重启失败: " + err.Error()
			}
		} else {
			// stale error from an earlier failed start should not linger
			runner.ResetError()
		}
		okMsg(w, map[string]any{"settings": store.GetSettings(), "warning": warn, "running": runner.Running()})
	})

	mux.HandleFunc("/api/subscriptions", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			list := store.ListSubscriptions()
			out := make([]map[string]any, 0, len(list))
			for _, s := range list {
				out = append(out, subView(s))
			}
			okData(w, out)
		case http.MethodPost:
			var req struct {
				Name    string `json:"name"`
				URL     string `json:"url"`
				Content string `json:"content"`
			}
			if err := readJSON(r, &req); err != nil {
				fail(w, 400, "参数错误: "+err.Error())
				return
			}
			req.URL = strings.TrimSpace(req.URL)
			req.Name = strings.TrimSpace(req.Name)
			req.Content = strings.TrimSpace(req.Content)

			var data []byte
			var meta SubMeta
			subURL := req.URL
			if req.Content != "" {
				data = []byte(req.Content)
				subURL = "" // pasted content has no source url
			} else {
				var err error
				data, meta, err = FetchSubscription(req.URL)
				if err != nil {
					fail(w, 400, err.Error())
					return
				}
			}
			obs, skipped, err := ParseSubscription(data)
			if err != nil {
				fail(w, 400, err.Error())
				return
			}
			used := store.usedNamesFor("")
			nodes := outboundsToNodes(obs, used)
			name := req.Name
			if name == "" {
				name = meta.Name // suggested by Content-Disposition
			}
			// replace existing subscription with the same URL when adding by url
			sub, err := store.UpsertSubscription("", name, subURL, nodes, meta, "")
			if err != nil {
				fail(w, 500, "保存订阅失败: "+err.Error())
				return
			}
			warn := ""
			if runner.Running() {
				if err := runner.Restart(); err != nil {
					warn = "订阅已导入，但内核重启失败: " + err.Error()
				}
			}
			okMsg(w, map[string]any{"subscription": subView(sub), "nodes": len(nodes), "skipped": skipped, "warning": warn})
		default:
			fail(w, 405, "method not allowed")
		}
	})

	mux.HandleFunc("/api/subscriptions/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/api/subscriptions/")
		parts := strings.Split(strings.Trim(rest, "/"), "/")
		id := parts[0]
		if id == "" {
			fail(w, 404, "缺少订阅 ID")
			return
		}
		if r.Method == http.MethodDelete && len(parts) == 1 {
			if !store.DeleteSubscription(id) {
				fail(w, 404, "订阅不存在")
				return
			}
			warn := ""
			if runner.Running() {
				if err := runner.Restart(); err != nil {
					warn = "订阅已删除，但内核重启失败: " + err.Error()
				}
			}
			okMsg(w, map[string]any{"warning": warn})
			return
		}
		if r.Method == http.MethodPost && len(parts) == 2 && parts[1] == "update" {
			var sub *Subscription
			for _, s := range store.ListSubscriptions() {
				if s.ID == id {
					cp := s
					sub = &cp
					break
				}
			}
			if sub == nil {
				fail(w, 404, "订阅不存在")
				return
			}
			if sub.URL == "" {
				fail(w, 400, "该订阅是手动粘贴导入的，没有源链接可更新")
				return
			}
			data, meta, err := FetchSubscription(sub.URL)
			if err != nil {
				_, _ = store.UpsertSubscription(id, sub.Name, sub.URL, nil, SubMeta{}, err.Error())
				fail(w, 400, err.Error())
				return
			}
			obs, skipped, err := ParseSubscription(data)
			if err != nil {
				_, _ = store.UpsertSubscription(id, sub.Name, sub.URL, nil, SubMeta{}, err.Error())
				fail(w, 400, err.Error())
				return
			}
			used := store.usedNamesFor(id)
			nodes := outboundsToNodes(obs, used)
			updated, err := store.UpsertSubscription(id, sub.Name, sub.URL, nodes, meta, "")
			if err != nil {
				fail(w, 500, "保存订阅失败: "+err.Error())
				return
			}
			warn := ""
			if runner.Running() {
				if err := runner.Restart(); err != nil {
					warn = "订阅已更新，但内核重启失败: " + err.Error()
				}
			}
			okMsg(w, map[string]any{"subscription": subView(updated), "nodes": len(nodes), "skipped": skipped, "warning": warn})
			return
		}
		fail(w, 404, "未知操作")
	})

	mux.HandleFunc("/api/nodes", func(w http.ResponseWriter, r *http.Request) {
		nodes := store.AllNodes()
		out := make([]map[string]any, 0, len(nodes))
		for _, n := range nodes {
			out = append(out, map[string]any{
				"name":   n.Name,
				"type":   n.Type,
				"server": n.Server,
				"port":   n.Port,
			})
		}
		okData(w, map[string]any{
			"nodes":    out,
			"groupTag": groupTag,
			"autoTag":  autoTag,
		})
	})

	mux.HandleFunc("/api/select", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			fail(w, 405, "method not allowed")
			return
		}
		var req struct {
			Name string `json:"name"`
		}
		if err := readJSON(r, &req); err != nil {
			fail(w, 400, "参数错误")
			return
		}
		if strings.TrimSpace(req.Name) == "" {
			fail(w, 400, "节点名称不能为空")
			return
		}
		if !runner.Running() {
			fail(w, 400, "内核未运行，请先启动内核")
			return
		}
		body, _ := json.Marshal(map[string]any{"name": req.Name})
		req2, _ := http.NewRequest(http.MethodPut, "http://"+clashAPIAddr+"/proxies/"+url.PathEscape(groupTag), bytes.NewReader(body))
		req2.Header.Set("Authorization", "Bearer "+clashAPISecret)
		req2.Header.Set("Content-Type", "application/json")
		cli := &http.Client{Timeout: 5 * time.Second}
		resp, err := cli.Do(req2)
		if err != nil {
			fail(w, 502, "切换节点失败: "+err.Error())
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 300 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			fail(w, 400, fmt.Sprintf("切换节点失败: %s", strings.TrimSpace(string(b))))
			return
		}
		okData(w, map[string]any{"selected": req.Name})
	})

	mux.HandleFunc("/api/logs", func(w http.ResponseWriter, r *http.Request) {
		afterStr := r.URL.Query().Get("after")
		var after int64
		_, _ = fmt.Sscanf(afterStr, "%d", &after)
		lines, last := runner.Logs.Since(after)
		okData(w, map[string]any{"lines": lines, "last": last})
	})

	// Delay test for a single node through the core's Clash API. Doing it on
	// the server avoids URL-encoding issues with node names containing "/".
	mux.HandleFunc("/api/delay", func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("name")
		if name == "" {
			fail(w, 400, "缺少节点名称")
			return
		}
		if !runner.Running() {
			fail(w, 400, "内核未运行")
			return
		}
		timeout := r.URL.Query().Get("timeout")
		if timeout == "" {
			timeout = "5000"
		}
		testURL := r.URL.Query().Get("url")
		if testURL == "" {
			testURL = store.GetSettings().TestURL
		}
		target := fmt.Sprintf("http://%s/proxies/%s/delay?timeout=%s&url=%s", clashAPIAddr, url.PathEscape(name), url.QueryEscape(timeout), url.QueryEscape(testURL))
		req2, err := http.NewRequest(http.MethodGet, target, nil)
		if err != nil {
			fail(w, 400, "无效请求: "+err.Error())
			return
		}
		req2.Header.Set("Authorization", "Bearer "+clashAPISecret)
		cli := &http.Client{Timeout: 12 * time.Second}
		resp, err := cli.Do(req2)
		if err != nil {
			fail(w, 504, "测速超时: "+err.Error())
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if resp.StatusCode == http.StatusOK {
			w.WriteHeader(200)
			_, _ = w.Write(b)
			return
		}
		msg := strings.TrimSpace(string(b))
		if msg == "" {
			msg = fmt.Sprintf("测速失败 HTTP %d", resp.StatusCode)
		}
		writeJSON(w, 400, map[string]any{"ok": false, "error": msg})
	})

	mux.Handle("/api/clash/", clashProxy())

	return mux
}

// staticHandler serves the embedded web panel. It handles both the gateway
// prefixed path (/app/fnnekobox/ui/...) and bare paths (/ui/...) so the UI can
// be opened directly on a debug port too.
func staticHandler() http.Handler {
	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		panic(err)
	}
	files := http.FileServer(http.FS(sub))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		for _, prefix := range []string{"/app/fnnekobox", "/app/nekobox"} {
			if strings.HasPrefix(p, prefix) {
				p = strings.TrimPrefix(p, prefix)
				break
			}
		}
		if p == "" || p == "/" {
			http.Redirect(w, r, "./ui/", http.StatusFound)
			return
		}
		if p == "/ui" {
			http.Redirect(w, r, "./ui/", http.StatusFound)
			return
		}
		p = strings.TrimPrefix(p, "/ui")
		if p == "" {
			p = "/"
		}
		// serve index.html for the SPA root
		if p == "/" || p == "/index.html" {
			w.Header().Set("Cache-Control", "no-cache")
		}
		r2 := r.Clone(r.Context())
		r2.URL.Path = p
		files.ServeHTTP(w, r2)
	})
}

func rootHandler() http.Handler {
	api := apiHandler()
	static := staticHandler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		for _, prefix := range []string{"/app/fnnekobox", "/app/nekobox"} {
			if strings.HasPrefix(p, prefix) {
				p2 := strings.TrimPrefix(p, prefix)
				if p2 == "" {
					p2 = "/"
				}
				r2 := r.Clone(r.Context())
				r2.URL.Path = p2
				r = r2
				break
			}
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			api.ServeHTTP(w, r)
			return
		}
		static.ServeHTTP(w, r)
	})
}

func detectCoreVersion(corePath string) string {
	out, err := exec.Command(corePath, "version").CombinedOutput()
	if err != nil {
		return "unknown"
	}
	line := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
	line = strings.TrimSpace(line)
	if line == "" {
		return "unknown"
	}
	return line
}

func main() {
	var (
		dataDir  = flag.String("dir", "", "数据目录 (fnOS: $TRIM_PKGVAR)")
		appDir   = flag.String("app", "", "应用目录 (fnOS: $TRIM_APPDEST)")
		corePath = flag.String("core", "", "sing-box 内核路径 (默认 <app>/sing-box)")
		sockPath = flag.String("socket", "", "unix socket 监听路径 (fnOS 网关)")
		httpAddr = flag.String("http", "", "额外的 TCP 调试监听地址，如 127.0.0.1:8787")
		showVer  = flag.Bool("version", false, "打印版本")
	)
	flag.Parse()
	if *showVer {
		fmt.Printf("fnnekobox-server %s\n", appVersion)
		return
	}
	if *dataDir == "" {
		log.Fatal("缺少 -dir 参数")
	}
	absData, err := filepath.Abs(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	absApp := *appDir
	if absApp != "" {
		absApp, _ = filepath.Abs(absApp)
	}
	if *corePath == "" {
		if absApp != "" {
			*corePath = filepath.Join(absApp, "sing-box")
		} else {
			*corePath = filepath.Join(absData, "sing-box")
		}
	}
	coreVer = detectCoreVersion(*corePath)
	store, err = NewStore(absData, absApp, coreVer)
	if err != nil {
		log.Fatalf("初始化数据目录失败: %v", err)
	}
	runner = NewRunner(store, *corePath, absData)
	runner.Logs.Add(fmt.Sprintf("[manager] fnnekobox-server %s 启动, core=%s, data=%s", appVersion, coreVer, absData))
	StartTrafficSampler(runner)

	h := rootHandler()

	var servers []*http.Server
	if *sockPath != "" {
		_ = os.Remove(*sockPath)
		ln, err := net.Listen("unix", *sockPath)
		if err != nil {
			log.Fatalf("监听 unix socket 失败 %s: %v", *sockPath, err)
		}
		_ = os.Chmod(*sockPath, 0666)
		srv := &http.Server{Handler: h, ReadHeaderTimeout: 15 * time.Second}
		servers = append(servers, srv)
		go func() {
			if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
				log.Printf("unix socket 服务退出: %v", err)
			}
		}()
		runner.Logs.Add("[manager] 网关 socket: " + *sockPath)
	}
	if *httpAddr != "" {
		ln, err := net.Listen("tcp", *httpAddr)
		if err != nil {
			log.Fatalf("监听 %s 失败: %v", *httpAddr, err)
		}
		srv := &http.Server{Handler: h, ReadHeaderTimeout: 15 * time.Second}
		servers = append(servers, srv)
		go func() {
			if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
				log.Printf("http 服务退出: %v", err)
			}
		}()
		runner.Logs.Add("[manager] 调试监听: http://" + *httpAddr)
	}
	if len(servers) == 0 {
		log.Fatal("至少需要 -socket 或 -http 之一")
	}

	// autostart the core
	if st := store.GetSettings(); st.AutoStart {
		go func() {
			time.Sleep(300 * time.Millisecond)
			if err := runner.Start(); err != nil {
				runner.Logs.Add("[manager] 自动启动内核失败: " + err.Error())
			}
		}()
	}

	// wait for shutdown signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt, syscall.SIGTERM)
	<-sigCh
	runner.Logs.Add("[manager] 收到退出信号，正在关闭 ...")
	runner.Stop()
	for _, srv := range servers {
		_ = srv.Close()
	}
	if *sockPath != "" {
		_ = os.Remove(*sockPath)
	}
}
