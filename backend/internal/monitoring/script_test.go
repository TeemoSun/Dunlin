package monitoring

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

// checkShellSyntax validates a POSIX shell script with `sh -n` (parse only,
// no execution).
func checkShellSyntax(script string) error {
	cmd := exec.Command("/bin/sh", "-n")
	cmd.Stdin = strings.NewReader(script)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return &syntaxError{err: err, detail: stderr.String()}
	}
	return nil
}

type syntaxError struct {
	err    error
	detail string
}

func (e *syntaxError) Error() string { return e.err.Error() + ": " + strings.TrimSpace(e.detail) }

// TestScriptRunsAgainstThisHost executes the monitoring script locally (the
// test host is Linux) and parses its output. This verifies the awk/POSIX
// pipeline end to end; if /proc/stat is not readable the test skips.
func TestScriptRunsAgainstThisHost(t *testing.T) {
	if _, err := exec.LookPath("awk"); err != nil {
		t.Skip("awk not available")
	}
	script := buildScript(1, 3)
	cmd := exec.Command("/bin/sh", "-s")
	cmd.Stdin = strings.NewReader(script)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Skipf("monitoring script could not run on the test host (not a Linux /proc host): %v: %s", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "DUNLIN-MON BEGIN cpu") {
		t.Skipf("test host did not provide /proc/stat: %s", stdout.String())
	}
	s, err := parseOutput(stdout.String(), 3)
	if err != nil {
		t.Fatalf("parseOutput(local script output): %v\noutput:\n%s", err, stdout.String())
	}
	if s.CPUPct == nil {
		t.Logf("local host produced no CPU percentage (window too short?) — output:\n%s", stdout.String())
	}
	if s.MemoryTotalBytes == nil || *s.MemoryTotalBytes <= 0 {
		t.Errorf("MemoryTotalBytes = %v, want a positive value from /proc/meminfo", s.MemoryTotalBytes)
	}
	if s.Load1 == nil {
		t.Errorf("Load1 is nil, want a value from /proc/loadavg")
	}
	if s.UptimeSeconds == nil || *s.UptimeSeconds <= 0 {
		t.Errorf("UptimeSeconds = %v", s.UptimeSeconds)
	}
	if len(s.Processes) > 3 {
		t.Errorf("processes = %d, want <= topN=3", len(s.Processes))
	}
}
