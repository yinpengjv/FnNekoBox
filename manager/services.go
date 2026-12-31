package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// ServiceProbe describes one reachability check performed through the local
// mixed proxy port after the core starts.
type ServiceProbe struct {
	ID    string
	Name  string
	Badge string
	URL   string
}

type ServiceResult struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Badge     string `json:"badge"`
	URL       string `json:"url"`
	OK        bool   `json:"ok"`
	Status    int    `json:"status"`
	LatencyMs int64  `json:"latencyMs"`
	Error     string `json:"error,omitempty"`
}

var serviceProbes = []ServiceProbe{
	{"google", "Google", "G", "http://www.gstatic.com/generate_204"},
	{"github", "GitHub", "GH", "https://github.com/"},
	{"youtube", "YouTube", "YT", "https://www.youtube.com/"},
	{"chatgpt", "ChatGPT", "AI", "https://chatgpt.com/"},
}

type serviceState struct {
	mu       sync.Mutex
	testing  bool
	results  []ServiceResult
	testedAt int64
	runSeq   int64
}

var svcState = &serviceState{}

func ServicesSnapshot() (testing bool, results []ServiceResult, testedAt int64) {
	svcState.mu.Lock()
	defer svcState.mu.Unlock()
	out := make([]ServiceResult, len(svcState.results))
	copy(out, svcState.results)
	return svcState.testing, out, svcState.testedAt
}

// StartServiceTests kicks off a background round of reachability probes. It is
// called automatically right after the core becomes ready, and on demand from
// the panel. A newer run supersedes an older one via runSeq.
func StartServiceTests(r *Runner) {
	if !r.Running() {
		return
	}
	svcState.mu.Lock()
	if svcState.testing {
		svcState.mu.Unlock()
		return
	}
	svcState.testing = true
	svcState.runSeq++
	seq := svcState.runSeq
	svcState.results = nil
	svcState.mu.Unlock()

	port := store.GetSettings().MixedPort
	go func() {
		results := runServiceTests(port)
		svcState.mu.Lock()
		if svcState.runSeq == seq {
			svcState.results = results
			svcState.testedAt = time.Now().Unix()
			svcState.testing = false
		}
		svcState.mu.Unlock()
	}()
}

func runServiceTests(port int) []ServiceResult {
	proxyURL, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
	tr := &http.Transport{
		Proxy: http.ProxyURL(proxyURL),
		DialContext: (&net.Dialer{
			Timeout: 5 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
		ForceAttemptHTTP2:     true,
		DisableKeepAlives:     true,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{
		Transport: tr,
		Timeout:   6 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	results := make([]ServiceResult, len(serviceProbes))
	var wg sync.WaitGroup
	for i, probe := range serviceProbes {
		wg.Add(1)
		go func(i int, p ServiceProbe) {
			defer wg.Done()
			res := ServiceResult{ID: p.ID, Name: p.Name, Badge: p.Badge, URL: p.URL}
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
			if err != nil {
				res.Error = err.Error()
				results[i] = res
				return
			}
			req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36")
			req.Header.Set("Accept", "*/*")
			start := time.Now()
			resp, err := client.Do(req)
			elapsed := time.Since(start)
			if err != nil {
				res.Error = shortErr(err)
				res.LatencyMs = elapsed.Milliseconds()
				results[i] = res
				return
			}
			resp.Body.Close()
			res.LatencyMs = elapsed.Milliseconds()
			res.Status = resp.StatusCode
			res.OK = resp.StatusCode < 500
			if !res.OK {
				res.Error = fmt.Sprintf("HTTP %d", resp.StatusCode)
			}
			results[i] = res
		}(i, probe)
	}
	wg.Wait()
	return results
}

func shortErr(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if len(s) > 160 {
		s = s[:160]
	}
	return s
}
