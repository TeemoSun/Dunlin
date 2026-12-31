package monitoring

import (
	"testing"
	"time"
)

// benchOutput is the deterministic script output used by the parser tests,
// repeated to a realistic size (a host with several block devices, NICs and a
// long process list) so the benchmark measures parsing rather than the
// smallest possible input.
var benchOutput = func() string {
	out := sampleOutput
	// Real hosts can have 100+ processes; the script prints the Top N, but a
	// large /proc or many mounts produce more lines in the other sections.
	more := "DUNLIN-MON BEGIN top\n"
	for i := 0; i < 60; i++ {
		more += "1234|some-long-process-name-from-the-host|12.34|5.67|52428800\n"
	}
	more += "DUNLIN-MON END top\n"
	return out + more
}()

func BenchmarkParseOutput(b *testing.B) {
	b.ReportAllocs()
	b.SetBytes(int64(len(benchOutput)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, err := parseOutput(benchOutput, 5)
		if err != nil || s.CPUPct == nil {
			b.Fatalf("parseOutput: %v", err)
		}
	}
}

func BenchmarkParseOutputTopN50(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := parseOutput(benchOutput, 50); err != nil {
			b.Fatalf("parseOutput: %v", err)
		}
	}
}

func BenchmarkBuildScript(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if s := buildScript(1, 5); len(s) < 1000 {
			b.Fatal("script too short")
		}
	}
}

func BenchmarkParseHistoryParamsAuto(b *testing.B) {
	p := HistoryParams{Range: "24h"}
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseHistoryParams(p, now); err != nil {
			b.Fatalf("ParseHistoryParams: %v", err)
		}
	}
}

func BenchmarkParseHistoryParamsExplicitBucket(b *testing.B) {
	p := HistoryParams{From: "2026-02-01T00:00:00Z", To: "2026-03-01T00:00:00Z", Bucket: "3600", MaxPoints: 1440}
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := ParseHistoryParams(p, now); err != nil {
			b.Fatalf("ParseHistoryParams: %v", err)
		}
	}
}

func BenchmarkAutoBucketMS(b *testing.B) {
	from := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(24 * time.Hour)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if got := autoBucketMS(from, to, 1440); got <= 0 {
			b.Fatal("non-positive bucket")
		}
	}
}
