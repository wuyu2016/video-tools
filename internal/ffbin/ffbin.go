// Package ffbin locates the ffmpeg/ffprobe executables. Resolution order:
// embedded FS (build tag "embedff") -> sidecar next to the app -> PATH.
package ffbin

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// embeddedBinFS is populated by embed_ff.go when built with the "embedff" tag.
var embeddedBinFS fs.FS

// Binaries holds resolved executable paths.
type Binaries struct {
	FFmpeg  string `json:"ffmpeg"`
	FFprobe string `json:"ffprobe"`
	Source  string `json:"source"` // embed | sidecar | path
}

// Valid reports whether both executables were resolved.
func (b Binaries) Valid() bool { return b.FFmpeg != "" && b.FFprobe != "" }

func exeName(base string) string {
	if runtime.GOOS == "windows" {
		return base + ".exe"
	}
	return base
}

// Resolve locates ffmpeg/ffprobe. version is used to namespace the extraction cache.
// Order: env override -> embedded -> sidecar -> known install dirs -> PATH.
func Resolve(version string) (Binaries, error) {
	if b, ok := fromEnv(); ok {
		return b, nil
	}
	if embeddedBinFS != nil {
		if b, err := extractEmbedded(version); err == nil && b.Valid() {
			return b, nil
		}
	}
	if b, ok := sidecar(); ok {
		return b, nil
	}
	if b, ok := fromKnownDirs(); ok {
		return b, nil
	}
	return fromPath()
}

// fromEnv honors explicit overrides, useful on macOS where GUI apps do not
// inherit the shell PATH (so Homebrew is invisible to exec.LookPath).
func fromEnv() (Binaries, bool) {
	fm := os.Getenv("VIDEO_TOOLS_FFMPEG")
	fp := os.Getenv("VIDEO_TOOLS_FFPROBE")
	if fm != "" && fp != "" && fileExists(fm) && fileExists(fp) {
		return Binaries{FFmpeg: fm, FFprobe: fp, Source: "env"}, true
	}
	if dir := os.Getenv("VIDEO_TOOLS_FFMPEG_DIR"); dir != "" {
		a := filepath.Join(dir, exeName("ffmpeg"))
		b := filepath.Join(dir, exeName("ffprobe"))
		if fileExists(a) && fileExists(b) {
			return Binaries{FFmpeg: a, FFprobe: b, Source: "env"}, true
		}
	}
	return Binaries{}, false
}

// fromKnownDirs probes common install locations. On macOS the GUI PATH is
// minimal, so Homebrew (/opt/homebrew/bin, /usr/local/bin) is not on PATH.
func fromKnownDirs() (Binaries, bool) {
	for _, dir := range knownDirs() {
		fm := filepath.Join(dir, exeName("ffmpeg"))
		fp := filepath.Join(dir, exeName("ffprobe"))
		if fileExists(fm) && fileExists(fp) {
			return Binaries{FFmpeg: fm, FFprobe: fp, Source: "known"}, true
		}
	}
	return Binaries{}, false
}

func knownDirs() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin", "/usr/bin", "/bin"}
	case "linux":
		return []string{"/usr/local/bin", "/usr/bin", "/snap/bin", "/bin"}
	}
	return nil
}

func sidecar() (Binaries, bool) {
	exe, err := os.Executable()
	if err != nil {
		return Binaries{}, false
	}
	dir := filepath.Dir(exe)
	for _, d := range []string{dir, filepath.Join(dir, "bin")} {
		fm := filepath.Join(d, exeName("ffmpeg"))
		fp := filepath.Join(d, exeName("ffprobe"))
		if fileExists(fm) && fileExists(fp) {
			return Binaries{FFmpeg: fm, FFprobe: fp, Source: "sidecar"}, true
		}
	}
	return Binaries{}, false
}

func fromPath() (Binaries, error) {
	fm, e1 := exec.LookPath(exeName("ffmpeg"))
	fp, e2 := exec.LookPath(exeName("ffprobe"))
	if e1 != nil || e2 != nil {
		hint := "请放到程序旁的 bin/ 目录、用 embedff 构建，或安装到 PATH"
		if runtime.GOOS == "darwin" {
			hint = "请安装 ffmpeg(macOS 可 brew install ffmpeg)，或用 VIDEO_TOOLS_FFMPEG_DIR 指定目录"
		}
		return Binaries{}, errors.New("未找到 ffmpeg/ffprobe：" + hint)
	}
	return Binaries{FFmpeg: fm, FFprobe: fp, Source: "path"}, nil
}

func extractEmbedded(version string) (Binaries, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return Binaries{}, err
	}
	dir := filepath.Join(cache, "video-tools", "bin", sanitizeVersion(version))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return Binaries{}, err
	}
	fm, err := ensureEmbedded(dir, "ffmpeg")
	if err != nil {
		return Binaries{}, err
	}
	fp, err := ensureEmbedded(dir, "ffprobe")
	if err != nil {
		return Binaries{}, err
	}
	return Binaries{FFmpeg: fm, FFprobe: fp, Source: "embed"}, nil
}

func ensureEmbedded(dir, base string) (string, error) {
	target := filepath.Join(dir, exeName(base))
	if info, err := os.Stat(target); err == nil && info.Size() > 0 {
		return target, nil
	}
	src, err := embeddedBinFS.Open(exeName(base))
	if err != nil {
		src, err = embeddedBinFS.Open(base)
		if err != nil {
			return "", fmt.Errorf("内嵌 %s 缺失: %w", exeName(base), err)
		}
	}
	defer src.Close()

	tmp := target + ".tmp"
	if err := writeFile(tmp, src); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, target); err != nil {
		return "", err
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(target, 0o755)
	}
	return target, nil
}

func writeFile(path string, r io.Reader) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, r)
	return err
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func sanitizeVersion(v string) string {
	if v == "" {
		return "dev"
	}
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-':
			return r
		default:
			return '_'
		}
	}, v)
}
