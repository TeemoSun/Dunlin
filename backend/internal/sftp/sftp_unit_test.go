package sftp

import (
	"strings"
	"testing"
)

func TestCleanRemotePath(t *testing.T) {
	cases := []struct {
		home, raw, want string
		wantErr         bool
	}{
		{"/home/u", "", "/home/u", false},
		{"/home/u", ".", "/home/u", false},
		{"/home/u", "..", "/home", false},
		{"/home/u", "../../..", "/", false},
		{"/home/u", "a/b", "/home/u/a/b", false},
		{"/home/u", "/etc/passwd", "/etc/passwd", false},
		{"/home/u", "/a/../b", "/b", false},
		{"/home/u", "a/../../b", "/home/b", false},
		{"/home/u", "bad\nname", "", true},
		{"/home/u", "bad\x00name", "", true},
		{"", "x", "/x", false},
		{"/", "/", "/", false},
	}
	for _, c := range cases {
		got, err := cleanRemotePath(c.home, c.raw)
		if (err != nil) != c.wantErr {
			t.Errorf("cleanRemotePath(%q,%q) err=%v wantErr=%v", c.home, c.raw, err, c.wantErr)
			continue
		}
		if !c.wantErr && got != c.want {
			t.Errorf("cleanRemotePath(%q,%q) = %q, want %q", c.home, c.raw, got, c.want)
		}
	}
	veryLong := strings.Repeat("a", maxRemotePathBytes+1)
	if _, err := cleanRemotePath("/", veryLong); err == nil {
		t.Error("over-long path accepted")
	}
}

func TestJoinRemote(t *testing.T) {
	if got, err := joinRemote("/x", "name.txt"); err != nil || got != "/x/name.txt" {
		t.Errorf("joinRemote = %q, %v", got, err)
	}
	for _, bad := range []string{"", ".", "..", "a/b", `a\\b`, "bad\n", strings.Repeat("x", 256)} {
		if _, err := joinRemote("/x", bad); err == nil {
			t.Errorf("joinRemote accepted %q", bad)
		}
	}
}

func TestZipEntryName(t *testing.T) {
	cases := []struct {
		root, p, want string
		wantErr       bool
	}{
		{"", "/a/b.txt", "a/b.txt", false},
		{"/dir", "/dir/x.txt", "dir/x.txt", false},
		{"/dir", "/dir/sub/y.txt", "dir/sub/y.txt", false},
		{"/dir", "/dir", "dir", false},
		{"/", "/", "", true},
		{"", "/", "", true},
	}
	for _, c := range cases {
		got, err := zipEntryName(c.root, c.p)
		if (err != nil) != c.wantErr {
			t.Errorf("zipEntryName(%q,%q) err=%v wantErr=%v", c.root, c.p, err, c.wantErr)
			continue
		}
		if !c.wantErr && got != c.want {
			t.Errorf("zipEntryName(%q,%q) = %q, want %q", c.root, c.p, got, c.want)
		}
		if got != "" && (strings.HasPrefix(got, "/") || strings.Contains(got, "..")) {
			t.Errorf("unsafe zip name %q", got)
		}
	}
}

func TestParseOctalMode(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want uint32
		ok   bool
	}{
		{"755", 0o755, true},
		{"0755", 0o755, true},
		{"0644", 0o644, true},
		{"0000", 0, true},
		{"0", 0, false},
		{"999", 0, false},
		{"4755", 0, false},
		{"7777", 0, false},
		{"07550", 0, false},
		{" 755", 0, false},
		{"-755", 0, false},
	} {
		got, err := parseOctalMode(tc.in)
		if tc.ok {
			if err != nil || got != tc.want {
				t.Errorf("parseOctalMode(%q) = %#o, %v; want %#o", tc.in, got, err, tc.want)
			}
		} else if err == nil {
			t.Errorf("parseOctalMode(%q) accepted", tc.in)
		}
	}
}

func TestParseRange(t *testing.T) {
	cases := []struct {
		header     string
		size       int64
		start, end int64
		ok         bool
		wantErr    bool
	}{
		{"bytes=0-9", 100, 0, 9, true, false},
		{"bytes=10-", 100, 10, 99, true, false},
		{"bytes=-10", 100, 90, 99, true, false},
		{"bytes=0-1000", 100, 0, 99, true, false},
		{"bytes=100-", 100, 0, 0, false, true},
		{"bytes=5-4", 100, 0, 0, false, true},
		{"bytes=abc", 100, 0, 0, false, true},
		{"bytes=0-1,2-3", 100, 0, 0, false, true},
		{"items=0-1", 100, 0, 0, false, true},
		{"bytes=-0", 100, 0, 0, false, true},
		{"", 100, 0, 0, false, false},
		{"bytes=-500", 100, 0, 99, true, false},
	}
	for _, c := range cases {
		start, end, ok, err := parseRange(c.header, c.size)
		if (err != nil) != c.wantErr || ok != c.ok {
			t.Errorf("parseRange(%q,%d) = %d,%d,%v,%v; want ok=%v err=%v", c.header, c.size, start, end, ok, err, c.ok, c.wantErr)
			continue
		}
		if ok && (start != c.start || end != c.end) {
			t.Errorf("parseRange(%q,%d) = %d-%d; want %d-%d", c.header, c.size, start, end, c.start, c.end)
		}
	}
}

func TestContentDispositionIsSafe(t *testing.T) {
	for _, name := range []string{
		"simple.txt", "with space.txt", "quote\"name.txt", "semi;colon.txt",
		"cr\r\nlf.txt", "unicode-名.txt", "back\\slash.txt",
	} {
		v := contentDisposition("attachment", name)
		if strings.ContainsAny(v, "\r\n") {
			t.Errorf("contentDisposition(%q) contains CR/LF: %q", name, v)
		}
		if !strings.HasPrefix(v, "attachment") {
			t.Errorf("contentDisposition(%q) = %q", name, v)
		}
	}
}

func TestZipEntryNamesAndDepth(t *testing.T) {
	// withinPath must not be fooled by prefix strings.
	if withinPath("/a/bc", "/a/b") {
		t.Error("withinPath matched a sibling with a shared string prefix")
	}
	if !withinPath("/a/b/c", "/a/b") || !withinPath("/a/b", "/a/b") || !withinPath("/x", "/") {
		t.Error("withinPath rejected a real descendant")
	}
}

func TestSafeName(t *testing.T) {
	if !safeName("ok.txt") || !safeName("名.txt") {
		t.Error("safeName rejected a valid name")
	}
	for _, bad := range []string{"", ".", "..", "a/b", "bad\nname", "bad\x00", string([]byte{0xff, 0xfe})} {
		if safeName(bad) {
			t.Errorf("safeName accepted %q", bad)
		}
	}
}

func TestLimiterRejectsWhenFull(t *testing.T) {
	svc := &Service{slots: make(chan struct{}, 1)}
	release, err := svc.acquire()
	if err != nil {
		t.Fatalf("first acquire: %v", err)
	}
	if _, err := svc.acquire(); err == nil {
		t.Fatal("second acquire succeeded while the only slot was held")
	} else if e, ok := err.(*Error); !ok || e.Code != CodeBusy {
		t.Fatalf("second acquire error = %#v, want busy", err)
	}
	release()
	if release2, err := svc.acquire(); err != nil {
		t.Fatalf("acquire after release: %v", err)
	} else {
		release2()
	}
}

func TestTrimUTF8Suffix(t *testing.T) {
	// "é" is 2 bytes; cutting after the first byte must drop the partial rune.
	full := []byte("oké")
	cut := full[:len(full)-1]
	if got := string(trimUTF8Suffix(cut)); got != "ok" {
		t.Errorf("trimUTF8Suffix = %q, want %q", got, "ok")
	}
	if got := string(trimUTF8Suffix(full)); got != "oké" {
		t.Errorf("trimUTF8Suffix changed valid text: %q", got)
	}
}
