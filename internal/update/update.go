// Package update implements app self-update: version check (manifest or GitHub),
// download with sha256 verification, and replacing the running executable.
package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Release is a resolved update candidate for the current platform.
type Release struct {
	Version   string
	Notes     string
	URL       string
	SHA256    string
	Size      int64
	AssetName string
}

// Provider resolves the latest available release.
type Provider interface {
	Latest(ctx context.Context) (*Release, error)
}

// Config configures an Updater.
type Config struct {
	Current     string // current app version
	Source      string // "manifest" | "github"
	ManifestURL string // for manifest source
	GitHubRepo  string // owner/repo for github source
	Client      *http.Client
	Target      string // executable to replace; defaults to os.Executable()
}

// Updater checks, downloads and applies updates. Only the main executable is
// replaced; sidecar/embedded ffmpeg is untouched.
type Updater struct {
	current      string
	goos, goarch string
	provider     Provider
	client       *http.Client
	target       string

	mu      sync.Mutex
	release *Release
	staged  string
}

// New builds an Updater. It returns an error when the source is not configured.
func New(cfg Config) (*Updater, error) {
	client := cfg.Client
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	u := &Updater{
		current: normalizeVersion(cfg.Current),
		goos:    runtime.GOOS,
		goarch:  runtime.GOARCH,
		client:  client,
		target:  cfg.Target,
	}
	if u.target == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, err
		}
		if resolved, e := filepath.EvalSymlinks(exe); e == nil {
			exe = resolved
		}
		u.target = exe
	}
	switch strings.ToLower(cfg.Source) {
	case "github":
		if cfg.GitHubRepo == "" {
			return nil, errors.New("GitHub 更新源需配置仓库 owner/repo")
		}
		u.provider = &githubProvider{repo: cfg.GitHubRepo, client: client, goos: u.goos, goarch: u.goarch}
	case "manifest", "":
		if cfg.ManifestURL == "" {
			return nil, errors.New("未配置更新源")
		}
		u.provider = &manifestProvider{url: cfg.ManifestURL, client: client, goos: u.goos, goarch: u.goarch}
	default:
		return nil, fmt.Errorf("未知更新源: %s", cfg.Source)
	}
	return u, nil
}

// CheckResult reports the outcome of a version check.
type CheckResult struct {
	Configured bool   `json:"configured"`
	HasUpdate  bool   `json:"hasUpdate"`
	Current    string `json:"current"`
	Latest     string `json:"latest"`
	Notes      string `json:"notes"`
	Size       int64  `json:"size"`
	AssetName  string `json:"assetName"`
	Error      string `json:"error"`
}

// Check queries the provider and compares versions.
func (u *Updater) Check(ctx context.Context) (*CheckResult, error) {
	res := &CheckResult{Configured: true, Current: u.current}
	rel, err := u.provider.Latest(ctx)
	if err != nil {
		res.Error = err.Error()
		return res, err
	}
	u.mu.Lock()
	u.release = rel
	u.mu.Unlock()

	res.Latest = normalizeVersion(rel.Version)
	res.Notes = rel.Notes
	res.Size = rel.Size
	res.AssetName = rel.AssetName
	res.HasUpdate = CompareVersions(res.Latest, res.Current) > 0
	return res, nil
}

// Download fetches the update asset to a temp file and verifies its checksum.
func (u *Updater) Download(ctx context.Context, onProgress func(done, total int64)) error {
	u.mu.Lock()
	rel := u.release
	u.mu.Unlock()
	if rel == nil {
		return errors.New("请先检查更新")
	}
	dest := filepath.Join(os.TempDir(), "video-tools-update-"+sanitize(rel.Version)+extOf(rel.AssetName))
	if err := downloadFile(ctx, u.client, rel.URL, dest, rel, onProgress); err != nil {
		return err
	}
	u.mu.Lock()
	u.staged = dest
	u.mu.Unlock()
	return nil
}

// Apply replaces the current executable with the staged download. When relaunch
// is true it starts the new executable (the caller should then quit the app).
func (u *Updater) Apply(relaunch bool) error {
	u.mu.Lock()
	staged := u.staged
	target := u.target
	u.mu.Unlock()
	if staged == "" {
		return errors.New("尚未下载更新")
	}
	if err := applyFiles(target, staged); err != nil {
		return err
	}
	u.mu.Lock()
	u.staged = ""
	u.mu.Unlock()
	if relaunch {
		cmd := exec.Command(target)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("重启失败: %w", err)
		}
	}
	return nil
}

// ---- version helpers ----

// CompareVersions returns -1/0/1 comparing dotted versions (leading v ignored).
func CompareVersions(a, b string) int {
	a = strings.TrimPrefix(normalizeVersion(a), "v")
	b = strings.TrimPrefix(normalizeVersion(b), "v")
	ap := strings.Split(a, ".")
	bp := strings.Split(b, ".")
	n := len(ap)
	if len(bp) > n {
		n = len(bp)
	}
	for i := 0; i < n; i++ {
		x, y := 0, 0
		if i < len(ap) {
			x = leadingInt(ap[i])
		}
		if i < len(bp) {
			y = leadingInt(bp[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func leadingInt(s string) int {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0
	}
	n, _ := strconv.Atoi(s[:i])
	return n
}

func normalizeVersion(v string) string {
	return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(v), "v"))
}

func sanitize(v string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			return r
		default:
			return '_'
		}
	}, v)
}

func extOf(name string) string {
	ext := filepath.Ext(name)
	if ext == "" && runtime.GOOS == "windows" {
		return ".exe"
	}
	return ext
}

// ---- download / apply ----

func downloadFile(ctx context.Context, client *http.Client, url, dest string, rel *Release, onProgress func(int64, int64)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败: HTTP %d", resp.StatusCode)
	}

	total := rel.Size
	if total <= 0 {
		total = resp.ContentLength
	}

	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()

	h := sha256.New()
	buf := make([]byte, 64*1024)
	var done int64
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			h.Write(buf[:n])
			done += int64(n)
			if onProgress != nil {
				onProgress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}

	if rel.SHA256 != "" {
		got := hex.EncodeToString(h.Sum(nil))
		if !strings.EqualFold(got, rel.SHA256) {
			_ = os.Remove(dest)
			return errors.New("校验失败: sha256 不匹配")
		}
	}
	return nil
}

func applyFiles(target, staged string) error {
	if target == "" {
		return errors.New("无法定位程序路径")
	}
	if _, err := os.Stat(staged); err != nil {
		return fmt.Errorf("更新文件不存在: %w", err)
	}
	backup := target + ".old"
	_ = os.Remove(backup)
	if err := os.Rename(target, backup); err != nil {
		return fmt.Errorf("准备替换失败(目录是否可写?): %w", err)
	}
	if err := copyFile(staged, target); err != nil {
		_ = os.Rename(backup, target) // restore original on failure
		return fmt.Errorf("写入新版本失败: %w", err)
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(target, 0o755)
	}
	_ = os.Remove(staged)
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
