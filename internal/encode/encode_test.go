package encode

import (
	"path/filepath"
	"strings"
	"testing"

	"edu.shishuo.tech/video-tools/internal/probe"
)

func hdrInfo() *probe.MediaInfo {
	return &probe.MediaInfo{
		Path:     "in.mov",
		Duration: 100,
		Video: &probe.VideoStream{
			Index: 0, Codec: "hevc", Width: 3840, Height: 2160,
			PixFmt: "yuv420p10le", BitDepth: 10, IsHDR: true, FPS: 30,
		},
		Audios: []probe.AudioStream{
			{Index: 1, Codec: "eac3", Channels: 6, ChannelLayout: "5.1"},
			{Index: 2, Codec: "aac", Channels: 2, ChannelLayout: "stereo"},
		},
	}
}

func containsSeq(args []string, seq ...string) bool {
	for i := 0; i+len(seq) <= len(args); i++ {
		match := true
		for j, s := range seq {
			if args[i+j] != s {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func TestBuildArgsTonemapSingleAudio(t *testing.T) {
	args := BuildArgs(hdrInfo(), Settings{HDRMode: HDRTonemap, BitrateKbps: 4000}, "out.mp4")
	joined := strings.Join(args, " ")

	if !containsSeq(args, "-map", "0:v:0") {
		t.Error("missing video map")
	}
	if !containsSeq(args, "-map", "0:2") {
		t.Error("missing selected audio map 0:2")
	}
	if containsSeq(args, "-map", "0:1") {
		t.Error("must not map the 5.1 eac3 track")
	}
	if !containsSeq(args, "-vf", "") && !strings.Contains(joined, "zscale") {
		t.Error("expected tonemap filter chain")
	}
	if !containsSeq(args, "-pix_fmt", "yuv420p") {
		t.Error("expected yuv420p output")
	}
	if !containsSeq(args, "-c:a", "copy") {
		t.Error("selected stereo aac should be stream copied")
	}
	if !strings.HasSuffix(args[len(args)-1], "out.mp4") {
		t.Errorf("output should be last arg, got %q", args[len(args)-1])
	}
}

func TestBuildArgsCopySafeAudio(t *testing.T) {
	info := &probe.MediaInfo{
		Path:  "in.mp4",
		Video: &probe.VideoStream{Index: 0, Codec: "h264", Width: 1280, Height: 720},
		Audios: []probe.AudioStream{
			{Index: 1, Codec: "aac", Channels: 2},
		},
	}
	args := BuildArgs(info, Settings{BitrateKbps: 2000}, "out.mp4")
	if !containsSeq(args, "-c:a", "copy") {
		t.Error("stereo aac should be stream copied")
	}
}

func TestBuildArgsDownmixSurroundOnly(t *testing.T) {
	info := &probe.MediaInfo{
		Path:  "in.mp4",
		Video: &probe.VideoStream{Index: 0, Codec: "h264", Width: 1280, Height: 720},
		Audios: []probe.AudioStream{
			{Index: 1, Codec: "eac3", Channels: 6, ChannelLayout: "5.1"},
		},
	}
	args := BuildArgs(info, Settings{BitrateKbps: 2000}, "out.mp4")
	if !containsSeq(args, "-c:a", "aac") || !containsSeq(args, "-ac", "2") {
		t.Error("surround-only audio should be re-encoded to stereo aac")
	}
}

func TestBuildArgsNoAudio(t *testing.T) {
	info := &probe.MediaInfo{Path: "in.mp4", Video: &probe.VideoStream{Index: 0, Codec: "h264"}}
	args := BuildArgs(info, Settings{}, "out.mp4")
	if !containsSeq(args, "-an") {
		t.Error("expected -an when no audio")
	}
}

func TestOutputPathTemplate(t *testing.T) {
	dir := t.TempDir()
	got := OutputPath(filepath.Join(dir, "lesson.mov"), Settings{OutputDir: dir})
	want := filepath.Join(dir, "lesson_h264.mp4")
	if got != want {
		t.Errorf("OutputPath = %q, want %q", got, want)
	}
}
