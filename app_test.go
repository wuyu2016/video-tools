package main

import (
	"context"
	"os/exec"
	"path/filepath"
	"testing"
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
