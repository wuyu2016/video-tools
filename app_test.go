package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"edu.shishuo.tech/video-tools/internal/encode"
	"edu.shishuo.tech/video-tools/internal/ffbin"
	"edu.shishuo.tech/video-tools/internal/probe"
	"edu.shishuo.tech/video-tools/internal/runner"
	"edu.shishuo.tech/video-tools/internal/validate"
)

func TestStartupResolvesEnv(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	a := NewApp()
	a.startup(context.Background())

	env := a.GetEnv()
	if !env.OK {
		t.Fatalf("env not ok: %s", env.Error)
	}
	if a.runner == nil {
		t.Fatal("runner not initialized")
	}
	if env.Source == "" {
		t.Error("expected a binary source")
	}
}

func TestValidateOfflineWithMockRules(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH")
	}

	a := NewApp()
	a.startup(context.Background())
	if !a.GetEnv().OK {
		t.Skip("ffmpeg not resolved")
	}
	if err := a.LoadMockRules(); err != nil {
		t.Fatalf("load mock rules: %v", err)
	}
	if st := a.RulesStatus(); !st.Available {
		t.Fatalf("rules not available after mock load: %+v", st)
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "sample.mp4")
	args := []string{
		"-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=1280x720:rate=30",
		"-f", "lavfi", "-i", "sine=frequency=440",
		"-t", "2",
		"-c:v", "libx264", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-ac", "2",
		src,
	}
	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate sample: %v\n%s", err, out)
	}

	res, err := a.Validate([]string{src})
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if len(res) != 1 || res[0].Report == nil {
		t.Fatalf("unexpected validate result: %+v", res)
	}
	if len(res[0].Report.Results) == 0 {
		t.Error("expected rule results")
	}
}

func TestUpdateConfigDefaults(t *testing.T) {
	oldSrc, oldURL, oldRepo := defaultUpdateSource, defaultUpdateURL, defaultUpdateRepo
	defer func() {
		defaultUpdateSource, defaultUpdateURL, defaultUpdateRepo = oldSrc, oldURL, oldRepo
	}()
	defaultUpdateSource, defaultUpdateURL, defaultUpdateRepo = "github", "https://example.test/update.json", "baked/repo"
	t.Setenv("VIDEO_TOOLS_UPDATE_SOURCE", "")
	t.Setenv("VIDEO_TOOLS_UPDATE_URL", "")
	t.Setenv("VIDEO_TOOLS_UPDATE_REPO", "")

	cfg := (&App{}).updateConfig()
	if cfg.Source != "github" || cfg.ManifestURL != "https://example.test/update.json" || cfg.GitHubRepo != "baked/repo" {
		t.Fatalf("baked defaults not applied: %+v", cfg)
	}

	t.Setenv("VIDEO_TOOLS_UPDATE_SOURCE", "manifest")
	t.Setenv("VIDEO_TOOLS_UPDATE_REPO", "env/repo")
	cfg = (&App{}).updateConfig()
	if cfg.Source != "manifest" || cfg.GitHubRepo != "env/repo" {
		t.Fatalf("env should override baked defaults: %+v", cfg)
	}
}

func TestAppTitleConfig(t *testing.T) {
	t.Setenv("VIDEO_TOOLS_APP_TITLE", "")
	if got := appTitle(); got != defaultAppTitle {
		t.Errorf("default title = %q, want %q", got, defaultAppTitle)
	}
	t.Setenv("VIDEO_TOOLS_APP_TITLE", "  自定义标题  ")
	if got := appTitle(); got != "自定义标题" {
		t.Errorf("custom title = %q", got)
	}
}

func TestClipValidation(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	a := NewApp()
	a.startup(context.Background())
	if !a.GetEnv().OK {
		t.Skip("ffmpeg not resolved")
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "short.mp4")
	args := []string{
		"-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-t", "10",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		src,
	}
	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate sample: %v\n%s", err, out)
	}

	if _, err := a.Clip(src, "00:00:00", "00:00:05"); err == nil || !strings.Contains(err.Error(), "5 分钟") {
		t.Fatalf("short window should be rejected, got %v", err)
	}
	if _, err := a.Clip(src, "00:00:00", "00:10:00"); err == nil || !strings.Contains(err.Error(), "超出") {
		t.Fatalf("window beyond media duration should be rejected, got %v", err)
	}
}

func TestClipProducesLongEnoughOutput(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	a := NewApp()
	a.startup(context.Background())
	if !a.GetEnv().OK {
		t.Skip("ffmpeg not resolved")
	}
	a.runner = runner.New(a.bin, nil)
	a.runner.SetSettings(encode.Settings{CRF: 35, Preset: "ultrafast", Concurrency: 1}.WithDefaults())

	dir := t.TempDir()
	src := filepath.Join(dir, "long.mp4")
	args := []string{
		"-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-t", "310",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		src,
	}
	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate sample: %v\n%s", err, out)
	}

	job, err := a.Clip(src, "00:00:00", "00:05:10")
	if err != nil {
		t.Fatalf("start clip: %v", err)
	}

	deadline := time.Now().Add(2 * time.Minute)
	for {
		for _, j := range a.GetJobs() {
			if j.ID != job.ID {
				continue
			}
			switch j.Status {
			case runner.StatusDone:
				if !strings.Contains(filepath.Base(j.OutputPath), "_clip_") {
					t.Errorf("unexpected output name: %s", j.OutputPath)
				}
				info, err := probe.Probe(a.bin.FFprobe, j.OutputPath)
				if err != nil {
					t.Fatalf("probe output: %v", err)
				}
				if info.Duration <= 300 {
					t.Errorf("clipped duration = %.1fs, want > 300s", info.Duration)
				}
				return
			case runner.StatusFailed:
				t.Fatalf("clip failed: %s", j.Err)
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("clip timed out")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestDetectFramesMetadataThenScanKeyframes(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	a := NewApp()
	a.startup(context.Background())
	if !a.GetEnv().OK {
		t.Skip("ffmpeg not resolved")
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "frames.mp4")
	args := []string{
		"-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-t", "2",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		src,
	}
	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate sample: %v\n%s", err, out)
	}

	view, err := a.DetectFrames(src)
	if err != nil {
		t.Fatalf("detect frames: %v", err)
	}
	if view.Info == nil || view.Frame == nil {
		t.Fatalf("unexpected view: %+v", view)
	}
	if view.Info.Duration <= 0 {
		t.Errorf("duration = %v", view.Info.Duration)
	}
	if view.Frame.KeyframeCount != 0 || len(view.Frame.Keyframes) != 0 {
		t.Errorf("metadata-only report must not scan keyframes: %+v", view.Frame)
	}

	rep, err := a.ScanKeyframes(src)
	if err != nil {
		t.Fatalf("scan keyframes: %v", err)
	}
	if rep.KeyframeCount == 0 || len(rep.Keyframes) == 0 {
		t.Errorf("expected keyframes after scan: %+v", rep)
	}
}

func TestAnalyzeAudioLoudness(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	a := NewApp()
	a.startup(context.Background())
	if !a.GetEnv().OK {
		t.Skip("ffmpeg not resolved")
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "loud.mp4")
	args := []string{
		"-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440",
		"-t", "2",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-ac", "2",
		src,
	}
	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate sample: %v\n%s", err, out)
	}

	rep, err := a.AnalyzeAudio(src)
	if err != nil {
		t.Fatalf("analyze audio: %v", err)
	}
	if rep.MaxDB > 0 || rep.MeanDB > 0 {
		t.Errorf("volume should be <= 0 dB: %+v", rep)
	}
	if rep.MeanDB > rep.MaxDB {
		t.Errorf("mean should not exceed max: %+v", rep)
	}
}

func TestConvertAudioProducesAAC(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	a := NewApp()
	a.startup(context.Background())
	if !a.GetEnv().OK {
		t.Skip("ffmpeg not resolved")
	}
	a.runner.SetSettings(encode.Settings{CRF: 35, Preset: "ultrafast", Concurrency: 1}.WithDefaults())

	dir := t.TempDir()
	src := filepath.Join(dir, "audio-src.mp4")
	args := []string{
		"-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440",
		"-t", "2",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-ac", "2",
		src,
	}
	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate sample: %v\n%s", err, out)
	}

	job, err := a.ConvertAudio(src, encode.Settings{CRF: 35, Preset: "ultrafast", Concurrency: 1})
	if err != nil {
		t.Fatalf("convert audio: %v", err)
	}
	if job.Kind != runner.KindAAC {
		t.Errorf("kind = %q, want aac", job.Kind)
	}

	deadline := time.Now().Add(time.Minute)
	for {
		for _, j := range a.GetJobs() {
			if j.ID != job.ID {
				continue
			}
			switch j.Status {
			case runner.StatusDone:
				info, err := probe.Probe(a.bin.FFprobe, j.OutputPath)
				if err != nil {
					t.Fatalf("probe output: %v", err)
				}
				if info.Video == nil || info.Video.Codec != "h264" {
					t.Errorf("video should be copied as h264: %+v", info.Video)
				}
				if len(info.Audios) == 0 || info.Audios[0].Codec != "aac" {
					t.Errorf("audio should be aac: %+v", info.Audios)
				}
				return
			case runner.StatusFailed:
				t.Fatalf("job failed: %s", j.Err)
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("convert audio timed out")
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestAddPathsProbesInfo(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	a := NewApp()
	a.startup(context.Background())
	if !a.GetEnv().OK {
		t.Skip("ffmpeg not resolved")
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "probe.mp4")
	args := []string{
		"-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-f", "lavfi", "-i", "sine=frequency=440",
		"-t", "2",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-ac", "2",
		src,
	}
	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate sample: %v\n%s", err, out)
	}

	if _, err := a.AddPaths([]string{src}); err != nil {
		t.Fatalf("add paths: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		for _, j := range a.GetJobs() {
			if j.InputPath == src && j.Info != nil {
				if j.Info.Video == nil || len(j.Info.Audios) == 0 {
					t.Fatalf("incomplete info: %+v", j.Info)
				}
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatal("media info was not probed after add")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestAddPathsExpandsFolder(t *testing.T) {
	a := NewApp()
	a.runner = runner.New(ffbin.Binaries{}, nil)
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		filepath.Join(dir, "a.mov"),
		filepath.Join(sub, "b.mp4"),
		filepath.Join(dir, "note.txt"),
	} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	jobs, err := a.AddPaths([]string{dir, filepath.Join(dir, "a.mov")})
	if err != nil {
		t.Fatalf("add paths: %v", err)
	}
	if len(jobs) != 2 {
		t.Fatalf("jobs = %d, want 2", len(jobs))
	}
}

func TestValidateAlwaysRunsSpec(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not on PATH")
	}
	a := NewApp()
	a.startup(context.Background())
	if !a.GetEnv().OK {
		t.Skip("ffmpeg not resolved")
	}

	dir := t.TempDir()
	src := filepath.Join(dir, "short.mp4")
	args := []string{
		"-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc=size=160x120:rate=10",
		"-t", "10",
		"-c:v", "libx264", "-preset", "ultrafast", "-pix_fmt", "yuv420p",
		src,
	}
	if out, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		t.Fatalf("generate sample: %v\n%s", err, out)
	}

	res, err := a.Validate([]string{src})
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if len(res) != 1 || res[0].Report == nil {
		t.Fatalf("unexpected validate result: %+v", res)
	}
	ids := map[string]validate.Result{}
	for _, r := range res[0].Report.Results {
		ids[r.RuleID] = r
	}
	for _, id := range []string{"spec_duration", "spec_resolution", "spec_bitrate", "spec_fps"} {
		if _, ok := ids[id]; !ok {
			t.Errorf("missing %s", id)
		}
	}
	if d := ids["spec_duration"]; d.Status != validate.StatusFail {
		t.Errorf("10s sample should fail duration, got %s", d.Status)
	}
}
