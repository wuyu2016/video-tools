package validate

import (
	"testing"

	"edu.shishuo.tech/video-tools/internal/framedetect"
	"edu.shishuo.tech/video-tools/internal/probe"
)

func goodInfo() *probe.MediaInfo {
	return &probe.MediaInfo{
		Path:     "ok.mp4",
		Duration: 120,
		Video:    &probe.VideoStream{Index: 0, Codec: "h264", Width: 1920, Height: 1080},
		Audios:   []probe.AudioStream{{Index: 1, Codec: "aac", Channels: 2}},
	}
}

func TestEvaluatePassesGoodVideo(t *testing.T) {
	fr := &framedetect.FrameReport{FPS: 30, IsVFR: false}
	rep := Evaluate(goodInfo(), fr, DefaultRuleset())
	if !rep.Passed {
		t.Fatalf("expected pass, got errors=%d warns=%d results=%+v", rep.ErrorCount, rep.WarnCount, rep.Results)
	}
	if rep.ErrorCount != 0 {
		t.Errorf("error count = %d, want 0", rep.ErrorCount)
	}
}

func TestEvaluateFailsHEVC(t *testing.T) {
	info := goodInfo()
	info.Video.Codec = "hevc"
	rep := Evaluate(info, &framedetect.FrameReport{FPS: 30}, DefaultRuleset())
	if rep.Passed {
		t.Error("expected HEVC to fail the h264 rule")
	}
	if rep.ErrorCount == 0 {
		t.Error("expected at least one error")
	}
}

func TestEvaluateFailsTwoAudioTracks(t *testing.T) {
	info := goodInfo()
	info.Audios = append(info.Audios, probe.AudioStream{Index: 2, Codec: "aac", Channels: 2})
	rep := Evaluate(info, &framedetect.FrameReport{FPS: 30}, DefaultRuleset())
	var found bool
	for _, r := range rep.Results {
		if r.Type == "audio_track_count" && r.Status == StatusFail {
			found = true
		}
	}
	if !found {
		t.Error("expected audio_track_count to fail with two tracks")
	}
}

func TestUnknownRuleIsSkipped(t *testing.T) {
	rs := &Ruleset{Version: 9, Rules: []Rule{{ID: "x", Type: "future_thing", Level: "error"}}}
	rep := Evaluate(goodInfo(), nil, rs)
	if rep.Results[0].Status != StatusSkip {
		t.Errorf("status = %s, want skip", rep.Results[0].Status)
	}
	if !rep.Passed {
		t.Error("unknown rules must not fail the report")
	}
}

func TestVFRIsInformational(t *testing.T) {
	rep := Evaluate(goodInfo(), &framedetect.FrameReport{FPS: 30, IsVFR: true}, DefaultRuleset())
	if rep.ErrorCount != 0 || rep.WarnCount != 0 {
		t.Errorf("VFR must not affect counts: errors=%d warns=%d", rep.ErrorCount, rep.WarnCount)
	}
	if !rep.Passed {
		t.Error("VFR must not fail the report")
	}
	var status Status
	for _, r := range rep.Results {
		if r.Type == "not_vfr" {
			status = r.Status
		}
	}
	if status != StatusInfo {
		t.Errorf("not_vfr status = %s, want info", status)
	}
}
