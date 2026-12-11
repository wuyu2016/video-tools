package validate

import (
	"fmt"
	"math"

	"edu.shishuo.tech/video-tools/internal/framedetect"
	"edu.shishuo.tech/video-tools/internal/probe"
)

// SpecConfig mirrors the Java backend's VideoSpecLimitVo (Nacos custom.video.spec).
// JSON tags match the public /checkPublic/videoSpecLimits response.
type SpecConfig struct {
	MinDuration       float64 `json:"minDuration"`
	MaxDuration       float64 `json:"maxDuration"`
	MinShortSide      int     `json:"minShortSide"`
	MinLongSide       int     `json:"minLongSide"`
	MaxShortSide      int     `json:"maxShortSide"`
	MaxLongSide       int     `json:"maxLongSide"`
	MinBitrateKbps    float64 `json:"minBitrateKbps"`
	MinFps            float64 `json:"minFps"`
	MaxFps            float64 `json:"maxFps"`
	LandscapeRequired bool    `json:"landscapeRequired"`
}

// DefaultSpecConfig matches the CommonConstant defaults used by checkVideoSpec.
func DefaultSpecConfig() SpecConfig {
	return SpecConfig{
		MinDuration:       5 * 60,
		MaxDuration:       60 * 60,
		MinShortSide:      720,
		MinLongSide:       1280,
		MaxShortSide:      2160,
		MaxLongSide:       3840,
		MinBitrateKbps:    2000,
		MinFps:            23,
		MaxFps:            62,
		LandscapeRequired: true,
	}
}

// MinAudioSampleRate is the required audio sample rate floor (Hz).
const MinAudioSampleRate = 16000

// CheckSpec runs the built-in duration/resolution/bitrate/fps/sample-rate
// checks. They are always available offline and mirror the Java backend's
// checkVideoSpec.
func CheckSpec(info *probe.MediaInfo, fr *framedetect.FrameReport, cfg SpecConfig) []Result {
	return []Result{
		specDuration(info, cfg),
		specResolution(info, cfg),
		specBitrate(info, cfg),
		specFPS(info, fr, cfg),
		specAudioSampleRate(info),
	}
}

func specResult(id string, ok bool, msg string) Result {
	st := StatusPass
	if !ok {
		st = StatusFail
	}
	return Result{RuleID: id, Type: "spec", Level: "error", Status: st, Message: msg}
}

func specDuration(info *probe.MediaInfo, cfg SpecConfig) Result {
	if info == nil || info.Duration <= 0 {
		return specResult("spec_duration", false, "无法获取视频时长")
	}
	d := info.Duration
	if d < cfg.MinDuration {
		return specResult("spec_duration", false,
			fmt.Sprintf("视频时长 %s，要求 ≥%s，时长过短无法分析", fmtClock(d), fmtClock(cfg.MinDuration)))
	}
	if cfg.MaxDuration > 0 && d > cfg.MaxDuration {
		return specResult("spec_duration", false,
			fmt.Sprintf("视频时长 %s，要求 ≤%s，请剪辑后重新上传", fmtClock(d), fmtClock(cfg.MaxDuration)))
	}
	return specResult("spec_duration", true, "时长 "+fmtClock(d))
}

func specResolution(info *probe.MediaInfo, cfg SpecConfig) Result {
	if info == nil || info.Video == nil {
		return specResult("spec_resolution", false, "无视频流")
	}
	w, h := info.Video.Width, info.Video.Height
	short, long := w, h
	if short > long {
		short, long = long, short
	}
	ok := (!cfg.LandscapeRequired || w > h) &&
		short >= cfg.MinShortSide && long >= cfg.MinLongSide &&
		(cfg.MaxShortSide == 0 || short <= cfg.MaxShortSide) &&
		(cfg.MaxLongSide == 0 || long <= cfg.MaxLongSide)
	msg := fmt.Sprintf("%dx%d（短边 %d、长边 %d）", w, h, short, long)
	if !ok {
		if cfg.LandscapeRequired {
			msg += "，要求横屏（宽 > 高）"
			if cfg.MaxLongSide > 0 && cfg.MaxShortSide > 0 {
				msg += fmt.Sprintf("，分辨率 %dx%d ~ %dx%d",
					cfg.MinLongSide, cfg.MinShortSide, cfg.MaxLongSide, cfg.MaxShortSide)
			} else {
				msg += fmt.Sprintf("，分辨率 ≥%dx%d", cfg.MinLongSide, cfg.MinShortSide)
			}
		} else {
			msg += fmt.Sprintf("，要求短边 %d~%d、长边 %d~%d",
				cfg.MinShortSide, cfg.MaxShortSide, cfg.MinLongSide, cfg.MaxLongSide)
		}
	}
	return specResult("spec_resolution", ok, msg)
}

func specBitrate(info *probe.MediaInfo, cfg SpecConfig) Result {
	if info == nil || info.BitRate <= 0 {
		return specResult("spec_bitrate", false, "无法获取容器码率")
	}
	kbps := float64(info.BitRate) / 1000
	ok := kbps >= cfg.MinBitrateKbps
	msg := fmt.Sprintf("码率 %.0f kb/s", kbps)
	if !ok {
		msg += fmt.Sprintf("，要求 ≥%.0f kb/s", cfg.MinBitrateKbps)
	}
	return specResult("spec_bitrate", ok, msg)
}

func specFPS(info *probe.MediaInfo, fr *framedetect.FrameReport, cfg SpecConfig) Result {
	fps := 0.0
	if fr != nil {
		fps = fr.ComputedFPS
		if fps <= 0 && fr.NbFrames > 0 && fr.Duration > 0 {
			fps = float64(fr.NbFrames) / fr.Duration
		}
	}
	if fps <= 0 {
		return specResult("spec_fps", false, "无法确认帧率（未能获取帧数）")
	}
	ok := fps >= cfg.MinFps && (cfg.MaxFps == 0 || fps <= cfg.MaxFps)
	msg := fmt.Sprintf("帧率 %.2f FPS（帧数÷时长）", fps)
	if !ok {
		msg += fmt.Sprintf("，要求 %.0f~%.0f FPS", cfg.MinFps, cfg.MaxFps)
	}
	return specResult("spec_fps", ok, msg)
}

func specAudioSampleRate(info *probe.MediaInfo) Result {
	const id = "spec_audio_sample_rate"
	if info == nil || len(info.Audios) == 0 {
		return specResult(id, true, "无音频流")
	}
	idx, _ := probe.SelectBestAudio(info.Audios)
	a, ok := probe.FindAudioByIndex(info.Audios, idx)
	if !ok || a.SampleRate <= 0 {
		return specResult(id, false, "无法获取音频采样率")
	}
	msg := "采样率 " + fmtRateHz(a.SampleRate)
	if a.SampleRate < MinAudioSampleRate {
		msg += fmt.Sprintf("，要求 ≥%s", fmtRateHz(MinAudioSampleRate))
		return specResult(id, false, msg)
	}
	return specResult(id, true, msg)
}

func fmtRateHz(hz int) string {
	if hz%1000 == 0 {
		return fmt.Sprintf("%d kHz", hz/1000)
	}
	return fmt.Sprintf("%.1f kHz", float64(hz)/1000)
}

func fmtClock(sec float64) string {
	t := int(math.Round(sec))
	if t < 60 {
		return fmt.Sprintf("%d秒", t)
	}
	if t%60 == 0 {
		return fmt.Sprintf("%d分钟", t/60)
	}
	return fmt.Sprintf("%d分%02d秒", t/60, t%60)
}
