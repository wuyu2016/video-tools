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
func Resolve(version string) (Binaries, error) {
	if embeddedBinFS != nil {
		if b, err := extractEmbedded(version); err == nil && b.Valid() {
			return b, nil
		}
	}
	if b, ok := sidecar(); ok {
		return b, nil
	}
	return fromPath()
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
		return Binaries{}, errors.New("未找到 ffmpeg/ffprobe：请放到程序旁的 bin/ 目录、用 embedff 构建，或安装到 PATH")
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
