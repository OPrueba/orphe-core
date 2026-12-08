package main

import (
	"bufio"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

type processMetric struct {
	Name       string  `json:"name"`
	PID        int     `json:"pid"`
	CPUPercent float64 `json:"cpu_percent"`
	RSSKB      uint64  `json:"rss_kb"`
	RSSMB      float64 `json:"rss_mb"`
	VmSizeKB   uint64  `json:"vm_size_kb"`
	MemPercent float64 `json:"mem_percent"`
	Threads    int     `json:"threads"`
	OpenFDs    int     `json:"open_fds"`
}

type diskMetric struct {
	Mount       string  `json:"mount"`
	TotalMB     float64 `json:"total_mb"`
	UsedMB      float64 `json:"used_mb"`
	AvailMB     float64 `json:"avail_mb"`
	UsedPercent float64 `json:"used_percent"`
}

type historyPoint struct {
	Timestamp     int64   `json:"ts"`
	SystemCPU     float64 `json:"sys_cpu"`
	SystemMemPct  float64 `json:"sys_mem_pct"`
	AppCPU        float64 `json:"app_cpu"`
	AppMemPct     float64 `json:"app_mem_pct"`
	AppRSSMB      float64 `json:"app_rss_mb"`
}

type routerMetrics struct {
	Model          string          `json:"model"`
	Firmware       string          `json:"firmware"`
	Kernel         string          `json:"kernel"`
	CPUCores       int             `json:"cpu_cores"`
	UptimeSeconds  float64         `json:"uptime_seconds"`
	Load1          float64         `json:"load_1"`
	Load5          float64         `json:"load_5"`
	Load15         float64         `json:"load_15"`
	SystemCPUPct   float64         `json:"system_cpu_percent"`
	MemTotalKB     uint64          `json:"mem_total_kb"`
	MemUsedKB      uint64          `json:"mem_used_kb"`
	MemAvailKB     uint64          `json:"mem_avail_kb"`
	MemCachedKB    uint64          `json:"mem_cached_kb"`
	MemTotalMB     float64         `json:"mem_total_mb"`
	MemUsedMB      float64         `json:"mem_used_mb"`
	MemAvailMB     float64         `json:"mem_avail_mb"`
	MemUsedPercent float64         `json:"mem_used_percent"`
	AppCPUPercent  float64         `json:"app_cpu_percent"`
	AppRSSKB       uint64          `json:"app_rss_kb"`
	AppRSSMB       float64         `json:"app_rss_mb"`
	AppMemPercent  float64         `json:"app_mem_percent"`
	Processes      []processMetric `json:"processes"`
	Disks          []diskMetric    `json:"disks"`
	History        []historyPoint  `json:"history"`
	SampledAt      string          `json:"sampled_at"`
}

type metricsCollector struct {
	agentPID int
	orphePID int
	model    string
	firmware string
	kernel   string
	cpuCores int

	mu             sync.RWMutex
	latest         routerMetrics
	history        []historyPoint
	prevSysTotal   uint64
	prevSysIdle    uint64
	prevProcTicks  map[int]uint64
	hasPrevSample  bool
}

func newMetricsCollector(orphePID int) *metricsCollector {
	mc := &metricsCollector{
		agentPID:      os.Getpid(),
		orphePID:      orphePID,
		model:         readRouterCommand("nvram", "get", "productid"),
		firmware:      readRouterCommand("nvram", "get", "firmver"),
		kernel:        readRouterCommand("uname", "-r"),
		cpuCores:      countCPUCores(),
		prevProcTicks: make(map[int]uint64),
	}
	if mc.model == "" {
		if h, err := os.Hostname(); err == nil {
			mc.model = h
		} else {
			mc.model = "ASUSWRT"
		}
	}
	if mc.cpuCores <= 0 {
		mc.cpuCores = 1
	}
	mc.sampleOnce()
	return mc
}

func (m *metricsCollector) start(ctx context.Context) {
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			m.sampleOnce()
		}
	}
}

func (m *metricsCollector) snapshot() routerMetrics {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := m.latest
	out.History = append([]historyPoint(nil), m.history...)
	return out
}

func (m *metricsCollector) sampleOnce() {
	sysTotal, sysIdle := readSystemCPUTicks()
	memTotal, memFree, memAvail, memCached := readMemInfo()
	if memAvail == 0 && memFree > 0 {
		memAvail = memFree + memCached
	}
	var memUsed uint64
	if memTotal > memAvail {
		memUsed = memTotal - memAvail
	}
	memPct := 0.0
	if memTotal > 0 {
		memPct = round1(float64(memUsed) * 100.0 / float64(memTotal))
	}

	l1, l5, l15 := readLoadAvg()
	uptime := readUptime()

	m.mu.Lock()
	defer m.mu.Unlock()

	var deltaTotal uint64
	sysCPUPct := 0.0
	if m.hasPrevSample && sysTotal > m.prevSysTotal {
		deltaTotal = sysTotal - m.prevSysTotal
		deltaIdle := uint64(0)
		if sysIdle >= m.prevSysIdle {
			deltaIdle = sysIdle - m.prevSysIdle
		}
		if deltaTotal > 0 && deltaTotal >= deltaIdle {
			sysCPUPct = round1(float64(deltaTotal-deltaIdle) * 100.0 / float64(deltaTotal))
		}
	}

	targets := []struct {
		name string
		pid  int
	}{
		{"router-agent", m.agentPID},
		{"orphe-core", m.orphePID},
	}

	var procs []processMetric
	var appCPUPct float64
	var appRSSKB uint64

	for _, t := range targets {
		if t.pid <= 0 {
			continue
		}
		rssKB, vmSizeKB, threads := readProcStatus(t.pid)
		ticks := readProcCPUTicks(t.pid)
		openFDs := countOpenFDs(t.pid)

		procCPU := 0.0
		if m.hasPrevSample && deltaTotal > 0 {
			if prev, ok := m.prevProcTicks[t.pid]; ok && ticks >= prev {
				procCPU = round1(float64(ticks-prev) * 100.0 / float64(deltaTotal))
			}
		}
		m.prevProcTicks[t.pid] = ticks

		procMemPct := 0.0
		if memTotal > 0 {
			procMemPct = round2(float64(rssKB) * 100.0 / float64(memTotal))
		}

		procs = append(procs, processMetric{
			Name:       t.name,
			PID:        t.pid,
			CPUPercent: procCPU,
			RSSKB:      rssKB,
			RSSMB:      round2(float64(rssKB) / 1024.0),
			VmSizeKB:   vmSizeKB,
			MemPercent: procMemPct,
			Threads:    threads,
			OpenFDs:    openFDs,
		})
		appCPUPct += procCPU
		appRSSKB += rssKB
	}

	m.prevSysTotal = sysTotal
	m.prevSysIdle = sysIdle
	m.hasPrevSample = true

	appMemPct := 0.0
	if memTotal > 0 {
		appMemPct = round2(float64(appRSSKB) * 100.0 / float64(memTotal))
	}
	appCPUPct = round1(appCPUPct)
	appRSSMB := round2(float64(appRSSKB) / 1024.0)

	var disks []diskMetric
	for _, mount := range []string{"/jffs", "/tmp"} {
		if dm, ok := readDiskStat(mount); ok {
			disks = append(disks, dm)
		}
	}

	now := time.Now().UTC()
	pt := historyPoint{
		Timestamp:    now.Unix(),
		SystemCPU:    sysCPUPct,
		SystemMemPct: memPct,
		AppCPU:       appCPUPct,
		AppMemPct:    appMemPct,
		AppRSSMB:     appRSSMB,
	}
	m.history = append(m.history, pt)
	if len(m.history) > 60 {
		m.history = m.history[len(m.history)-60:]
	}

	m.latest = routerMetrics{
		Model:          m.model,
		Firmware:       m.firmware,
		Kernel:         m.kernel,
		CPUCores:       m.cpuCores,
		UptimeSeconds:  uptime,
		Load1:          l1,
		Load5:          l5,
		Load15:         l15,
		SystemCPUPct:   sysCPUPct,
		MemTotalKB:     memTotal,
		MemUsedKB:      memUsed,
		MemAvailKB:     memAvail,
		MemCachedKB:    memCached,
		MemTotalMB:     round1(float64(memTotal) / 1024.0),
		MemUsedMB:      round1(float64(memUsed) / 1024.0),
		MemAvailMB:     round1(float64(memAvail) / 1024.0),
		MemUsedPercent: memPct,
		AppCPUPercent:  appCPUPct,
		AppRSSKB:       appRSSKB,
		AppRSSMB:       appRSSMB,
		AppMemPercent:  appMemPct,
		Processes:      procs,
		Disks:          disks,
		SampledAt:      now.Format(time.RFC3339),
	}
}

func readSystemCPUTicks() (total, idle uint64) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return 0, 0
	}
	fields := strings.Fields(sc.Text())
	if len(fields) < 5 || fields[0] != "cpu" {
		return 0, 0
	}
	for i := 1; i < len(fields); i++ {
		v, _ := strconv.ParseUint(fields[i], 10, 64)
		total += v
		if i == 4 || i == 5 { // idle + iowait
			idle += v
		}
	}
	return total, idle
}

func countCPUCores() int {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 1
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	cores := 0
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "cpu") && len(line) > 3 && line[3] >= '0' && line[3] <= '9' {
			cores++
		}
	}
	return cores
}

func readMemInfo() (total, free, avail, cached uint64) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		val, _ := strconv.ParseUint(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			total = val
		case "MemFree:":
			free = val
		case "MemAvailable:":
			avail = val
		case "Cached:":
			cached = val
		}
	}
	return
}

func readLoadAvg() (l1, l5, l15 float64) {
	raw, err := os.ReadFile("/proc/loadavg")
	if err != nil {
		return
	}
	fields := strings.Fields(string(raw))
	if len(fields) >= 3 {
		l1, _ = strconv.ParseFloat(fields[0], 64)
		l5, _ = strconv.ParseFloat(fields[1], 64)
		l15, _ = strconv.ParseFloat(fields[2], 64)
	}
	return
}

func readUptime() float64 {
	raw, err := os.ReadFile("/proc/uptime")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(raw))
	if len(fields) >= 1 {
		v, _ := strconv.ParseFloat(fields[0], 64)
		return v
	}
	return 0
}

func readProcStatus(pid int) (rssKB, vmSizeKB uint64, threads int) {
	f, err := os.Open(filepath.Join("/proc", strconv.Itoa(pid), "status"))
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		switch fields[0] {
		case "VmRSS:":
			rssKB, _ = strconv.ParseUint(fields[1], 10, 64)
		case "VmSize:":
			vmSizeKB, _ = strconv.ParseUint(fields[1], 10, 64)
		case "Threads:":
			threads, _ = strconv.Atoi(fields[1])
		}
	}
	return
}

func readProcCPUTicks(pid int) uint64 {
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0
	}
	s := string(raw)
	idx := strings.LastIndex(s, ")")
	if idx < 0 || idx+2 >= len(s) {
		return 0
	}
	fields := strings.Fields(s[idx+2:])
	// After ") ", field index 11 is utime (#14), index 12 is stime (#15)
	if len(fields) < 13 {
		return 0
	}
	utime, _ := strconv.ParseUint(fields[11], 10, 64)
	stime, _ := strconv.ParseUint(fields[12], 10, 64)
	return utime + stime
}

func countOpenFDs(pid int) int {
	entries, err := os.ReadDir(filepath.Join("/proc", strconv.Itoa(pid), "fd"))
	if err != nil {
		return 0
	}
	return len(entries)
}

func readDiskStat(mount string) (diskMetric, bool) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(mount, &st); err != nil || st.Blocks == 0 {
		return diskMetric{}, false
	}
	bsize := uint64(st.Bsize)
	total := float64(st.Blocks*bsize) / (1024 * 1024)
	avail := float64(st.Bavail*bsize) / (1024 * 1024)
	used := float64((st.Blocks-st.Bfree)*bsize) / (1024 * 1024)
	pct := 0.0
	if total > 0 {
		pct = round1(used * 100.0 / total)
	}
	return diskMetric{
		Mount:       mount,
		TotalMB:     round1(total),
		UsedMB:      round1(used),
		AvailMB:     round1(avail),
		UsedPercent: pct,
	}, true
}

func readRouterCommand(name string, args ...string) string {
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func round1(v float64) float64 {
	return float64(int(v*10+0.5)) / 10.0
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100.0
}
