// Package validate provides the optional, network-backed pre-flight validation.
// It is fully independent from the transcode pipeline: it only reads probe data.
package validate

// Ruleset is the declarative rule collection served by the open API.
type Ruleset struct {
	Version     int    `json:"version"`
	PublishedAt string `json:"publishedAt"`
	Scene       string `json:"scene"`
	Rules       []Rule `json:"rules"`
}

// Rule is a single declarative check. Fields are interpreted per Type.
type Rule struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Level   string `json:"level"` // error | warn
	Message string `json:"message"`
	Stream  string `json:"stream"` // video | audio

	MinSec float64 `json:"minSec"`
	MaxSec float64 `json:"maxSec"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`

	Width  int `json:"width"`
	Height int `json:"height"`

	Allowed []string `json:"allowed"`

	MinTracks int `json:"minTracks"`
	MaxTracks int `json:"maxTracks"`
}

// DefaultRuleset is a sample "classroom analysis" ruleset used until the real
// open API is available (and for tests). It is NOT used automatically offline;
// the user must explicitly load it.
func DefaultRuleset() *Ruleset {
	return &Ruleset{
		Version:     1,
		PublishedAt: "2026-12-02T00:00:00Z",
		Scene:       "classroom",
		Rules: []Rule{
			{ID: "duration", Type: "duration_range", Level: "error", MinSec: 60, MaxSec: 7200, Message: "时长需在 1 分钟到 2 小时之间"},
			{ID: "res", Type: "resolution_min", Level: "error", Width: 1280, Height: 720, Message: "分辨率不低于 1280x720"},
			{ID: "vcodec", Type: "codec_in", Level: "error", Stream: "video", Allowed: []string{"h264"}, Message: "视频编码需为 H.264"},
			{ID: "acount", Type: "audio_track_count", Level: "error", MinTracks: 1, MaxTracks: 1, Message: "仅允许一条音轨"},
			{ID: "achan", Type: "audio_channels_max", Level: "warn", Max: 2, Message: "建议音频为立体声"},
			{ID: "fps", Type: "fps_range", Level: "warn", Min: 15, Max: 60, Message: "帧率建议 15-60"},
			{ID: "vfr", Type: "not_vfr", Level: "info", Message: "可变帧率仅作描述"},
		},
	}
}
