package main

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"time"
)

// TrafficSnapshot is the live proxy throughput of the running core, sampled
// from the Clash API /connections totals once per second.
type TrafficSnapshot struct {
	Running   bool    `json:"running"`
	UpRate    float64 `json:"upRate"`   // bytes per second
	DownRate  float64 `json:"downRate"` // bytes per second
	UpPeak    float64 `json:"upPeak"`
	DownPeak  float64 `json:"downPeak"`
	UpTotal   int64   `json:"upTotal"`
	DownTotal int64   `json:"downTotal"`
	UpdatedAt int64   `json:"updatedAt"`
	// UpHistory/DownHistory hold one sample per second (bytes/s), oldest first.
	UpHistory   []float64 `json:"upHistory"`
	DownHistory []float64 `json:"downHistory"`
}

const trafficHistMax = 60

func appendHist(h []float64, v float64) []float64 {
	h = append(h, v)
	if len(h) > trafficHistMax {
		h = h[len(h)-trafficHistMax:]
	}
	return h
}

var (
	trafficMu    sync.Mutex
	trafficSnap  = TrafficSnapshot{}
	clashHTTP    = &http.Client{Timeout: 900 * time.Millisecond}
	trafficPrevU int64
	trafficPrevD int64
	trafficPrevT time.Time
	trafficReady bool
)

func clashGetJSON(path string, out any) error {
	req, err := http.NewRequest(http.MethodGet, "http://"+clashAPIAddr+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+clashAPISecret)
	resp, err := clashHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512))
		return errStatus(resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4*1024*1024)).Decode(out)
}

type errStatus int

func (e errStatus) Error() string { return "clash api status " + http.StatusText(int(e)) }

type connectionsTotals struct {
	DownloadTotal int64 `json:"downloadTotal"`
	UploadTotal   int64 `json:"uploadTotal"`
}

func trafficResetLocked() {
	trafficReady = false
	trafficPrevU, trafficPrevD = 0, 0
	trafficSnap = TrafficSnapshot{UpdatedAt: time.Now().Unix()}
}

// StartTrafficSampler polls the core every second and maintains rates/peaks.
func StartTrafficSampler(r *Runner) {
	go func() {
		t := time.NewTicker(1 * time.Second)
		defer t.Stop()
		for range t.C {
			sampleTraffic(r)
		}
	}()
}

func sampleTraffic(r *Runner) {
	running := r.Running()
	trafficMu.Lock()
	defer trafficMu.Unlock()
	if !running {
		if trafficSnap.Running || trafficReady {
			trafficResetLocked()
		}
		trafficSnap.Running = false
		return
	}
	var totals connectionsTotals
	if err := clashGetJSON("/connections", &totals); err != nil {
		// core may still be starting or shutting down; do not zero totals
		trafficSnap.Running = true
		trafficSnap.UpRate, trafficSnap.DownRate = 0, 0
		trafficSnap.UpHistory = appendHist(trafficSnap.UpHistory, 0)
		trafficSnap.DownHistory = appendHist(trafficSnap.DownHistory, 0)
		trafficSnap.UpdatedAt = time.Now().Unix()
		return
	}
	now := time.Now()
	if !trafficReady || totals.UploadTotal < trafficPrevU || totals.DownloadTotal < trafficPrevD {
		// first sample of this core process
		trafficReady = true
		trafficPrevU, trafficPrevD = totals.UploadTotal, totals.DownloadTotal
		trafficPrevT = now
		trafficSnap = TrafficSnapshot{
			Running: true, UpTotal: totals.UploadTotal, DownTotal: totals.DownloadTotal,
			UpdatedAt: now.Unix(), UpHistory: []float64{0}, DownHistory: []float64{0},
		}
		return
	}
	dt := now.Sub(trafficPrevT).Seconds()
	if dt < 0.2 {
		dt = 0.2
	}
	du := float64(totals.UploadTotal - trafficPrevU)
	dd := float64(totals.DownloadTotal - trafficPrevD)
	if du < 0 {
		du = 0
	}
	if dd < 0 {
		dd = 0
	}
	upRate, downRate := du/dt, dd/dt
	trafficPrevU, trafficPrevD = totals.UploadTotal, totals.DownloadTotal
	trafficPrevT = now
	trafficSnap.Running = true
	trafficSnap.UpRate, trafficSnap.DownRate = upRate, downRate
	if upRate > trafficSnap.UpPeak {
		trafficSnap.UpPeak = upRate
	}
	if downRate > trafficSnap.DownPeak {
		trafficSnap.DownPeak = downRate
	}
	trafficSnap.UpTotal = totals.UploadTotal
	trafficSnap.DownTotal = totals.DownloadTotal
	trafficSnap.UpHistory = appendHist(trafficSnap.UpHistory, upRate)
	trafficSnap.DownHistory = appendHist(trafficSnap.DownHistory, downRate)
	trafficSnap.UpdatedAt = now.Unix()
}

func Traffic() TrafficSnapshot {
	trafficMu.Lock()
	defer trafficMu.Unlock()
	cp := trafficSnap
	cp.UpdatedAt = time.Now().Unix()
	return cp
}
