package encode

import (
	"os/exec"
	"path/filepath"
	"testing"

	"edu.shishuo.tech/video-tools/internal/probe"
)

// TestIntegrationTranscodeSingleAudio exercises the full arg-building + real
// ffmpeg path: a source with a 5.1 track and a stereo track must come out as a
// single h264 + stereo audio MP4. Skipped when ffmpeg is unavailable.
func TestIntegrationTranscodeSingleAudio(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not found")
	}
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe not found")
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "src.mkv")

	genArgs := []string{
		"-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=320x240:rate=25",
		"-f", "lavfi", "-i", "sine=frequency=440",
		"-f", "lavfi", "-i", "sine=frequency=880",
		"-t", "2",
		"-map", "0:v", "-map", "1:a", "-map", "2:a",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a:0", "eac3", "-ac:a:0", "6",
		"-c:a:1", "aac", "-ac:a:1", "2",
		src,
	}
	if out, err := exec.Command(ffmpeg, genArgs...).CombinedOutput(); err != nil {
		t.Fatalf("generate source: %v\n%s", err, out)
	}

	info, err := probe.Probe(ffprobe, src)
	if err != nil {
		t.Fatalf("probe src: %v", err)
	}
	if len(info.Audios) != 2 {
		t.Fatalf("expected 2 audio tracks in source, got %d", len(info.Audios))
	}

	dst := filepath.Join(dir, "out.mp4")
	outArgs := BuildArgs(info, Settings{BitrateKbps: 800, Preset: "ultrafast"}, dst)
	if out, err := exec.Command(ffmpeg, outArgs...).CombinedOutput(); err != nil {
		t.Fatalf("transcode: %v\n%s", err, out)
	}

	got, err := probe.Probe(ffprobe, dst)
	if err != nil {
		t.Fatalf("probe dst: %v", err)
	}
	if got.Video == nil || got.Video.Codec != "h264" {
		t.Fatalf("expected h264 video, got %+v", got.Video)
	}
	if len(got.Audios) != 1 {
		t.Fatalf("expected exactly 1 audio track, got %d", len(got.Audios))
	}
	if got.Audios[0].Channels > 2 {
		t.Errorf("expected stereo or mono audio, got %d channels", got.Audios[0].Channels)
	}
}
