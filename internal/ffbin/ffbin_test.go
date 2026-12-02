package ffbin

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestResolveFindsFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	b, err := Resolve("test")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if !b.Valid() {
		t.Fatalf("invalid binaries: %+v", b)
	}
	switch b.Source {
	case "path", "sidecar", "embed", "known", "env":
	default:
		t.Errorf("unexpected source %q", b.Source)
	}
}

func TestFromEnvDir(t *testing.T) {
	dir := t.TempDir()
	fm := filepath.Join(dir, exeName("ffmpeg"))
	fp := filepath.Join(dir, exeName("ffprobe"))
	if err := os.WriteFile(fm, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(fp, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VIDEO_TOOLS_FFMPEG_DIR", dir)

	b, ok := fromEnv()
	if !ok {
		t.Fatal("expected env dir to resolve")
	}
	if b.FFmpeg != fm || b.FFprobe != fp {
		t.Errorf("paths = %q,%q want %q,%q", b.FFmpeg, b.FFprobe, fm, fp)
	}
	if b.Source != "env" {
		t.Errorf("source = %q, want env", b.Source)
	}
}
