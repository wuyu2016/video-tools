package validate

import (
	"encoding/json"
	"strings"
	"testing"

	"edu.shishuo.tech/video-tools/internal/framedetect"
	"edu.shishuo.tech/video-tools/internal/probe"
)

func specInfo(w, h int, dur float64, bitrate, frames int64) *probe.MediaInfo {
	return &probe.MediaInfo{
		Duration: dur,
		BitRate:  bitrate,
		Video:    &probe.VideoStream{Width: w, Height: h, Codec: "h264", NbFrames: frames},
	}
}

func resultByID(rs []Result, id string) *Result {
	for i := range rs {
		if rs[i].RuleID == id {
			return &rs[i]
		}
	}
	return nil
}

func TestCheckSpecPass(t *testing.T) {
	cfg := DefaultSpecConfig()
	info := specInfo(1920, 1080, 1800, 4_000_000, 45000)
	fr := &framedetect.FrameReport{NbFrames: 45000, Duration: 1800, ComputedFPS: 25}
	for _, r := range CheckSpec(info, fr, cfg) {
		if r.Status != StatusPass {
			t.Errorf("%s should pass: %s", r.RuleID, r.Message)
		}
	}
}

func TestCheckSpecPortraitFails(t *testing.T) {
	cfg := DefaultSpecConfig()
	info := specInfo(1080, 1920, 1800, 3_000_000, 45000)
	fr := &framedetect.FrameReport{NbFrames: 45000, Duration: 1800, ComputedFPS: 25}
	r := resultByID(CheckSpec(info, fr, cfg), "spec_resolution")
	if r == nil || r.Status != StatusFail {
		t.Fatalf("portrait 1080x1920 should fail the landscape rule: %+v", r)
	}
	if !strings.Contains(r.Message, "横屏") {
		t.Errorf("message should ask for landscape: %q", r.Message)
	}
}

func TestResolutionMessageUsesLandscapeRule(t *testing.T) {
	cfg := DefaultSpecConfig()
	fr := &framedetect.FrameReport{NbFrames: 45000, Duration: 1800, ComputedFPS: 25}
	r := resultByID(CheckSpec(specInfo(960, 544, 1800, 5_000_000, 45000), fr, cfg), "spec_resolution")
	if r == nil || r.Status != StatusFail {
		t.Fatalf("960x544 should fail: %+v", r)
	}
	if strings.Contains(r.Message, "横竖屏") {
		t.Errorf("message must not mention 横竖屏: %q", r.Message)
	}
	if !strings.Contains(r.Message, "要求横屏（宽 > 高）") || !strings.Contains(r.Message, "1280x720 ~ 3840x2160") {
		t.Errorf("message should state the landscape rule: %q", r.Message)
	}
}

func TestSpecConfigMatchesPublicAPIFields(t *testing.T) {
	payload := `{"minDuration":300,"maxDuration":3600,"minShortSide":720,"minLongSide":1280,` +
		`"maxShortSide":2160,"maxLongSide":3840,"minBitrateKbps":2000,"minFps":23,"maxFps":62,` +
		`"landscapeRequired":true}`
	var cfg SpecConfig
	if err := json.Unmarshal([]byte(payload), &cfg); err != nil {
		t.Fatalf("unmarshal public limits: %v", err)
	}
	if cfg != DefaultSpecConfig() {
		t.Errorf("public payload not mapped to defaults: %+v", cfg)
	}
}

func TestLandscapeOptionalAcceptsPortrait(t *testing.T) {
	cfg := DefaultSpecConfig()
	cfg.LandscapeRequired = false
	fr := &framedetect.FrameReport{NbFrames: 45000, Duration: 1800, ComputedFPS: 25}
	r := resultByID(CheckSpec(specInfo(1080, 1920, 1800, 3_000_000, 45000), fr, cfg), "spec_resolution")
	if r == nil || r.Status != StatusPass {
		t.Fatalf("portrait should pass when landscape is optional: %+v", r)
	}
}

func TestAudioSampleRateCheck(t *testing.T) {
	cfg := DefaultSpecConfig()
	fr := &framedetect.FrameReport{NbFrames: 45000, Duration: 1800, ComputedFPS: 25}

	ok := specInfo(1920, 1080, 1800, 4_000_000, 45000)
	ok.Audios = []probe.AudioStream{{Index: 1, Codec: "aac", Channels: 2, SampleRate: 44100}}
	if r := resultByID(CheckSpec(ok, fr, cfg), "spec_audio_sample_rate"); r == nil || r.Status != StatusPass {
		t.Fatalf("44.1 kHz should pass: %+v", r)
	}

	low := specInfo(1920, 1080, 1800, 4_000_000, 45000)
	low.Audios = []probe.AudioStream{{Index: 1, Codec: "aac", Channels: 2, SampleRate: 8000}}
	r := resultByID(CheckSpec(low, fr, cfg), "spec_audio_sample_rate")
	if r == nil || r.Status != StatusFail {
		t.Fatalf("8 kHz should fail: %+v", r)
	}
	if !strings.Contains(r.Message, "16 kHz") {
		t.Errorf("message should require 16 kHz: %q", r.Message)
	}
}

func TestCheckSpecFailures(t *testing.T) {
	cfg := DefaultSpecConfig()
	fr25 := &framedetect.FrameReport{NbFrames: 45000, Duration: 1800, ComputedFPS: 25}

	cases := []struct {
		name  string
		info  *probe.MediaInfo
		fr    *framedetect.FrameReport
		rules []string
		want  []string
	}{
		{"too short", specInfo(1280, 720, 100, 5_000_000, 2500), &framedetect.FrameReport{NbFrames: 2500, Duration: 100, ComputedFPS: 25}, []string{"spec_duration"}, []string{"时长过短"}},
		{"too long", specInfo(1280, 720, 4000, 5_000_000, 100000), &framedetect.FrameReport{NbFrames: 100000, Duration: 4000, ComputedFPS: 25}, []string{"spec_duration"}, []string{"≤", "剪辑"}},
		{"low resolution", specInfo(640, 360, 1800, 5_000_000, 45000), fr25, []string{"spec_resolution"}, []string{"1280x720 ~ 3840x2160"}},
		{"low bitrate", specInfo(1280, 720, 1800, 1_000_000, 45000), fr25, []string{"spec_bitrate"}, []string{"≥2000"}},
		{"low fps", specInfo(1280, 720, 2000, 5_000_000, 32000), &framedetect.FrameReport{NbFrames: 32000, Duration: 2000, ComputedFPS: 16}, []string{"spec_fps"}, []string{"16.00"}},
		{"unknown fps", specInfo(1280, 720, 1800, 5_000_000, 0), &framedetect.FrameReport{}, []string{"spec_fps"}, []string{"无法确认"}},
	}
	for _, c := range cases {
		res := CheckSpec(c.info, c.fr, cfg)
		for i, id := range c.rules {
			r := resultByID(res, id)
			if r == nil {
				t.Fatalf("%s: missing %s", c.name, id)
			}
			if r.Status != StatusFail {
				t.Errorf("%s: %s status = %s, want fail", c.name, id, r.Status)
			}
			if !strings.Contains(r.Message, c.want[i]) {
				t.Errorf("%s: %s message %q missing %q", c.name, id, r.Message, c.want[i])
			}
		}
	}
}
