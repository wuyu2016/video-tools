// Copyright 2026 师说 (edu.shishuo.tech)
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"edu.shishuo.tech/video-tools/internal/clip"
	"edu.shishuo.tech/video-tools/internal/encode"
	"edu.shishuo.tech/video-tools/internal/ffbin"
	"edu.shishuo.tech/video-tools/internal/framedetect"
	"edu.shishuo.tech/video-tools/internal/loudness"
	"edu.shishuo.tech/video-tools/internal/probe"
	"edu.shishuo.tech/video-tools/internal/proc"
	"edu.shishuo.tech/video-tools/internal/runner"
	"edu.shishuo.tech/video-tools/internal/update"
	"edu.shishuo.tech/video-tools/internal/validate"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const appVersionDefault = "0.1.0"

// defaultAppTitle is used when VIDEO_TOOLS_APP_TITLE is empty.
const defaultAppTitle = "师说转码校验工具"

func appTitle() string {
	if t := strings.TrimSpace(os.Getenv("VIDEO_TOOLS_APP_TITLE")); t != "" {
		return t
	}
	return defaultAppTitle
}

// appVersion and update-source defaults are overridable at build time:
// -ldflags "-X main.appVersion=x.y.z -X main.defaultUpdateRepo=owner/repo ...".
// Environment variables still take precedence at runtime.
var (
	appVersion          = appVersionDefault
	defaultUpdateSource string
	defaultUpdateURL    string
	defaultUpdateRepo   string
)

// defaultRulesScene is used when VIDEO_TOOLS_RULES_SCENE is not set. The 师说
// open API is not open yet; when the base URL is empty only the cache is used.
const defaultRulesScene = "classroom"

// App is the Wails binding surface.
type App struct {
	ctx    context.Context
	bin    ffbin.Binaries
	binErr error

	runner     *runner.Runner
	remote     *validate.Remote
	updater    *update.Updater
	updateErr  error
	settings   encode.Settings
	hwEncoders []string

	mu      sync.Mutex
	infos   map[string]*probe.MediaInfo
	frames  map[string]*framedetect.FrameReport
	reports map[string]*validate.Report
}

// NewApp constructs the application.
func NewApp() *App {
	return &App{
		infos:   map[string]*probe.MediaInfo{},
		frames:  map[string]*framedetect.FrameReport{},
		reports: map[string]*validate.Report{},
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.settings = encode.Settings{}.WithDefaults()
	a.bin, a.binErr = ffbin.Resolve(appVersion)
	if a.binErr != nil {
		return
	}

	baseURL := os.Getenv("VIDEO_TOOLS_RULES_URL")
	scene := os.Getenv("VIDEO_TOOLS_RULES_SCENE")
	if scene == "" {
		scene = defaultRulesScene
	}
	a.remote = validate.NewRemote(baseURL, scene)
	a.hwEncoders = encode.DetectHWEncoders(a.bin.FFmpeg)
	a.runner = runner.New(a.bin, a.emit)

	if s, ok := loadSettings(); ok {
		a.settings = s.WithDefaults()
	} else {
		a.settings = encode.Settings{}.WithDefaults()
	}
	a.runner.SetSettings(a.settings)
	a.initUpdater()
}

// emit forwards a Wails runtime event. The runtime aborts on non-lifecycle
// contexts, so tests calling startup with context.Background are skipped.
func (a *App) emit(event string, data any) {
	if a.ctx == nil || a.ctx == context.Background() {
		return
	}
	wruntime.EventsEmit(a.ctx, event, data)
}

func (a *App) initUpdater() {
	cfg := a.updateConfig()
	if cfg.Source == "" && cfg.ManifestURL == "" && cfg.GitHubRepo == "" {
		a.updateErr = errors.New("未配置更新源")
		return
	}
	up, err := update.New(cfg)
	if err != nil {
		a.updateErr = err
		return
	}
	a.updater = up
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 8*time.Second)
		defer cancel()
		res, err := up.Check(ctx)
		if err == nil && res.HasUpdate {
			a.emit("update:available", res)
		}
	}()
}

// updateConfig: env vars win over defaults baked at build time.
func (a *App) updateConfig() update.Config {
	return update.Config{
		Current:     appVersion,
		Source:      firstNonEmpty(os.Getenv("VIDEO_TOOLS_UPDATE_SOURCE"), defaultUpdateSource),
		ManifestURL: firstNonEmpty(os.Getenv("VIDEO_TOOLS_UPDATE_URL"), defaultUpdateURL),
		GitHubRepo:  firstNonEmpty(os.Getenv("VIDEO_TOOLS_UPDATE_REPO"), defaultUpdateRepo),
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func (a *App) ensure() error {
	if a.runner != nil {
		return nil
	}
	if a.binErr != nil {
		return a.binErr
	}
	return errors.New("应用尚未初始化")
}

// ---- environment / settings ----

// EnvView is shown in the header to confirm which ffmpeg is in use.
type EnvView struct {
	Title      string   `json:"title"`
	OK         bool     `json:"ok"`
	FFmpeg     string   `json:"ffmpeg"`
	FFprobe    string   `json:"ffprobe"`
	Source     string   `json:"source"`
	Version    string   `json:"version"`
	Error      string   `json:"error"`
	HWEncoders []string `json:"hwEncoders"`
}

// GetEnv reports the resolved ffmpeg binaries and hardware encoders.
func (a *App) GetEnv() EnvView {
	v := EnvView{Title: appTitle(), OK: a.binErr == nil, HWEncoders: a.hwEncoders}
	if a.binErr != nil {
		v.Error = a.binErr.Error()
		return v
	}
	v.FFmpeg = a.bin.FFmpeg
	v.FFprobe = a.bin.FFprobe
	v.Source = a.bin.Source
	v.Version = ffmpegVersion(a.bin.FFmpeg)
	return v
}

// GetSettings returns the current transcode settings.
func (a *App) GetSettings() encode.Settings { return a.settings }

// SaveSettings persists and applies settings, returning the normalized result.
func (a *App) SaveSettings(s encode.Settings) encode.Settings {
	a.settings = s.WithDefaults()
	if a.runner != nil {
		a.runner.SetSettings(a.settings)
	}
	saveSettings(a.settings)
	return a.settings
}

// ---- file selection ----

// PickFiles opens a multi-file dialog and returns chosen video paths.
func (a *App) PickFiles() ([]string, error) {
	return wruntime.OpenMultipleFilesDialog(a.ctx, wruntime.OpenDialogOptions{
		Title: "选择视频文件",
		Filters: []wruntime.FileFilter{{
			DisplayName: "视频文件",
			Pattern:     "*.mp4;*.mov;*.mkv;*.avi;*.flv;*.wmv;*.m4v;*.ts;*.webm;*.3gp;*.mpg;*.mpeg",
		}},
	})
}

// PickFolder opens a directory dialog and returns contained video paths.
func (a *App) PickFolder() ([]string, error) {
	dir, err := wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{Title: "选择视频文件夹"})
	if err != nil || dir == "" {
		return nil, err
	}
	return scanVideos(dir), nil
}

// PickOutputDir selects the output directory and persists it in settings.
func (a *App) PickOutputDir() (string, error) {
	dir, err := wruntime.OpenDirectoryDialog(a.ctx, wruntime.OpenDialogOptions{Title: "选择输出目录"})
	if err != nil || dir == "" {
		return "", err
	}
	a.settings.OutputDir = dir
	a.settings = a.settings.WithDefaults()
	if a.runner != nil {
		a.runner.SetSettings(a.settings)
	}
	saveSettings(a.settings)
	return dir, nil
}

// ---- jobs ----

// GetJobs returns all current jobs (for initial render).
func (a *App) GetJobs() []runner.Job {
	if a.runner == nil {
		return []runner.Job{}
	}
	return a.runner.List()
}

// AddFiles appends queued jobs for the given paths.
func (a *App) AddFiles(paths []string) ([]runner.Job, error) {
	if err := a.ensure(); err != nil {
		return nil, err
	}
	jobs := a.runner.Add(paths)
	a.probeAdded(jobs)
	return jobs, nil
}

// AddPaths accepts dropped files and folders, expands folders recursively and
// queues every discovered video.
func (a *App) AddPaths(paths []string) ([]runner.Job, error) {
	if err := a.ensure(); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	files := make([]string, 0, len(paths))
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			files = append(files, p)
		}
	}
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		if st.IsDir() {
			for _, f := range scanVideos(p) {
				add(f)
			}
		} else if videoExts[strings.ToLower(filepath.Ext(p))] {
			add(p)
		}
	}
	if len(files) == 0 {
		return []runner.Job{}, nil
	}
	jobs := a.runner.Add(files)
	a.probeAdded(jobs)
	return jobs, nil
}

// probeAdded fills media info in the background so the list shows codec and
// audio details as soon as files are added.
func (a *App) probeAdded(jobs []runner.Job) {
	for _, j := range jobs {
		go func(id, path string) {
			info, err := probe.Probe(a.bin.FFprobe, path)
			if err != nil {
				return
			}
			a.mu.Lock()
			a.infos[path] = info
			a.mu.Unlock()
			a.runner.SetInfo(id, info)
		}(j.ID, j.InputPath)
	}
}

// RemoveJob removes a non-running job.
func (a *App) RemoveJob(id string) {
	if a.runner != nil {
		a.runner.Remove(id)
	}
}

// Start begins processing queued jobs with the given settings.
func (a *App) Start(s encode.Settings) error {
	if err := a.ensure(); err != nil {
		return err
	}
	a.settings = s.WithDefaults()
	saveSettings(a.settings)
	a.runner.SetSettings(a.settings)
	a.runner.Start()
	return nil
}

// CancelJob cancels a single job.
func (a *App) CancelJob(id string) {
	if a.runner != nil {
		a.runner.Cancel(id)
	}
}

// CancelAll cancels all running and queued jobs.
func (a *App) CancelAll() {
	if a.runner != nil {
		a.runner.CancelAll()
	}
}

// Clip validates the start/end window and starts an immediate re-encoded clip
// job. The window must be strictly longer than 5 minutes.
func (a *App) Clip(path, start, end string) (runner.Job, error) {
	if err := a.ensure(); err != nil {
		return runner.Job{}, err
	}
	st, err := clip.Parse(start)
	if err != nil {
		return runner.Job{}, fmt.Errorf("开始时间: %w", err)
	}
	en, err := clip.Parse(end)
	if err != nil {
		return runner.Job{}, fmt.Errorf("结束时间: %w", err)
	}
	info, err := a.Probe(path)
	if err != nil {
		return runner.Job{}, err
	}
	if err := clip.Validate(st, en, info.Duration); err != nil {
		return runner.Job{}, err
	}
	job := a.runner.AddClip(path, st, en)
	a.runner.StartOne(job.ID)
	return job, nil
}

// TranscodeJob starts one queued transcode job with the given settings. If the
// job already finished, a fresh transcode is queued for the same input.
func (a *App) TranscodeJob(id string, s encode.Settings) error {
	if err := a.ensure(); err != nil {
		return err
	}
	a.settings = s.WithDefaults()
	saveSettings(a.settings)
	a.runner.SetSettings(a.settings)
	if err := a.runner.StartQueued(id); err == nil {
		return nil
	}
	var path string
	var status runner.Status
	var found bool
	for _, j := range a.runner.List() {
		if j.ID == id {
			path, status, found = j.InputPath, j.Status, true
			break
		}
	}
	if !found {
		return errors.New("任务不存在")
	}
	if status == runner.StatusRunning {
		return errors.New("该任务正在转码")
	}
	jobs := a.runner.Add([]string{path})
	if len(jobs) > 0 {
		a.runner.StartOne(jobs[0].ID)
	}
	return nil
}

// ConvertAudio remuxes the video untouched and re-encodes the first audio
// track to AAC-LC 160k, honoring the sample-rate setting.
func (a *App) ConvertAudio(path string, s encode.Settings) (runner.Job, error) {
	if err := a.ensure(); err != nil {
		return runner.Job{}, err
	}
	info, err := a.Probe(path)
	if err != nil {
		return runner.Job{}, err
	}
	if len(info.Audios) == 0 {
		return runner.Job{}, errors.New("该视频没有音频流")
	}
	a.runner.SetSettings(s.WithDefaults())
	job := a.runner.AddAAC(path)
	a.runner.StartOne(job.ID)
	return job, nil
}

// ---- probe / frame detection ----

// Probe returns media info for a file.
func (a *App) Probe(path string) (*probe.MediaInfo, error) {
	if a.binErr != nil {
		return nil, a.binErr
	}
	info, err := probe.Probe(a.bin.FFprobe, path)
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.infos[path] = info
	a.mu.Unlock()
	return info, nil
}

// FrameDetectView bundles media info with the frame report for the detail modal.
type FrameDetectView struct {
	Info  *probe.MediaInfo         `json:"info"`
	Frame *framedetect.FrameReport `json:"frame"`
}

// DetectFrames probes the file and returns metadata only; keyframes are
// scanned separately via ScanKeyframes.
func (a *App) DetectFrames(path string) (*FrameDetectView, error) {
	if a.binErr != nil {
		return nil, a.binErr
	}
	info, err := a.Probe(path)
	if err != nil {
		return nil, err
	}
	rep := framedetect.Describe(info)
	a.mu.Lock()
	a.frames[path] = rep
	a.mu.Unlock()
	return &FrameDetectView{Info: info, Frame: rep}, nil
}

// ScanKeyframes scans keyframes for a probed file, emitting frame:progress.
func (a *App) ScanKeyframes(path string) (*framedetect.FrameReport, error) {
	if a.binErr != nil {
		return nil, a.binErr
	}
	a.mu.Lock()
	info := a.infos[path]
	a.mu.Unlock()
	if info == nil {
		var err error
		info, err = a.Probe(path)
		if err != nil {
			return nil, err
		}
	}
	a.emitFrameProgress(path, 2, "扫描关键帧")
	rep, err := framedetect.DetectProgress(a.bin.FFprobe, info, func(frac float64) {
		a.emitFrameProgress(path, 2+frac*98, "扫描关键帧")
	})
	if err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.frames[path] = rep
	a.mu.Unlock()
	a.emitFrameProgress(path, 100, "完成")
	return rep, nil
}

// AnalyzeAudio measures the first audio track's mean/max volume. It decodes the
// whole track, so long videos can take a while.
func (a *App) AnalyzeAudio(path string) (*loudness.Report, error) {
	if a.binErr != nil {
		return nil, a.binErr
	}
	return loudness.Detect(a.bin.FFmpeg, path)
}

func (a *App) emitFrameProgress(path string, pct float64, stage string) {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	a.emit("frame:progress", map[string]any{
		"path":  path,
		"pct":   pct,
		"stage": stage,
	})
}

// ---- validation (independent of transcode) ----

// ValidateView is the per-file validation outcome.
type ValidateView struct {
	Path   string           `json:"path"`
	Report *validate.Report `json:"report,omitempty"`
	Error  string           `json:"error,omitempty"`
}

// Validate runs the built-in spec checks (duration/resolution/bitrate/fps, same
// thresholds as the Java backend) and additionally applies remote rules when a
// ruleset is available. Offline only limits the remote part.
func (a *App) Validate(paths []string) ([]ValidateView, error) {
	if a.binErr != nil {
		return nil, a.binErr
	}
	var ruleset *validate.Ruleset
	var fetchedAt time.Time
	note := ""
	if a.remote != nil {
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		fetched, err := a.remote.Fetch(ctx)
		cancel()
		if err == nil && fetched != nil {
			ruleset = fetched.Ruleset
			fetchedAt = fetched.FetchedAt
		} else {
			note = "未获取到远程规则，仅执行本地规格校验"
		}
	}
	out := make([]ValidateView, 0, len(paths))
	for _, p := range paths {
		info, perr := probe.Probe(a.bin.FFprobe, p)
		if perr != nil {
			out = append(out, ValidateView{Path: p, Error: perr.Error()})
			continue
		}
		frame := framedetect.Describe(info)
		results := validate.CheckSpec(info, frame, validate.DefaultSpecConfig())
		version := 0
		if ruleset != nil {
			rr := validate.Evaluate(info, frame, ruleset)
			results = append(results, rr.Results...)
			version = rr.Version
		}
		rep := validate.NewReport(p, version, fetchedAt, results)
		rep.Note = note
		a.mu.Lock()
		a.reports[p] = rep
		a.infos[p] = info
		if _, ok := a.frames[p]; !ok {
			a.frames[p] = frame
		}
		a.mu.Unlock()
		out = append(out, ValidateView{Path: p, Report: rep})
	}
	return out, nil
}

// RulesStatusView reports whether a ruleset is available and its provenance.
type RulesStatusView struct {
	Available bool   `json:"available"`
	Source    string `json:"source"`
	Version   int    `json:"version"`
	FetchedAt string `json:"fetchedAt"`
	Error     string `json:"error"`
}

// RulesStatus reports cached ruleset availability (fast, no network).
func (a *App) RulesStatus() RulesStatusView {
	if a.remote == nil {
		return RulesStatusView{Error: "校验未初始化"}
	}
	v, at, ok := a.remote.CachedInfo()
	if ok {
		return RulesStatusView{Available: true, Source: "cache", Version: v, FetchedAt: at.Format(time.RFC3339)}
	}
	return RulesStatusView{Available: false, Error: "暂无远程规则：仍可执行本地规格校验，可载入示例规则"}
}

// LoadMockRules caches the built-in sample ruleset so validation works offline.
func (a *App) LoadMockRules() error {
	if a.remote == nil {
		return errors.New("校验未初始化")
	}
	return a.remote.SaveRuleset(validate.DefaultRuleset())
}

// ---- self update ----

// GetAppVersion returns the current application version.
func (a *App) GetAppVersion() string { return appVersion }

// CheckUpdate queries the configured update source for a newer version.
func (a *App) CheckUpdate() (update.CheckResult, error) {
	if a.updater == nil {
		msg := "未配置更新源"
		if a.updateErr != nil {
			msg = a.updateErr.Error()
		}
		return update.CheckResult{Configured: false, Current: appVersion, Error: msg}, errors.New(msg)
	}
	ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
	defer cancel()
	res, err := a.updater.Check(ctx)
	if res == nil {
		res = &update.CheckResult{Configured: true, Current: appVersion}
	}
	return *res, err
}

// DownloadUpdate downloads the pending update with progress events.
func (a *App) DownloadUpdate() error {
	if a.updater == nil {
		return errors.New("未配置更新源")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 10*time.Minute)
	defer cancel()
	var last time.Time
	return a.updater.Download(ctx, func(done, total int64) {
		now := time.Now()
		if total > 0 && done < total && now.Sub(last) < 200*time.Millisecond {
			return
		}
		last = now
		a.emit("update:progress", map[string]int64{"done": done, "total": total})
	})
}

// ApplyUpdate replaces the executable. With relaunch it starts the new build and
// quits the current one.
func (a *App) ApplyUpdate(relaunch bool) error {
	if a.updater == nil {
		return errors.New("未配置更新源")
	}
	if err := a.updater.Apply(relaunch); err != nil {
		return err
	}
	if relaunch && a.ctx != nil {
		wruntime.Quit(a.ctx)
	}
	return nil
}

// ---- misc ----

// RevealInExplorer opens the file's containing folder / selects the file.
func (a *App) RevealInExplorer(path string) {
	if path == "" {
		return
	}
	if _, err := os.Stat(path); err != nil {
		return
	}
	switch runtime.GOOS {
	case "windows":
		_ = exec.Command("explorer", "/select,", path).Start()
	case "darwin":
		_ = exec.Command("open", "-R", path).Start()
	default:
		_ = exec.Command("xdg-open", filepath.Dir(path)).Start()
	}
}

var videoExts = map[string]bool{
	".mp4": true, ".mov": true, ".mkv": true, ".avi": true, ".flv": true,
	".wmv": true, ".m4v": true, ".ts": true, ".webm": true, ".3gp": true,
	".mpg": true, ".mpeg": true, ".m2ts": true, ".mts": true,
}

func scanVideos(root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if videoExts[strings.ToLower(filepath.Ext(p))] {
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

func ffmpegVersion(ffmpeg string) string {
	cmd := exec.Command(ffmpeg, "-version")
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	first := strings.SplitN(string(out), "\n", 2)[0]
	return strings.TrimSpace(first)
}

// ---- settings persistence ----

type persistedConfig struct {
	Settings encode.Settings `json:"settings"`
}

func configPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "video-tools", "config.json"), nil
}

func saveSettings(s encode.Settings) {
	p, err := configPath()
	if err != nil {
		return
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return
	}
	data, err := json.MarshalIndent(persistedConfig{Settings: s}, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(p, data, 0o644)
}

func loadSettings() (encode.Settings, bool) {
	p, err := configPath()
	if err != nil {
		return encode.Settings{}, false
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return encode.Settings{}, false
	}
	var c persistedConfig
	if err := json.Unmarshal(data, &c); err != nil {
		return encode.Settings{}, false
	}
	return c.Settings, true
}
