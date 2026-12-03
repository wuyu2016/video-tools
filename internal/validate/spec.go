package validate

import (
	"fmt"
	"math"

	"edu.shishuo.tech/video-tools/internal/framedetect"
	"edu.shishuo.tech/video-tools/internal/probe"
)

// SpecConfig mirrors the Java backend's VideoSpecProperties (Nacos custom.video.spec).
type SpecConfig struct {
	MinDurationSec float64
	MaxDurationSec float64
	MinShortSide   int
	MinLongSide    int
	MaxShortSide   int
	MaxLongSide    int
	MinBitrateKbps float64
	MinFPS         float64
	MaxFPS         float64
}

// DefaultSpecConfig matches the CommonConstant defaults used by checkVideoSpec.
func DefaultSpecConfig() SpecConfig {
	return SpecConfig{
		MinDurationSec: 5 * 60,
		MaxDurationSec: 60 * 60,
		MinShortSide:   720,
		MinLongSide:    1280,
		MaxShortSide:   2160,
		MaxLongSide:    3840,
		MinBitrateKbps: 2000,
		MinFPS:         23,
		MaxFPS:         62,
	}
}

// CheckSpec runs the built-in duration/resolution/bitrate/fps checks. They are
// always available offline and mirror the Java backend's checkVideoSpec.
func CheckSpec(info *probe.MediaInfo, fr *framedetect.FrameReport, cfg SpecConfig) []Result {
	return []Result{
		specDuration(info, cfg),
		specResolution(info, cfg),
		specBitrate(info, cfg),
		specFPS(info, fr, cfg),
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
	if d < cfg.MinDurationSec {
		return specResult("spec_duration", false,
			fmt.Sprintf("视频时长 %s，要求 ≥%s，时长过短无法分析", fmtClock(d), fmtClock(cfg.MinDurationSec)))
	}
	if cfg.MaxDurationSec > 0 && d > cfg.MaxDurationSec {
		return specResult("spec_duration", false,
			fmt.Sprintf("视频时长 %s，要求 ≤%s，请剪辑后重新上传", fmtClock(d), fmtClock(cfg.MaxDurationSec)))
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
	ok := w > h &&
		short >= cfg.MinShortSide && long >= cfg.MinLongSide &&
		(cfg.MaxShortSide == 0 || short <= cfg.MaxShortSide) &&
		(cfg.MaxLongSide == 0 || long <= cfg.MaxLongSide)
	msg := fmt.Sprintf("%dx%d（短边 %d、长边 %d）", w, h, short, long)
	if !ok {
		msg += "，要求横屏（宽 > 高）"
		if cfg.MaxLongSide > 0 && cfg.MaxShortSide > 0 {
			msg += fmt.Sprintf("，分辨率 %dx%d ~ %dx%d",
				cfg.MinLongSide, cfg.MinShortSide, cfg.MaxLongSide, cfg.MaxShortSide)
		} else {
			msg += fmt.Sprintf("，分辨率 ≥%dx%d", cfg.MinLongSide, cfg.MinShortSide)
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
	ok := fps >= cfg.MinFPS && (cfg.MaxFPS == 0 || fps <= cfg.MaxFPS)
	msg := fmt.Sprintf("帧率 %.2f FPS（帧数÷时长）", fps)
	if !ok {
		msg += fmt.Sprintf("，要求 %.0f~%.0f FPS", cfg.MinFPS, cfg.MaxFPS)
	}
	return specResult("spec_fps", ok, msg)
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
