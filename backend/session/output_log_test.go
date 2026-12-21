package session

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestANSIStripperRemovesCharacterSetDesignation(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"G0 ASCII", "Type help\x1b(B for instructions", "Type help for instructions"},
		{"G1 ASCII", "root\x1b)B@host", "root@host"},
		{"all SCS introducers", "a\x1b(B\x1b)B\x1b*B\x1b+B\x1b-B\x1b.B\x1b/Bb", "ab"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stripper ansiStripper
			if got := string(stripper.Strip([]byte(tt.in))); got != tt.want {
				t.Fatalf("Strip(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestANSIStripperCharacterSetDesignationAcrossChunks(t *testing.T) {
	tests := []struct {
		name   string
		chunks []string
	}{
		{"split after ESC", []string{"root\x1b", "(B@host"}},
		{"split after introducer", []string{"root\x1b(", "B@host"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stripper ansiStripper
			var got []byte
			for _, chunk := range tt.chunks {
				got = append(got, stripper.Strip([]byte(chunk))...)
			}
			if string(got) != "root@host" {
				t.Fatalf("stripped chunks = %q, want %q", got, "root@host")
			}
		})
	}
}

// TestEnableLogUsesOwnerOnlyPerms: session logs contain raw terminal output
// (tokens, `cat .env`), so the log directory must be created 0700 and the
// log file 0600 — never readable by other local users (security.md 文件会话
// Low: "session logs are world-readable"). os.Stat cannot observe POSIX
// mode bits on Windows, so the call sites go through the mkdirAll /
// openLogFile seams: the test wraps them to record the requested modes
// while forwarding to the real functions, then asserts the recorded modes
// AND that the directory/file were really created.
func TestEnableLogUsesOwnerOnlyPerms(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")

	var gotDirMode, gotFileMode os.FileMode
	mkdirAll = func(path string, perm os.FileMode) error {
		gotDirMode = perm
		return os.MkdirAll(path, perm)
	}
	openLogFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
		gotFileMode = perm
		return os.OpenFile(name, flag, perm)
	}
	t.Cleanup(func() {
		mkdirAll = os.MkdirAll
		openLogFile = os.OpenFile
	})

	var l OutputLogger
	l.SetBuffered(false)
	path, err := l.Enable(dir, "perm.log", "session", "host", "ssh")
	if err != nil {
		t.Fatalf("Enable: %v", err)
	}
	defer l.Disable()

	if gotDirMode != 0o700 {
		t.Errorf("log dir mode = %#o, want 0o700", gotDirMode)
	}
	if gotFileMode != 0o600 {
		t.Errorf("log file mode = %#o, want 0o600", gotFileMode)
	}
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		t.Fatalf("log dir was not created: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("log file was not created: %v", err)
	}
	if runtime.GOOS != "windows" {
		if got := fi.Mode().Perm(); got != 0o700 {
			t.Errorf("log dir on-disk mode = %#o, want 0o700", got)
		}
		pfi, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := pfi.Mode().Perm(); got != 0o600 {
			t.Errorf("log file on-disk mode = %#o, want 0o600", got)
		}
	}
}

func readLogBody(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "\n\n")
	if start < 0 {
		t.Fatalf("missing header separator in %q", text)
	}
	text = text[start+2:]
	if end := strings.Index(text, "\n=== Ended:"); end >= 0 {
		text = text[:end]
	}
	return text
}

func newTestOutputLogger(t *testing.T, timestamps bool) (*OutputLogger, string) {
	t.Helper()
	logger := &OutputLogger{}
	logger.SetBuffered(false)
	logger.SetTimestamps(timestamps)
	path, err := logger.Enable(t.TempDir(), "fixed.log", "session", "host", "ssh")
	if err != nil {
		t.Fatal(err)
	}
	return logger, path
}

func TestOutputLoggerTimestampsPrefixLines(t *testing.T) {
	logger, path := newTestOutputLogger(t, true)
	logger.WriteOutput([]byte("first\n\nsecond\n"))
	logger.Disable()

	body := readLogBody(t, path)
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, body = %q", len(lines), body)
	}
	prefix := regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} `)
	if !prefix.MatchString(lines[0]) || lines[0][len(lines[0])-len("first"):] != "first" {
		t.Fatalf("line 0 = %q", lines[0])
	}
	if lines[1] != "" {
		t.Fatalf("blank line was modified: %q", lines[1])
	}
	if !prefix.MatchString(lines[2]) || lines[2][len(lines[2])-len("second"):] != "second" {
		t.Fatalf("line 2 = %q", lines[2])
	}
}

func TestOutputLoggerTimestampsDisabledPreservesOutput(t *testing.T) {
	logger, path := newTestOutputLogger(t, false)
	logger.WriteOutput([]byte("first\nsecond\n"))
	logger.Disable()

	if body := readLogBody(t, path); body != "first\nsecond\n" {
		t.Fatalf("body = %q", body)
	}
}

func TestOutputLoggerTimestampsAcrossChunks(t *testing.T) {
	logger, path := newTestOutputLogger(t, true)
	logger.WriteOutput([]byte("par"))
	logger.WriteOutput([]byte("tial\nsecond\n"))
	logger.Disable()

	body := readLogBody(t, path)
	prefix := regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} `)
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, body = %q", len(lines), body)
	}
	if !prefix.MatchString(lines[0]) || !strings.HasSuffix(lines[0], " partial") {
		t.Fatalf("line 0 = %q", lines[0])
	}
	if len(prefix.FindAllString(lines[0], -1)) != 1 {
		t.Fatalf("line 0 has duplicate timestamp: %q", lines[0])
	}
	if !prefix.MatchString(lines[1]) || !strings.HasSuffix(lines[1], " second") {
		t.Fatalf("line 1 = %q", lines[1])
	}
}

func TestOutputLoggerTimestampsPartialLineFlush(t *testing.T) {
	logger, path := newTestOutputLogger(t, true)
	logger.WriteOutput([]byte("start "))
	logger.lines.lastActivity = time.Now().Add(-time.Second)
	logger.WriteOutput([]byte("more"))
	logger.WriteOutput([]byte("\nnext\n"))
	logger.Disable()

	body := readLogBody(t, path)
	prefix := regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} `)
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("got %d lines, body = %q", len(lines), body)
	}
	if !prefix.MatchString(lines[0]) || !strings.HasSuffix(lines[0], " start more") {
		t.Fatalf("line 0 = %q", lines[0])
	}
	if !prefix.MatchString(lines[1]) || !strings.HasSuffix(lines[1], " next") {
		t.Fatalf("line 1 = %q", lines[1])
	}
}

func TestOutputLoggerTimestampsFlushPartialOnDisable(t *testing.T) {
	logger, path := newTestOutputLogger(t, true)
	logger.WriteOutput([]byte("unterminated"))
	logger.Disable()

	body := readLogBody(t, path)
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} unterminated$`).MatchString(strings.TrimSuffix(body, "\n")) {
		t.Fatalf("body = %q", body)
	}
}

func TestOutputLoggerSetTimestampsWhileOpen(t *testing.T) {
	logger, path := newTestOutputLogger(t, false)
	logger.WriteOutput([]byte("plain\n"))
	logger.SetTimestamps(true)
	logger.WriteOutput([]byte("stamped\n"))
	logger.SetTimestamps(false)
	logger.WriteOutput([]byte("plain again\n"))
	logger.Disable()

	body := readLogBody(t, path)
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, body = %q", len(lines), body)
	}
	if lines[0] != "plain" || lines[2] != "plain again" {
		t.Fatalf("unexpected plain lines: %q", lines)
	}
	if !regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} stamped$`).MatchString(lines[1]) {
		t.Fatalf("line 1 = %q", lines[1])
	}
}
