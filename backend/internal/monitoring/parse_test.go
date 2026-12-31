package monitoring

import (
	"os"
	"strings"
	"testing"
)

const sampleOutput = `DUNLIN-MON BEGIN cpu
12.50|1.25|4|1000
DUNLIN-MON END cpu
DUNLIN-MON BEGIN load
0.50|0.40|0.35
DUNLIN-MON END load
DUNLIN-MON BEGIN uptime
123456
DUNLIN-MON END uptime
DUNLIN-MON BEGIN processes
210
DUNLIN-MON END processes
DUNLIN-MON BEGIN mem
16000000000|4000000000|12000000000|2000000000|100000000
DUNLIN-MON END mem
DUNLIN-MON BEGIN diskcap
500000000000|200000000000
DUNLIN-MON END diskcap
DUNLIN-MON BEGIN diskio
1024.50|2048.25|10.50|20.25
DUNLIN-MON END diskio
DUNLIN-MON BEGIN net
4096.00|8192.00
DUNLIN-MON END net
DUNLIN-MON BEGIN temp
45.50|na
DUNLIN-MON END temp
DUNLIN-MON BEGIN top
1234|nginx: worker|35.50|12.25|52428800
42|kworker/0:1|0.00|0.00|0
7|bash|1.00|0.10|4096
DUNLIN-MON END top
`

func TestParseOutputAllMetrics(t *testing.T) {
	s, err := parseOutput(sampleOutput, 5)
	if err != nil {
		t.Fatalf("parseOutput: %v", err)
	}
	f := func(name string, got *float64, want float64) {
		t.Helper()
		if got == nil || *got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	i := func(name string, got *int64, want int64) {
		t.Helper()
		if got == nil || *got != want {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	f("cpu", s.CPUPct, 12.5)
	f("iowait", s.CPUIowaitPct, 1.25)
	i("cores", s.CPUCores, 4)
	if s.WindowMS != 1000 {
		t.Errorf("WindowMS = %d", s.WindowMS)
	}
	f("load1", s.Load1, 0.5)
	f("load5", s.Load5, 0.4)
	f("load15", s.Load15, 0.35)
	i("uptime", s.UptimeSeconds, 123456)
	i("procs", s.ProcessCount, 210)
	i("memtotal", s.MemoryTotalBytes, 16000000000)
	i("memused", s.MemoryUsedBytes, 4000000000)
	i("memavail", s.MemoryAvailableBytes, 12000000000)
	i("swaptotal", s.SwapTotalBytes, 2000000000)
	i("swapused", s.SwapUsedBytes, 100000000)
	i("disktotal", s.DiskTotalBytes, 500000000000)
	i("diskused", s.DiskUsedBytes, 200000000000)
	f("diskrbps", s.DiskReadBytesPerSecond, 1024.5)
	f("diskwbps", s.DiskWriteBytesPerSecond, 2048.25)
	f("diskiopsr", s.DiskReadIOPS, 10.5)
	f("diskiopsw", s.DiskWriteIOPS, 20.25)
	f("netrx", s.NetRxBytesPerSecond, 4096)
	f("nettx", s.NetTxBytesPerSecond, 8192)
	f("tempcpu", s.TempCPUCelsius, 45.5)
	if s.TempDiskCelsius != nil {
		t.Errorf("missing disk temperature = %v, want nil", *s.TempDiskCelsius)
	}
	if len(s.Processes) != 3 {
		t.Fatalf("processes = %d, want 3", len(s.Processes))
	}
	p := s.Processes[0]
	if p.PID != 1234 || p.Name != "nginx: worker" || p.CPUPct == nil || *p.CPUPct != 35.5 ||
		p.MemoryPct == nil || *p.MemoryPct != 12.25 || p.RSSBytes == nil || *p.RSSBytes != 52428800 {
		t.Errorf("process[0] = %+v", p)
	}
	if s.Processes[1].CPUPct == nil || *s.Processes[1].CPUPct != 0 {
		t.Errorf("zero CPU process = %+v (must preserve 0)", s.Processes[1])
	}
}

func TestParseOutputTopNLimit(t *testing.T) {
	s, err := parseOutput(sampleOutput, 2)
	if err != nil {
		t.Fatalf("parseOutput: %v", err)
	}
	if len(s.Processes) != 2 {
		t.Errorf("processes = %d, want topN=2", len(s.Processes))
	}
}

func TestParseOutputMissingSectionsAreNilNotZero(t *testing.T) {
	// A host with only /proc/stat and /proc/meminfo: everything else absent.
	out := "DUNLIN-MON BEGIN cpu\nna|na|na|1000\nDUNLIN-MON END cpu\nDUNLIN-MON BEGIN mem\n100|40|60|0|0\nDUNLIN-MON END mem\n"
	s, err := parseOutput(out, 5)
	if err != nil {
		t.Fatalf("parseOutput: %v", err)
	}
	if s.CPUPct != nil || s.CPUIowaitPct != nil {
		t.Errorf("unavailable CPU values = %v/%v, want nil", s.CPUPct, s.CPUIowaitPct)
	}
	if s.CPUCores != nil {
		t.Errorf("CPUCores = %v, want nil", s.CPUCores)
	}
	if s.MemoryTotalBytes == nil || *s.MemoryTotalBytes != 100 {
		t.Errorf("MemoryTotalBytes = %v, want 100", s.MemoryTotalBytes)
	}
	if s.SwapTotalBytes == nil || *s.SwapTotalBytes != 0 {
		t.Errorf("SwapTotalBytes = %v, want 0 (0 is a real value here)", s.SwapTotalBytes)
	}
	// All absent sections — disk, net, load, temp, uptime, processes, top —
	// must stay nil, never 0.
	if s.Load1 != nil || s.UptimeSeconds != nil || s.ProcessCount != nil || s.DiskTotalBytes != nil ||
		s.DiskReadBytesPerSecond != nil || s.NetRxBytesPerSecond != nil || s.TempCPUCelsius != nil ||
		len(s.Processes) != 0 {
		t.Errorf("missing sections fabricated values: %+v", s)
	}
}

func TestParseOutputHandlesCRLFAndUnknownSections(t *testing.T) {
	out := "DUNLIN-MON BEGIN cpu\r\n5.00|0.00|2|1000\r\nDUNLIN-MON END cpu\r\n" +
		"DUNLIN-MON BEGIN future\r\nwhatever|x\r\nDUNLIN-MON END future\r\n" +
		"DUNLIN-MON BEGIN load\r\n1.00|2.00|3.00\r\nDUNLIN-MON END load\r\n"
	s, err := parseOutput(out, 5)
	if err != nil {
		t.Fatalf("parseOutput: %v", err)
	}
	if s.CPUPct == nil || *s.CPUPct != 5 || s.Load3() != 3 {
		t.Errorf("parsed = %+v", s)
	}
}

func (s Sample) Load3() float64 {
	if s.Load15 == nil {
		return -1
	}
	return *s.Load15
}

func TestParseOutputRejectsGarbageAndUnsupportedHosts(t *testing.T) {
	for name, out := range map[string]string{
		"empty":         "",
		"no markers":    "cpu 1 2 3\n",
		"only preamble": "Linux nas 5.15.0 #1 SMP x86_64 GNU/Linux\n",
		"garbage lines": "DUNLIN-MON BEGIN cpu\nnonsense\nDUNLIN-MON END cpu\n",
	} {
		if _, err := parseOutput(out, 5); err == nil {
			t.Errorf("%s: expected an error, got nil", name)
		}
	}
	// The script reports non-Linux hosts explicitly; that is a distinct error.
	_, err := parseOutput("DUNLIN-MON BEGIN unsupported\n1\nDUNLIN-MON END unsupported\n", 5)
	if err == nil || !strings.Contains(err.Error(), "does not provide Linux /proc") {
		t.Errorf("unsupported host error = %v", err)
	}
}

func TestParseOutputDropsMalformedLinesButKeepsValidOnes(t *testing.T) {
	out := "DUNLIN-MON BEGIN top\nnot-a-pid|bad|1|2|3\n55|ok|1.5|0.5|100\n66|missing-fields\n77|neg|-1|0|0\nDUNLIN-MON END top\n" +
		"DUNLIN-MON BEGIN temp\nbad|bad\nDUNLIN-MON END temp\n" +
		"DUNLIN-MON BEGIN load\n1|2\nDUNLIN-MON END load\n"
	s, err := parseOutput(out, 5)
	if err != nil {
		t.Fatalf("parseOutput: %v", err)
	}
	if len(s.Processes) != 2 {
		t.Fatalf("processes = %+v, want only pid 55 and 77", s.Processes)
	}
	if s.Processes[0].PID != 55 {
		t.Errorf("process[0] PID = %d", s.Processes[0].PID)
	}
	// Negative CPU% is parsed as a number; the script never emits it, but the
	// parser does not invent a replacement.
	if s.TempCPUCelsius != nil || s.TempDiskCelsius != nil {
		t.Errorf("invalid temperatures = %v/%v, want nil", s.TempCPUCelsius, s.TempDiskCelsius)
	}
	if s.Load1 == nil || s.Load5 == nil || s.Load15 != nil {
		t.Errorf("partial load = %v/%v/%v, want 1, 2, nil", s.Load1, s.Load5, s.Load15)
	}
}

func TestBuildScriptContainsWindowAndTopN(t *testing.T) {
	s := buildScript(2, 7)
	if !strings.Contains(s, "W=2\n") {
		t.Errorf("script is missing the sampling window")
	}
	if !strings.Contains(s, "TOPN=7\n") {
		t.Errorf("script is missing the Top-N value")
	}
	if strings.Contains(s, "@WINDOW@") || strings.Contains(s, "@TOPN@") {
		t.Errorf("script still contains placeholders")
	}
	if strings.Contains(s, "bash") {
		t.Errorf("script must stay POSIX (no bash dependency)")
	}
}

// TestScriptIsPOSIXSyntax runs the shipped script through sh -n to catch
// syntax errors. It never executes the script against the local host (the
// parser tests use fixed output), so it is safe and fast.
func TestScriptIsPOSIXSyntax(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("/bin/sh not available")
	}
	script := buildScript(1, 5)
	if err := checkShellSyntax(script); err != nil {
		t.Fatalf("monitoring script has shell syntax errors: %v", err)
	}
}
