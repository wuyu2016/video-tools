package validate

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Source indicates where a ruleset came from.
type Source string

const (
	SourceRemote Source = "remote"
	SourceCache  Source = "cache"
)

// Fetched is a ruleset plus its provenance.
type Fetched struct {
	Ruleset   *Ruleset
	Source    Source
	FetchedAt time.Time
}

// Remote fetches validation rules from the open API and caches them on disk so
// offline runs can still validate against the last known ruleset.
type Remote struct {
	BaseURL string
	Scene   string
	Client  *http.Client
}

// NewRemote builds a Remote. An empty BaseURL means "cache only".
func NewRemote(baseURL, scene string) *Remote {
	return &Remote{
		BaseURL: baseURL,
		Scene:   scene,
		Client:  &http.Client{Timeout: 10 * time.Second},
	}
}

type cacheEnvelope struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Ruleset   Ruleset   `json:"ruleset"`
}

func cachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "video-tools", "rules.json"), nil
}

// Fetch tries the network first, then falls back to the local cache.
func (r *Remote) Fetch(ctx context.Context) (*Fetched, error) {
	if r.BaseURL != "" {
		endpoint := strings.TrimRight(r.BaseURL, "/") + "/open/v1/video/validation-rules?scene=" + url.QueryEscape(r.Scene)
		if req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil); err == nil {
			if resp, e := r.Client.Do(req); e == nil {
				defer resp.Body.Close()
				if resp.StatusCode == http.StatusOK {
					var rs Ruleset
					if decErr := json.NewDecoder(resp.Body).Decode(&rs); decErr == nil && len(rs.Rules) > 0 {
						now := time.Now()
						_ = r.save(cacheEnvelope{FetchedAt: now, Ruleset: rs})
						return &Fetched{Ruleset: &rs, Source: SourceRemote, FetchedAt: now}, nil
					}
				}
			}
		}
	}
	return r.Load()
}

// Load reads the cached ruleset from disk.
func (r *Remote) Load() (*Fetched, error) {
	p, err := cachePath()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("无网络且无本地校验规则缓存")
		}
		return nil, err
	}
	var env cacheEnvelope
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, fmt.Errorf("校验规则缓存损坏: %w", err)
	}
	if len(env.Ruleset.Rules) == 0 {
		return nil, fmt.Errorf("校验规则缓存为空")
	}
	return &Fetched{Ruleset: &env.Ruleset, Source: SourceCache, FetchedAt: env.FetchedAt}, nil
}

func (r *Remote) save(env cacheEnvelope) error {
	p, err := cachePath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// SaveRuleset caches a ruleset locally (used by the "load sample rules" path).
func (r *Remote) SaveRuleset(rs *Ruleset) error {
	return r.save(cacheEnvelope{FetchedAt: time.Now(), Ruleset: *rs})
}

// CachedInfo reports cached ruleset metadata without failing when absent.
func (r *Remote) CachedInfo() (version int, fetchedAt time.Time, ok bool) {
	f, err := r.Load()
	if err != nil {
		return 0, time.Time{}, false
	}
	return f.Ruleset.Version, f.FetchedAt, true
}
