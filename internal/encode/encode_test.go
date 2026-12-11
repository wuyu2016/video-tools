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

func TestBuildClipArgsSeekAndDuration(t *testing.T) {
	info := &probe.MediaInfo{
		Path:     "in.mp4",
		Duration: 3600,
		Video:    &probe.VideoStream{Index: 0, Codec: "h264", Width: 1280, Height: 720},
		Audios:   []probe.AudioStream{{Index: 1, Codec: "aac", Channels: 2}},
	}
	args := BuildClipArgs(info, Settings{CRF: 23}, "out.mp4", 600, 2700)
	if !containsSeq(args, "-ss", "600.000") {
		t.Errorf("missing input seek: %v", args)
	}
	if !containsSeq(args, "-t", "2100.000") {
		t.Errorf("missing output duration: %v", args)
	}
	ss, in := indexOf(args, "-ss"), indexOf(args, "-i")
	if ss < 0 || in < 0 || ss > in {
		t.Errorf("-ss must precede -i, args=%v", args)
	}
	if !containsSeq(args, "-map", "0:1") {
		t.Error("clip must keep the same single-audio mapping")
	}
}

func TestClipOutputPath(t *testing.T) {
	dir := t.TempDir()
	got := ClipOutputPath(filepath.Join(dir, "lesson.mov"), Settings{OutputDir: dir}, 600, 2700)
	want := filepath.Join(dir, "lesson_clip_00-10-00_00-45-00.mp4")
	if got != want {
		t.Errorf("ClipOutputPath = %q, want %q", got, want)
	}
}

func TestBuildAACArgsCopiesVideo(t *testing.T) {
	info := &probe.MediaInfo{
		Path:     "in.mp4",
		Duration: 600,
		Video:    &probe.VideoStream{Index: 0, Codec: "h264", Width: 1920, Height: 1080},
		Audios:   []probe.AudioStream{{Index: 1, Codec: "pcm_s16le", Channels: 2}},
	}
	args := BuildAACArgs(info, Settings{}, "out.mp4")
	if !containsSeq(args, "-map", "0:v:0") || !containsSeq(args, "-map", "0:a:0") {
		t.Errorf("must map first video and audio: %v", args)
	}
	if !containsSeq(args, "-c:v", "copy") {
		t.Errorf("video must be copied: %v", args)
	}
	if !containsSeq(args, "-c:a", "aac", "-profile:a", "aac_low", "-b:a", "160k") {
		t.Errorf("audio must be AAC-LC 160k: %v", args)
	}
	if !containsSeq(args, "-n") {
		t.Errorf("reference command uses -n: %v", args)
	}
}

func TestAACOutputPath(t *testing.T) {
	dir := t.TempDir()
	got := AACOutputPath(filepath.Join(dir, "lesson.mov"), Settings{OutputDir: dir})
	want := filepath.Join(dir, "lesson_aac.mp4")
	if got != want {
		t.Errorf("AACOutputPath = %q, want %q", got, want)
	}
}

func TestBuildArgsForceAAC(t *testing.T) {
	info := &probe.MediaInfo{
		Path:   "in.mp4",
		Video:  &probe.VideoStream{Index: 0, Codec: "h264", Width: 1280, Height: 720},
		Audios: []probe.AudioStream{{Index: 1, Codec: "aac", Channels: 2}},
	}
	args := BuildArgs(info, Settings{AudioMode: "aac"}, "out.mp4")
	if containsSeq(args, "-c:a", "copy") {
		t.Errorf("forced mode must not copy audio: %v", args)
	}
	if !containsSeq(args, "-c:a", "aac", "-profile:a", "aac_low", "-ac", "2", "-b:a", "160k") {
		t.Errorf("expected AAC-LC 160k: %v", args)
	}
}

func TestSampleRateForcesReencode(t *testing.T) {
	info := &probe.MediaInfo{
		Path:   "in.mp4",
		Video:  &probe.VideoStream{Index: 0, Codec: "h264", Width: 1280, Height: 720},
		Audios: []probe.AudioStream{{Index: 1, Codec: "aac", Channels: 2, SampleRate: 44100}},
	}
	args := BuildArgs(info, Settings{SampleRate: 16000}, "out.mp4")
	if containsSeq(args, "-c:a", "copy") {
		t.Errorf("sample-rate change must re-encode audio: %v", args)
	}
	if !containsSeq(args, "-ar", "16000") {
		t.Errorf("expected -ar 16000: %v", args)
	}
	aac := BuildAACArgs(info, Settings{SampleRate: 16000}, "out.mp4")
	if !containsSeq(aac, "-ar", "16000") {
		t.Errorf("standalone AAC should honor sample rate: %v", aac)
	}
}

func indexOf(args []string, s string) int {
	for i, a := range args {
		if a == s {
			return i
		}
	}
	return -1
}
