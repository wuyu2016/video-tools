package ffbin

import (
	"os/exec"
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
	case "path", "sidecar", "embed":
	default:
		t.Errorf("unexpected source %q", b.Source)
	}
}
