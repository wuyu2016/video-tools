package probe

import (
	"encoding/json"
	"testing"
)

const sampleIPhoneHDR = `{
  "format": {"format_name": "mov,mp4,m4a,3gp,3g2,mj2", "duration": "100.100000", "bit_rate": "12000000", "size": "150000000"},
  "streams": [
    {
      "index": 0, "codec_name": "hevc", "codec_tag_string": "hvc1", "codec_type": "video",
      "profile": "Main 10", "width": 3840, "height": 2160, "pix_fmt": "yuv420p10le",
      "bits_per_raw_sample": "10", "color_transfer": "smpte2084", "color_primaries": "bt2020",
      "r_frame_rate": "30000/1001", "avg_frame_rate": "30000/1001", "nb_frames": "3000",
      "duration": "100.100000",
      "side_data_list": [{"side_data_type": "Display Matrix", "rotation": -90}]
    },
    {
      "index": 1, "codec_name": "eac3", "codec_type": "audio", "channels": 6,
      "channel_layout": "5.1", "bit_rate": "384000", "sample_rate": "48000",
      "disposition": {"default": 1}
    },
    {
      "index": 2, "codec_name": "aac", "codec_type": "audio", "channels": 2,
      "channel_layout": "stereo", "bit_rate": "128000", "sample_rate": "44100",
      "disposition": {"default": 0}
    }
  ]
}`

func TestBuildParsesHDRAndStreams(t *testing.T) {
	var raw ffprobeOut
	if err := json.Unmarshal([]byte(sampleIPhoneHDR), &raw); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	info := build(&raw, "iphone.mov")
	if info.Video == nil {
		t.Fatal("no video stream")
	}
	if !info.Video.IsHDR {
		t.Error("expected HDR video")
	}
	if info.Video.BitDepth != 10 {
		t.Errorf("bit depth = %d, want 10", info.Video.BitDepth)
	}
	if info.Video.Rotation != -90 {
		t.Errorf("rotation = %d, want -90", info.Video.Rotation)
	}
	if got := info.Video.FPS; got < 29.9 || got > 30.0 {
		t.Errorf("fps = %v, want ~29.97", got)
	}
	if info.Video.IsVFR {
		t.Error("did not expect VFR")
	}
	if len(info.Audios) != 2 {
		t.Fatalf("audios = %d, want 2", len(info.Audios))
	}
}

func TestSelectBestAudioPrefersStereoAAC(t *testing.T) {
	var raw ffprobeOut
	_ = json.Unmarshal([]byte(sampleIPhoneHDR), &raw)
	info := build(&raw, "iphone.mov")

	idx, ok := SelectBestAudio(info.Audios)
	if !ok {
		t.Fatal("expected an audio track")
	}
	if idx != 2 {
		t.Errorf("selected index = %d, want 2 (stereo aac)", idx)
	}
	a, _ := FindAudioByIndex(info.Audios, idx)
	if !IsCopySafeAudio(a) {
		t.Error("stereo aac should be copy-safe")
	}
}

func TestSelectBestAudioEmpty(t *testing.T) {
	if _, ok := SelectBestAudio(nil); ok {
		t.Error("expected no audio")
	}
}

func TestParseRate(t *testing.T) {
	cases := map[string]float64{
		"30000/1001": 29.97002997,
		"25":         25,
		"0/0":        0,
		"":           0,
	}
	for in, want := range cases {
		got := parseRate(in)
		if diff := got - want; diff > 0.001 || diff < -0.001 {
			t.Errorf("parseRate(%q) = %v, want %v", in, got, want)
		}
	}
}
