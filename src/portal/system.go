package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type coreUsage struct {
	Name    string
	Percent int
}

type storageUsage struct {
	Label string
	Used  int64
	Total int64
}

type sysInfo struct {
	Kernel        string
	Processor     string
	Board         string
	RootFS        string
	Cores         []coreUsage
	Load          string
	SampleSec     float64
	MemTotal      int64
	MemUsed       int64
	MemAvailable  int64
	MemCached     int64
	MemBuffers    int64
	SwapTotal     int64
	SwapUsed      int64
	Storage       []storageUsage
	ConntrackUsed int64
	ConntrackMax  int64
}

type procEntry struct {
	PID     string
	Command string
	CPU     string
	Mem     string
}

type logReply struct {
	Source  string
	Text    string
	Lines   int
	Updated string
}

type cpuSample struct {
	total uint64
	idle  uint64
}

var (
	cpuMu     sync.Mutex
	prevCPU   map[string]cpuSample
	prevCPUTs time.Time
)

func parseCPUInfo(text string) (processor, board string) {
	for _, line := range strings.Split(text, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		switch k {
		case "model name", "Processor":
			if processor == "" && v != "" {
				processor = v
			}
		case "Hardware":
			if board == "" && v != "" {
				board = v
			}
		}
	}
	return processor, board
}

func parseStatLines(text string) map[string]cpuSample {
	out := map[string]cpuSample{}
	for _, line := range strings.Split(text, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 5 || !strings.HasPrefix(fields[0], "cpu") || fields[0] == "cpu" {
			continue
		}
		var total, idle uint64
		for i, f := range fields[1:] {
			v, err := strconv.ParseUint(f, 10, 64)
			if err != nil {
				continue
			}
			total += v
			if i == 3 || i == 4 { // idle + iowait
				idle += v
			}
		}
		out[fields[0]] = cpuSample{total: total, idle: idle}
	}
	return out
}

func computeCoreUsage(prev, curr map[string]cpuSample) []coreUsage {
	var cores []coreUsage
	for i := 0; i < 64; i++ {
		key := fmt.Sprintf("cpu%d", i)
		c, ok := curr[key]
		if !ok {
			break
		}
		pct := 0
		if p, had := prev[key]; had && c.total > p.total {
			dt := float64(c.total - p.total)
			di := float64(0)
			if c.idle >= p.idle {
				di = float64(c.idle - p.idle)
			}
			pct = int(((dt - di) / dt * 100.0) + 0.5)
			if pct < 0 {
				pct = 0
			} else if pct > 100 {
				pct = 100
			}
		}
		cores = append(cores, coreUsage{Name: fmt.Sprintf("Core %d", i), Percent: pct})
	}
	return cores
}

func readCoreUsage() ([]coreUsage, float64) {
	cpuMu.Lock()
	defer cpuMu.Unlock()
	curr := parseStatLines(fileText("/proc/stat"))
	now := time.Now()
	if len(prevCPU) == 0 || now.Sub(prevCPUTs) > 30*time.Second {
		time.Sleep(220 * time.Millisecond)
		next := parseStatLines(fileText("/proc/stat"))
		prevCPU = next
		prevCPUTs = time.Now()
		return computeCoreUsage(curr, next), 0.22
	}
	elapsed := now.Sub(prevCPUTs).Seconds()
	if elapsed < 0.2 {
		elapsed = 0.2
	}
	cores := computeCoreUsage(prevCPU, curr)
	prevCPU = curr
	prevCPUTs = now
	return cores, elapsed
}

func parseMeminfo(text string) (total, used, avail, cached, buffers, swapTotal, swapUsed int64) {
	vals := map[string]int64{}
	for _, line := range strings.Split(text, "\n") {
		k, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		v, err := strconv.ParseInt(fields[0], 10, 64)
		if err == nil {
			vals[strings.TrimSpace(k)] = v * 1024
		}
	}
	total = vals["MemTotal"]
	avail = vals["MemAvailable"]
	if avail == 0 {
		avail = vals["MemFree"] + vals["Buffers"] + vals["Cached"]
	}
	if total >= avail {
		used = total - avail
	}
	cached = vals["Cached"]
	buffers = vals["Buffers"]
	swapTotal = vals["SwapTotal"]
	if swapTotal >= vals["SwapFree"] {
		swapUsed = swapTotal - vals["SwapFree"]
	}
	return
}

func parseRootFS(mounts string) string {
	for _, line := range strings.Split(mounts, "\n") {
		f := strings.Fields(line)
		if len(f) >= 3 && f[1] == "/" {
			return f[2]
		}
	}
	return ""
}

func parseDFOutput(text string) []storageUsage {
	labels := map[string]string{
		"/usrdata": "Persistent (/usrdata)",
		"/configs": "Configs (/configs)",
		"/tmp":     "Temporary (/tmp, in memory)",
	}
	order := []string{"/usrdata", "/configs", "/tmp"}
	found := map[string]storageUsage{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 6 {
			continue
		}
		mnt := f[5]
		label, ok := labels[mnt]
		if !ok {
			continue
		}
		totalK, e1 := strconv.ParseInt(f[1], 10, 64)
		usedK, e2 := strconv.ParseInt(f[2], 10, 64)
		if e1 != nil || e2 != nil || totalK <= 0 {
			continue
		}
		found[mnt] = storageUsage{Label: label, Used: usedK * 1024, Total: totalK * 1024}
	}
	var out []storageUsage
	for _, mnt := range order {
		if s, ok := found[mnt]; ok {
			out = append(out, s)
		}
	}
	return out
}

func parsePSOutput(text string) []procEntry {
	var out []procEntry
	lines := strings.Split(text, "\n")
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		if f[0] == "PID" || f[1] == "ps" {
			continue
		}
		out = append(out, procEntry{PID: f[0], Command: f[1], CPU: f[2], Mem: f[3]})
		if len(out) >= 25 {
			break
		}
	}
	return out
}

func tailLines(text string, maxLines, maxBytes int) (string, int) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return "", 0
	}
	lines := strings.Split(text, "\n")
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	joined := strings.Join(lines, "\n")
	if len(joined) > maxBytes {
		joined = joined[len(joined)-maxBytes:]
		if idx := strings.IndexByte(joined, '\n'); idx >= 0 {
			joined = joined[idx+1:]
		}
		lines = strings.Split(joined, "\n")
	}
	return joined, len(lines)
}

func readSysInfo() sysInfo {
	var out sysInfo
	if k, err := execLocal(2, "uname", "-r"); err == nil {
		out.Kernel = strings.TrimSpace(k)
	}
	out.Processor, out.Board = parseCPUInfo(fileText("/proc/cpuinfo"))
	out.RootFS = parseRootFS(fileText("/proc/mounts"))
	out.Cores, out.SampleSec = readCoreUsage()
	if f := strings.Fields(fileText("/proc/loadavg")); len(f) >= 3 {
		out.Load = f[0] + " · " + f[1] + " · " + f[2]
	}
	out.MemTotal, out.MemUsed, out.MemAvailable, out.MemCached, out.MemBuffers, out.SwapTotal, out.SwapUsed = parseMeminfo(fileText("/proc/meminfo"))
	if df, err := execLocal(3, "df", "-k", "/usrdata", "/configs", "/tmp"); err == nil {
		out.Storage = parseDFOutput(df)
	}
	out.ConntrackUsed, _ = strconv.ParseInt(strings.TrimSpace(fileText("/proc/sys/net/netfilter/nf_conntrack_count")), 10, 64)
	out.ConntrackMax, _ = strconv.ParseInt(strings.TrimSpace(fileText("/proc/sys/net/netfilter/nf_conntrack_max")), 10, 64)
	return out
}

func readProcesses() []procEntry {
	out, err := execLocal(3, "ps", "-eo", "pid,comm,pcpu,pmem", "--sort=-pcpu")
	if err != nil {
		return []procEntry{}
	}
	return parsePSOutput(out)
}

func readLogs(source string) logReply {
	if source != "kernel" && source != "services" {
		source = "system"
	}
	var raw string
	switch source {
	case "kernel":
		raw, _ = execLocal(3, "dmesg")
	case "services":
		raw, _ = execLocal(4, "systemctl", "status", "--no-pager", "-n", "12", "esim-portal.service", "aod-offload.service")
	default:
		if b, err := os.ReadFile("/var/log/messages"); err == nil {
			raw = string(b)
		} else {
			raw, _ = execLocal(3, "dmesg")
		}
	}
	txt, count := tailLines(raw, 180, 32768)
	return logReply{Source: source, Text: txt, Lines: count, Updated: time.Now().Format("15:04:05")}
}
