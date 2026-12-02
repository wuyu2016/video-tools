package validate

import (
	"fmt"
	"time"

	"edu.shishuo.tech/video-tools/internal/framedetect"
	"edu.shishuo.tech/video-tools/internal/probe"
)

// Status is the outcome of a single rule check.
type Status string

const (
	StatusPass Status = "pass"
	StatusFail Status = "fail"
	StatusWarn Status = "warn"
	StatusInfo Status = "info"
	StatusSkip Status = "skip"
)

// Result is one rule's outcome.
type Result struct {
	RuleID  string `json:"ruleId"`
	Type    string `json:"type"`
	Level   string `json:"level"`
	Status  Status `json:"status"`
	Message string `json:"message"`
}

// Report is the validation result for one file.
type Report struct {
	Path       string    `json:"path"`
	Version    int       `json:"version"`
	Note       string    `json:"note,omitempty"`
	Passed     bool      `json:"passed"`
	ErrorCount int       `json:"errorCount"`
	WarnCount  int       `json:"warnCount"`
	Results    []Result  `json:"results"`
	FetchedAt  time.Time `json:"fetchedAt"`
}

// NewReport assembles a report from pre-built results and recomputes counts.
func NewReport(path string, version int, fetchedAt time.Time, results []Result) *Report {
	rep := &Report{Path: path, Version: version, FetchedAt: fetchedAt, Results: results}
	for _, r := range results {
		switch r.Status {
		case StatusFail:
			rep.ErrorCount++
		case StatusWarn:
			rep.WarnCount++
		}
	}
	rep.Passed = rep.ErrorCount == 0
	return rep
}

// Evaluate checks a probed file against the ruleset. fr may be nil.
func Evaluate(info *probe.MediaInfo, fr *framedetect.FrameReport, rs *Ruleset) *Report {
	rep := &Report{Version: rs.Version}
	if info != nil {
		rep.Path = info.Path
	}
	for _, rule := range rs.Rules {
		ok, detail, skip := checkRule(info, fr, rule)
		res := Result{RuleID: rule.ID, Type: rule.Type, Level: rule.Level}
		switch {
		case skip:
			res.Status = StatusSkip
			res.Message = detail
		case ok:
			res.Status = StatusPass
			res.Message = detail
		default:
			// VFR is informational only: describe it without affecting the verdict.
			if rule.Type == "not_vfr" {
				res.Status = StatusInfo
				res.Message = detail + "（仅描述，不计入校验）"
				break
			}
			msg := detail
			if rule.Message != "" {
				msg = rule.Message + "(" + detail + ")"
			}
			if rule.Level == "warn" {
				res.Status = StatusWarn
				rep.WarnCount++
			} else {
				res.Status = StatusFail
				rep.ErrorCount++
			}
			res.Message = msg
		}
		rep.Results = append(rep.Results, res)
	}
	rep.Passed = rep.ErrorCount == 0
	return rep
}

func checkRule(info *probe.MediaInfo, fr *framedetect.FrameReport, r Rule) (ok bool, detail string, skip bool) {
	if info == nil {
		return false, "无媒体信息", true
	}
	switch r.Type {
	case "duration_range":
		return inRange(info.Duration, r.MinSec, r.MaxSec), fmt.Sprintf("当前 %.1fs,要求 [%.0f, %.0f]", info.Duration, r.MinSec, r.MaxSec), false

	case "resolution_min":
		if info.Video == nil {
			return false, "无视频流", false
		}
		ok = info.Video.Width >= r.Width && info.Video.Height >= r.Height
		return ok, fmt.Sprintf("当前 %dx%d,要求 ≥%dx%d", info.Video.Width, info.Video.Height, r.Width, r.Height), false

	case "resolution_max":
		if info.Video == nil {
			return false, "无视频流", false
		}
		ok = (r.Width == 0 || info.Video.Width <= r.Width) && (r.Height == 0 || info.Video.Height <= r.Height)
		return ok, fmt.Sprintf("当前 %dx%d,要求 ≤%dx%d", info.Video.Width, info.Video.Height, r.Width, r.Height), false

	case "codec_in":
		switch r.Stream {
		case "video":
			if info.Video == nil {
				return false, "无视频流", false
			}
			return contains(r.Allowed, info.Video.Codec), "视频编码 " + info.Video.Codec, false
		case "audio":
			idx, has := probe.SelectBestAudio(info.Audios)
			if !has {
				return false, "无音频流", false
			}
			a, _ := probe.FindAudioByIndex(info.Audios, idx)
			return contains(r.Allowed, a.Codec), "音频编码 " + a.Codec, false
		}
		return false, "未知 stream 类型", true

	case "audio_track_count":
		n := len(info.Audios)
		ok = (r.MinTracks == 0 || n >= r.MinTracks) && (r.MaxTracks == 0 || n <= r.MaxTracks)
		return ok, fmt.Sprintf("当前 %d 条音轨", n), false

	case "audio_channels_max":
		idx, has := probe.SelectBestAudio(info.Audios)
		if !has {
			return false, "无音频流", false
		}
		a, _ := probe.FindAudioByIndex(info.Audios, idx)
		return float64(a.Channels) <= r.Max, fmt.Sprintf("当前 %d 声道", a.Channels), false

	case "fps_range":
		if fr == nil || fr.FPS == 0 {
			return false, "无帧率信息", true
		}
		return inRange(fr.FPS, r.Min, r.Max), fmt.Sprintf("当前 %.2f fps,要求 [%.0f, %.0f]", fr.FPS, r.Min, r.Max), false

	case "not_vfr":
		if fr == nil {
			return false, "无帧率信息", true
		}
		if fr.IsVFR {
			return false, "检测到可变帧率(VFR)", false
		}
		return true, "恒定帧率", false
	}
	return false, "未知规则类型: " + r.Type, true
}

func inRange(v, min, max float64) bool {
	if v < min {
		return false
	}
	if max > 0 && v > max {
		return false
	}
	return true
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
