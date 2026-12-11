package runner

import (
	"os"
	"path/filepath"
	"testing"

	"edu.shishuo.tech/video-tools/internal/ffbin"
)

func TestParseSpeed(t *testing.T) {
	cases := map[string]float64{
		"1.02x": 1.02,
		"2x":    2,
		"N/A":   0,
		"":      0,
	}
	for in, want := range cases {
		if got := parseSpeed(in); got != want {
			t.Errorf("parseSpeed(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestFormatDuration(t *testing.T) {
	cases := map[int]string{
		5:    "5s",
		65:   "1m05s",
		3660: "1h01m00s",
	}
	for in, want := range cases {
		if got := formatDuration(float64(in)); got != want {
			t.Errorf("formatDuration(%d) = %q, want %q", in, got, want)
		}
	}
}

func TestLastLines(t *testing.T) {
	in := "a\nb\nc\nd\n"
	if got := lastLines(in, 2); got != "c\nd" {
		t.Errorf("lastLines = %q", got)
	}
}

func TestLimitedBufferKeepsTail(t *testing.T) {
	b := &limitedBuffer{max: 5}
	_, _ = b.Write([]byte("hello"))
	_, _ = b.Write([]byte("world"))
	if got := b.String(); got != "world" {
		t.Errorf("limitedBuffer = %q, want world", got)
	}
}

func TestStartQueuedRejectsUnknownJob(t *testing.T) {
	r := New(ffbin.Binaries{}, nil)
	if err := r.StartQueued("missing"); err == nil {
		t.Error("expected error for unknown job")
	}
}

func TestRemovePartialDeletesIncompleteOutput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "lesson_h264.mp4")
	if err := os.WriteFile(out, []byte("partial"), 0o644); err != nil {
		t.Fatal(err)
	}
	removePartial(out)
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("partial output should be removed, stat err=%v", err)
	}
	removePartial("")
	removePartial(filepath.Join(dir, "missing.mp4"))
}
