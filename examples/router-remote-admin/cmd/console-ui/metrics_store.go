package main

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

type recordedPoint struct {
	Timestamp    int64   `json:"ts"`
	SystemCPU    float64 `json:"sys_cpu"`
	SystemMemPct float64 `json:"sys_mem_pct"`
	MemUsedMB    float64 `json:"mem_used_mb"`
	Load1        float64 `json:"load_1"`
	AppCPU       float64 `json:"app_cpu"`
	AppMemPct    float64 `json:"app_mem_pct"`
	AppRSSMB     float64 `json:"app_rss_mb"`
}

type rangeStats struct {
	SysCPUAvg    float64 `json:"sys_cpu_avg"`
	SysCPUMax    float64 `json:"sys_cpu_max"`
	SysMemAvg    float64 `json:"sys_mem_avg"`
	SysMemMax    float64 `json:"sys_mem_max"`
	AppCPUAvg    float64 `json:"app_cpu_avg"`
	AppCPUMax    float64 `json:"app_cpu_max"`
	AppRSSAvgMB  float64 `json:"app_rss_avg_mb"`
	AppRSSMaxMB  float64 `json:"app_rss_max_mb"`
}

type metricsStore struct {
	filePath  string
	retention time.Duration

	mu        sync.RWMutex
	points    []recordedPoint
	lastPrune time.Time
}

func newMetricsStore(stateDir string, retention time.Duration) *metricsStore {
	if retention <= 0 {
		retention = 7 * 24 * time.Hour
	}
	s := &metricsStore{
		filePath:  filepath.Join(stateDir, "metrics_history.jsonl"),
		retention: retention,
		lastPrune: time.Now(),
	}
	s.loadFromDisk()
	return s
}

func (s *metricsStore) loadFromDisk() {
	f, err := os.Open(s.filePath)
	if err != nil {
		return
	}
	defer f.Close()

	cutoff := time.Now().Add(-s.retention).Unix()
	var loaded []recordedPoint
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 4096), 256*1024)
	for sc.Scan() {
		var pt recordedPoint
		if json.Unmarshal(sc.Bytes(), &pt) == nil && pt.Timestamp >= cutoff {
			loaded = append(loaded, pt)
		}
	}
	s.mu.Lock()
	s.points = loaded
	s.mu.Unlock()
	if len(loaded) > 0 {
		log.Printf("[metrics-store] Loaded %d persisted telemetry samples from %s", len(loaded), s.filePath)
	}
}

func (s *metricsStore) appendPoint(pt recordedPoint) {
	if pt.Timestamp <= 0 {
		pt.Timestamp = time.Now().Unix()
	}

	s.mu.Lock()
	s.points = append(s.points, pt)
	needCompact := time.Since(s.lastPrune) >= 1*time.Hour
	if needCompact {
		cutoff := time.Now().Add(-s.retention).Unix()
		idx := 0
		for idx < len(s.points) && s.points[idx].Timestamp < cutoff {
			idx++
		}
		if idx > 0 {
			s.points = append([]recordedPoint(nil), s.points[idx:]...)
		}
		s.lastPrune = time.Now()
	}
	snapshotForCompact := []recordedPoint(nil)
	if needCompact {
		snapshotForCompact = append([]recordedPoint(nil), s.points...)
	}
	s.mu.Unlock()

	if needCompact {
		s.rewriteFile(snapshotForCompact)
		return
	}

	raw, err := json.Marshal(pt)
	if err != nil {
		return
	}
	f, err := os.OpenFile(s.filePath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(append(raw, '\n'))
	_ = f.Close()
}

func (s *metricsStore) rewriteFile(pts []recordedPoint) {
	tmp := s.filePath + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	bw := bufio.NewWriter(f)
	for _, pt := range pts {
		if raw, err := json.Marshal(pt); err == nil {
			_, _ = bw.Write(raw)
			_ = bw.WriteByte('\n')
		}
	}
	_ = bw.Flush()
	_ = f.Close()
	_ = os.Rename(tmp, s.filePath)
}

func parseRangeDuration(r string) (string, time.Duration) {
	switch r {
	case "1h":
		return "1h", 1 * time.Hour
	case "6h":
		return "6h", 6 * time.Hour
	case "24h":
		return "24h", 24 * time.Hour
	case "7d":
		return "7d", 7 * 24 * time.Hour
	default:
		return "1h", 1 * time.Hour
	}
}

func (s *metricsStore) queryRaw(dur time.Duration) []recordedPoint {
	cutoff := time.Now().Add(-dur).Unix()
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []recordedPoint
	for _, pt := range s.points {
		if pt.Timestamp >= cutoff {
			out = append(out, pt)
		}
	}
	return out
}

func computeStats(pts []recordedPoint) rangeStats {
	if len(pts) == 0 {
		return rangeStats{}
	}
	var st rangeStats
	var sumSysCPU, sumSysMem, sumAppCPU, sumAppRSS float64
	for _, p := range pts {
		sumSysCPU += p.SystemCPU
		sumSysMem += p.SystemMemPct
		sumAppCPU += p.AppCPU
		sumAppRSS += p.AppRSSMB
		if p.SystemCPU > st.SysCPUMax {
			st.SysCPUMax = p.SystemCPU
		}
		if p.SystemMemPct > st.SysMemMax {
			st.SysMemMax = p.SystemMemPct
		}
		if p.AppCPU > st.AppCPUMax {
			st.AppCPUMax = p.AppCPU
		}
		if p.AppRSSMB > st.AppRSSMaxMB {
			st.AppRSSMaxMB = p.AppRSSMB
		}
	}
	n := float64(len(pts))
	st.SysCPUAvg = round1(sumSysCPU / n)
	st.SysCPUMax = round1(st.SysCPUMax)
	st.SysMemAvg = round1(sumSysMem / n)
	st.SysMemMax = round1(st.SysMemMax)
	st.AppCPUAvg = round1(sumAppCPU / n)
	st.AppCPUMax = round1(st.AppCPUMax)
	st.AppRSSAvgMB = round2(sumAppRSS / n)
	st.AppRSSMaxMB = round2(st.AppRSSMaxMB)
	return st
}

func downsamplePoints(pts []recordedPoint, maxBuckets int) []recordedPoint {
	if len(pts) <= maxBuckets || maxBuckets <= 0 {
		return pts
	}
	out := make([]recordedPoint, 0, maxBuckets)
	step := float64(len(pts)) / float64(maxBuckets)
	for i := 0; i < maxBuckets; i++ {
		start := int(float64(i) * step)
		end := int(float64(i+1) * step)
		if end > len(pts) {
			end = len(pts)
		}
		if start >= end {
			continue
		}
		var agg recordedPoint
		count := float64(end - start)
		for j := start; j < end; j++ {
			agg.SystemCPU += pts[j].SystemCPU
			agg.SystemMemPct += pts[j].SystemMemPct
			agg.MemUsedMB += pts[j].MemUsedMB
			agg.Load1 += pts[j].Load1
			agg.AppCPU += pts[j].AppCPU
			agg.AppMemPct += pts[j].AppMemPct
			agg.AppRSSMB += pts[j].AppRSSMB
		}
		agg.Timestamp = pts[end-1].Timestamp
		agg.SystemCPU = round1(agg.SystemCPU / count)
		agg.SystemMemPct = round1(agg.SystemMemPct / count)
		agg.MemUsedMB = round1(agg.MemUsedMB / count)
		agg.Load1 = round2(agg.Load1 / count)
		agg.AppCPU = round1(agg.AppCPU / count)
		agg.AppMemPct = round2(agg.AppMemPct / count)
		agg.AppRSSMB = round2(agg.AppRSSMB / count)
		out = append(out, agg)
	}
	return out
}

func (a *consoleApp) startMetricsRecorder(ctx context.Context, interval time.Duration) {
	if interval < 2*time.Second {
		interval = 10 * time.Second
	}
	recordOnce := func() {
		addr := a.getMetricsFwdAddr()
		if addr == "" {
			return
		}
		reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, "http://"+addr+"/metrics", nil)
		if err != nil {
			return
		}
		resp, err := a.httpClient.Do(req)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return
		}
		var snap struct {
			SystemCPUPct   float64 `json:"system_cpu_percent"`
			MemUsedPercent float64 `json:"mem_used_percent"`
			MemUsedMB      float64 `json:"mem_used_mb"`
			Load1          float64 `json:"load_1"`
			AppCPUPercent  float64 `json:"app_cpu_percent"`
			AppMemPercent  float64 `json:"app_mem_percent"`
			AppRSSMB       float64 `json:"app_rss_mb"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
			return
		}
		a.store.appendPoint(recordedPoint{
			Timestamp:    time.Now().Unix(),
			SystemCPU:    snap.SystemCPUPct,
			SystemMemPct: snap.MemUsedPercent,
			MemUsedMB:    snap.MemUsedMB,
			Load1:        snap.Load1,
			AppCPU:       snap.AppCPUPercent,
			AppMemPct:    snap.AppMemPercent,
			AppRSSMB:     snap.AppRSSMB,
		})
	}

	// Capture an initial sample shortly after startup once tunnel stabilizes.
	select {
	case <-ctx.Done():
		return
	case <-time.After(4 * time.Second):
		recordOnce()
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			recordOnce()
		}
	}
}

func (a *consoleApp) handleMetricsHistory(w http.ResponseWriter, r *http.Request) {
	rangeKey, dur := parseRangeDuration(r.URL.Query().Get("range"))
	raw := a.store.queryRaw(dur)
	stats := computeStats(raw)
	sampled := downsamplePoints(raw, 120)
	writeJSON(w, http.StatusOK, map[string]any{
		"range":          rangeKey,
		"total_samples":  len(raw),
		"retention_days": int(a.store.retention.Hours() / 24),
		"stats":          stats,
		"points":         sampled,
	})
}

func (a *consoleApp) handleMetricsExport(w http.ResponseWriter, r *http.Request) {
	rangeKey, dur := parseRangeDuration(r.URL.Query().Get("range"))
	raw := a.store.queryRaw(dur)

	filename := fmt.Sprintf("router-metrics-%s-%s.csv", rangeKey, time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))

	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"timestamp_utc",
		"system_cpu_pct",
		"system_mem_pct",
		"system_mem_used_mb",
		"load_1m",
		"app_cpu_pct",
		"app_mem_pct",
		"app_rss_mb",
	})
	for _, p := range raw {
		_ = cw.Write([]string{
			time.Unix(p.Timestamp, 0).UTC().Format(time.RFC3339),
			strconv.FormatFloat(p.SystemCPU, 'f', 1, 64),
			strconv.FormatFloat(p.SystemMemPct, 'f', 1, 64),
			strconv.FormatFloat(p.MemUsedMB, 'f', 1, 64),
			strconv.FormatFloat(p.Load1, 'f', 2, 64),
			strconv.FormatFloat(p.AppCPU, 'f', 1, 64),
			strconv.FormatFloat(p.AppMemPct, 'f', 2, 64),
			strconv.FormatFloat(p.AppRSSMB, 'f', 2, 64),
		})
	}
	cw.Flush()
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10.0
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100.0
}
