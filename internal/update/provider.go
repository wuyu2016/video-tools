package update

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path"
	"strings"
)

// ---- manifest provider (师说 自建清单) ----

type manifestAsset struct {
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type manifest struct {
	Version string                   `json:"version"`
	Notes   string                   `json:"notes"`
	Assets  map[string]manifestAsset `json:"assets"`
}

type manifestProvider struct {
	url          string
	client       *http.Client
	goos, goarch string
}

func (p *manifestProvider) Latest(ctx context.Context) (*Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("更新清单请求失败: HTTP %d", resp.StatusCode)
	}
	var m manifest
	if err := json.NewDecoder(resp.Body).Decode(&m); err != nil {
		return nil, fmt.Errorf("解析更新清单失败: %w", err)
	}
	key := p.goos + "-" + p.goarch
	asset, ok := m.Assets[key]
	if !ok {
		return nil, fmt.Errorf("更新清单缺少平台资源: %s", key)
	}
	if asset.URL == "" {
		return nil, fmt.Errorf("更新清单 %s 缺少下载地址", key)
	}
	return &Release{
		Version:   m.Version,
		Notes:     m.Notes,
		URL:       asset.URL,
		SHA256:    asset.SHA256,
		Size:      asset.Size,
		AssetName: path.Base(asset.URL),
	}, nil
}

// ---- github provider ----

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type ghRelease struct {
	TagName string    `json:"tag_name"`
	Body    string    `json:"body"`
	Assets  []ghAsset `json:"assets"`
}

type githubProvider struct {
	repo         string
	client       *http.Client
	goos, goarch string
}

func (p *githubProvider) Latest(ctx context.Context) (*Release, error) {
	url := "https://api.github.com/repos/" + p.repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "video-tools-updater")
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub 请求失败: HTTP %d", resp.StatusCode)
	}
	var gr ghRelease
	if err := json.NewDecoder(resp.Body).Decode(&gr); err != nil {
		return nil, fmt.Errorf("解析 GitHub 发布失败: %w", err)
	}
	asset := p.pickAsset(gr.Assets)
	if asset == nil {
		return nil, fmt.Errorf("未找到匹配 %s-%s 的发布资源", p.goos, p.goarch)
	}
	sha := p.findChecksum(ctx, gr.Assets, asset.Name)
	return &Release{
		Version:   gr.TagName,
		Notes:     gr.Body,
		URL:       asset.BrowserDownloadURL,
		SHA256:    sha,
		Size:      asset.Size,
		AssetName: asset.Name,
	}, nil
}

func (p *githubProvider) pickAsset(assets []ghAsset) *ghAsset {
	var best *ghAsset
	for i := range assets {
		a := &assets[i]
		name := strings.ToLower(a.Name)
		if isChecksumName(name) {
			continue
		}
		if !matchOS(name, p.goos) || !matchArch(name, p.goarch) {
			continue
		}
		if best == nil || a.Size > best.Size {
			best = a
		}
	}
	return best
}

func (p *githubProvider) findChecksum(ctx context.Context, assets []ghAsset, assetName string) string {
	for _, a := range assets {
		name := strings.ToLower(a.Name)
		if !isChecksumName(name) {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.BrowserDownloadURL, nil)
		if err != nil {
			return ""
		}
		resp, err := p.client.Do(req)
		if err != nil {
			return ""
		}
		hash := scanChecksums(resp.Body, assetName)
		resp.Body.Close()
		if hash != "" {
			return hash
		}
	}
	return ""
}

func scanChecksums(body interface{ Read([]byte) (int, error) }, assetName string) string {
	sc := bufio.NewScanner(body)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) >= 2 && fields[1] == assetName {
			return fields[0]
		}
	}
	return ""
}

func isChecksumName(name string) bool {
	return strings.Contains(name, "checksum") || strings.HasSuffix(name, ".sha256") || strings.HasSuffix(name, ".sha256sum")
}

func matchOS(name, goos string) bool {
	switch goos {
	case "windows":
		return strings.Contains(name, "windows") || strings.Contains(name, "win")
	case "darwin":
		return strings.Contains(name, "darwin") || strings.Contains(name, "macos") || strings.Contains(name, "osx") || strings.Contains(name, "mac")
	case "linux":
		return strings.Contains(name, "linux")
	}
	return strings.Contains(name, goos)
}

func matchArch(name, goarch string) bool {
	switch goarch {
	case "amd64":
		return strings.Contains(name, "amd64") || strings.Contains(name, "x86_64") || strings.Contains(name, "x64")
	case "arm64":
		return strings.Contains(name, "arm64") || strings.Contains(name, "aarch64")
	case "386":
		return strings.Contains(name, "386") || strings.Contains(name, "i386") || strings.Contains(name, "x86")
	}
	return strings.Contains(name, goarch)
}
