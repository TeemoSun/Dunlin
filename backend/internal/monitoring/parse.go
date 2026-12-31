package monitoring

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Section markers emitted by the remote script. The script prints
// "DUNLIN-BEGIN <section>" / "DUNLIN-END <section>" around each block of
// data; missing sections and missing lines are simply absent, which the
// parser turns into nil metrics instead of zeros.
const (
	markerPrefix = "DUNLIN-MON "
)

// Section names.
const (
	secCPU         = "cpu"
	secMem         = "mem"
	secLoad        = "load"
	secUptime      = "uptime"
	secProcesses   = "processes"
	secDiskCap     = "diskcap"
	secDiskIO      = "diskio"
	secNet         = "net"
	secTemp        = "temp"
	secTop         = "top"
	secUnsupported = "unsupported"
)

// parseOutput parses the output of the monitoring script. It is deliberately
// lenient: unknown sections and malformed lines are ignored, missing values
// stay nil, and only a completely unusable result returns an error.
// Processes are limited to topN entries.
func parseOutput(output string, topN int) (Sample, error) {
	s := Sample{}
	if topN <= 0 {
		topN = 5
	}
	scanner := bufio.NewScanner(strings.NewReader(output))
	// Some lines (process command names) can be longer than the default 64 KiB
	// token limit in pathological cases; allow up to 256 KiB per line.
	scanner.Buffer(make([]byte, 0, 64*1024), 256*1024)

	section := ""
	unsupported := false
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.HasPrefix(line, markerPrefix) {
			rest := strings.TrimSpace(strings.TrimPrefix(line, markerPrefix))
			if name, ok := strings.CutPrefix(rest, "BEGIN "); ok {
				section = strings.TrimSpace(name)
				continue
			}
			if _, ok := strings.CutPrefix(rest, "END "); ok {
				section = ""
				continue
			}
			continue
		}
		line = strings.TrimSpace(line)
		if line == "" || section == "" {
			continue
		}
		if section == secUnsupported {
			unsupported = true
			continue
		}
		fields := strings.Split(line, "|")
		switch section {
		case secCPU:
			if len(fields) < 2 {
				continue
			}
			// cpu|<busy%>|<iowait%>|<cores>|<window_ms>
			if v, ok := parseFloat(fields[0]); ok {
				s.CPUPct = &v
			}
			if v, ok := parseFloat(fields[1]); ok {
				s.CPUIowaitPct = &v
			}
			if len(fields) > 2 {
				if v, ok := parseInt(fields[2]); ok {
					s.CPUCores = &v
				}
			}
			if len(fields) > 3 {
				if v, ok := parseInt(fields[3]); ok {
					s.WindowMS = v
				}
			}
		case secLoad:
			if len(fields) < 1 {
				continue
			}
			// load|<1m>|<5m>|<15m>; each field is independent so a partially
			// readable /proc/loadavg keeps whatever it provided.
			if v, ok := parseFloat(fields[0]); ok {
				s.Load1 = &v
			}
			if len(fields) > 1 {
				if v, ok := parseFloat(fields[1]); ok {
					s.Load5 = &v
				}
			}
			if len(fields) > 2 {
				if v, ok := parseFloat(fields[2]); ok {
					s.Load15 = &v
				}
			}
		case secUptime:
			if len(fields) < 1 {
				continue
			}
			if v, ok := parseInt(fields[0]); ok {
				s.UptimeSeconds = &v
			}
		case secProcesses:
			if len(fields) < 1 {
				continue
			}
			if v, ok := parseInt(fields[0]); ok {
				s.ProcessCount = &v
			}
		case secMem:
			if len(fields) < 5 {
				continue
			}
			// mem|<total>|<used>|<available>|<swap_total>|<swap_used>
			if v, ok := parseInt(fields[0]); ok {
				s.MemoryTotalBytes = &v
			}
			if v, ok := parseInt(fields[1]); ok {
				s.MemoryUsedBytes = &v
			}
			if v, ok := parseInt(fields[2]); ok {
				s.MemoryAvailableBytes = &v
			}
			if v, ok := parseInt(fields[3]); ok {
				s.SwapTotalBytes = &v
			}
			if v, ok := parseInt(fields[4]); ok {
				s.SwapUsedBytes = &v
			}
		case secDiskCap:
			if len(fields) < 2 {
				continue
			}
			// diskcap|<total>|<used>
			if v, ok := parseInt(fields[0]); ok {
				s.DiskTotalBytes = &v
			}
			if v, ok := parseInt(fields[1]); ok {
				s.DiskUsedBytes = &v
			}
		case secDiskIO:
			if len(fields) < 4 {
				continue
			}
			// diskio|<read_bps>|<write_bps>|<read_iops>|<write_iops>
			if v, ok := parseFloat(fields[0]); ok {
				s.DiskReadBytesPerSecond = &v
			}
			if v, ok := parseFloat(fields[1]); ok {
				s.DiskWriteBytesPerSecond = &v
			}
			if v, ok := parseFloat(fields[2]); ok {
				s.DiskReadIOPS = &v
			}
			if len(fields) > 3 {
				if v, ok := parseFloat(fields[3]); ok {
					s.DiskWriteIOPS = &v
				}
			}
		case secNet:
			if len(fields) < 2 {
				continue
			}
			// net|<rx_bps>|<tx_bps>
			if v, ok := parseFloat(fields[0]); ok {
				s.NetRxBytesPerSecond = &v
			}
			if v, ok := parseFloat(fields[1]); ok {
				s.NetTxBytesPerSecond = &v
			}
		case secTemp:
			if len(fields) < 2 {
				continue
			}
			// temp|<cpu_celsius>|<disk_celsius>; the marker "na" means the
			// sensor does not exist on this host.
			if v, ok := parseFloat(fields[0]); ok {
				s.TempCPUCelsius = &v
			}
			if v, ok := parseFloat(fields[1]); ok {
				s.TempDiskCelsius = &v
			}
		case secTop:
			if len(fields) < 5 {
				continue
			}
			// top|<pid>|<name>|<cpu%>|<mem%>|<rss_bytes>
			pid, ok := parseInt(fields[0])
			if !ok || pid < 0 {
				continue
			}
			name := fields[1]
			if name == "" {
				name = "?"
			}
			p := Process{PID: pid, Name: truncateName(name)}
			if v, ok := parseFloat(fields[2]); ok {
				p.CPUPct = &v
			}
			if v, ok := parseFloat(fields[3]); ok {
				p.MemoryPct = &v
			}
			if len(fields) > 4 {
				if v, ok := parseInt(fields[4]); ok {
					p.RSSBytes = &v
				}
			}
			s.Processes = append(s.Processes, p)
		}
	}
	if err := scanner.Err(); err != nil {
		return Sample{}, fmt.Errorf("parse monitoring output: %w", err)
	}
	if len(s.Processes) > topN {
		s.Processes = s.Processes[:topN]
	}
	if unsupported && isEmptySample(s) {
		return Sample{}, errUnsupported
	}
	if isEmptySample(s) {
		return Sample{}, errors.New("parse monitoring output: no metrics found")
	}
	return s, nil
}

func isEmptySample(s Sample) bool {
	return s.CPUPct == nil && s.MemoryTotalBytes == nil && s.Load1 == nil &&
		s.UptimeSeconds == nil && s.ProcessCount == nil && s.DiskTotalBytes == nil &&
		s.DiskReadBytesPerSecond == nil && s.NetRxBytesPerSecond == nil &&
		s.TempCPUCelsius == nil && len(s.Processes) == 0
}

// truncateName bounds a process name to 128 bytes (valid UTF-8 maintained by
// dropping invalid bytes first).
func truncateName(name string) string {
	name = strings.ToValidUTF8(name, "")
	if len(name) > 128 {
		name = name[:128]
	}
	return name
}

func parseFloat(raw string) (float64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "na" {
		return 0, false
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func parseInt(raw string) (int64, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "na" {
		return 0, false
	}
	if v, err := strconv.ParseInt(raw, 10, 64); err == nil {
		return v, true
	}
	// The script may print large counters that were formatted as floats (some
	// awk builds use scientific notation for big numbers).
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > math.MaxInt64 {
		return 0, false
	}
	return int64(f), true
}
