// Package probe parses ffprobe output into typed media info and implements the
// "pick the most normal audio track" policy.
package probe

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"edu.shishuo.tech/video-tools/internal/proc"
)

// MediaInfo is the normalized result of probing a media file.
type MediaInfo struct {
	Path     string        `json:"path"`
	Format   string        `json:"format"`
	Duration float64       `json:"duration"`
	BitRate  int64         `json:"bitRate"`
	Size     int64         `json:"size"`
	Video    *VideoStream  `json:"video,omitempty"`
	Audios   []AudioStream `json:"audios"`
}

// VideoStream describes the primary video stream.
type VideoStream struct {
	Index          int     `json:"index"`
	Codec          string  `json:"codec"`
	Profile        string  `json:"profile"`
	CodecTag       string  `json:"codecTag"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	PixFmt         string  `json:"pixFmt"`
	BitDepth       int     `json:"bitDepth"`
	ColorTransfer  string  `json:"colorTransfer"`
	ColorPrimaries string  `json:"colorPrimaries"`
	IsHDR          bool    `json:"isHdr"`
	IsDolbyVision  bool    `json:"isDolbyVision"`
	FPS            float64 `json:"fps"`
	RFrameRate     string  `json:"rFrameRate"`
	AvgFrameRate   string  `json:"avgFrameRate"`
	IsVFR          bool    `json:"isVfr"`
	NbFrames       int64   `json:"nbFrames"`
	Rotation       int     `json:"rotation"`
	Duration       float64 `json:"duration"`
}

// AudioStream describes one audio stream.
type AudioStream struct {
	Index         int    `json:"index"`
	Codec         string `json:"codec"`
	Profile       string `json:"profile"`
	Channels      int    `json:"channels"`
	ChannelLayout string `json:"channelLayout"`
	BitRate       int64  `json:"bitRate"`
	SampleRate    int    `json:"sampleRate"`
	Default       bool   `json:"default"`
	Language      string `json:"language"`
	Title         string `json:"title"`
}

type ffStream struct {
	Index          int               `json:"index"`
	CodecName      string            `json:"codec_name"`
	CodecTagString string            `json:"codec_tag_string"`
	CodecType      string            `json:"codec_type"`
	Profile        string            `json:"profile"`
	Width          int               `json:"width"`
	Height         int               `json:"height"`
	PixFmt         string            `json:"pix_fmt"`
	BitsPerRaw     string            `json:"bits_per_raw_sample"`
	ColorTransfer  string            `json:"color_transfer"`
	ColorPrimaries string            `json:"color_primaries"`
	RFrameRate     string            `json:"r_frame_rate"`
	AvgFrameRate   string            `json:"avg_frame_rate"`
	NbFrames       string            `json:"nb_frames"`
	Duration       string            `json:"duration"`
	Channels       int               `json:"channels"`
	ChannelLayout  string            `json:"channel_layout"`
	SampleRate     string            `json:"sample_rate"`
	BitRate        string            `json:"bit_rate"`
	Tags           map[string]string `json:"tags"`
	Disposition    struct {
		Default int `json:"default"`
	} `json:"disposition"`
	SideDataList []struct {
		SideDataType string  `json:"side_data_type"`
		Rotation     float64 `json:"rotation"`
	} `json:"side_data_list"`
}

type ffprobeOut struct {
	Format struct {
		FormatName string `json:"format_name"`
		Duration   string `json:"duration"`
		BitRate    string `json:"bit_rate"`
		Size       string `json:"size"`
	} `json:"format"`
	Streams []ffStream `json:"streams"`
}

// Probe runs ffprobe and returns normalized media info.
func Probe(ffprobe, path string) (*MediaInfo, error) {
	cmd := exec.Command(ffprobe,
		"-v", "error",
		"-print_format", "json",
		"-show_format", "-show_streams",
		path,
	)
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("ffprobe 失败: %s", strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, err
	}
	var raw ffprobeOut
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, fmt.Errorf("解析 ffprobe 输出失败: %w", err)
	}
	return build(&raw, path), nil
}

func build(raw *ffprobeOut, path string) *MediaInfo {
	info := &MediaInfo{
		Path:     path,
		Format:   raw.Format.FormatName,
		Duration: parseFloat(raw.Format.Duration),
		BitRate:  parseInt(raw.Format.BitRate),
		Size:     parseInt(raw.Format.Size),
	}
	for i := range raw.Streams {
		s := &raw.Streams[i]
		switch s.CodecType {
		case "video":
			if info.Video == nil {
				info.Video = videoFrom(s)
			}
		case "audio":
			info.Audios = append(info.Audios, audioFrom(s))
		}
	}
	return info
}

func videoFrom(s *ffStream) *VideoStream {
	v := &VideoStream{
		Index:          s.Index,
		Codec:          s.CodecName,
		Profile:        s.Profile,
		CodecTag:       s.CodecTagString,
		Width:          s.Width,
		Height:         s.Height,
		PixFmt:         s.PixFmt,
		BitDepth:       bitDepth(s),
		ColorTransfer:  s.ColorTransfer,
		ColorPrimaries: s.ColorPrimaries,
		RFrameRate:     s.RFrameRate,
		AvgFrameRate:   s.AvgFrameRate,
		NbFrames:       parseInt(s.NbFrames),
		Duration:       parseFloat(s.Duration),
	}
	v.FPS = parseRate(s.AvgFrameRate)
	if v.FPS == 0 {
		v.FPS = parseRate(s.RFrameRate)
	}
	r := parseRate(s.RFrameRate)
	a := parseRate(s.AvgFrameRate)
	if r > 0 && a > 0 {
		diff := r - a
		if diff < 0 {
			diff = -diff
		}
		v.IsVFR = diff/r > 0.02
	}
	v.IsHDR = isHDR(s.ColorTransfer, s.ColorPrimaries)
	v.IsDolbyVision = isDolbyVision(s.CodecTagString, s.SideDataList)
	v.Rotation = rotationOf(s)
	return v
}

func audioFrom(s *ffStream) AudioStream {
	return AudioStream{
		Index:         s.Index,
		Codec:         s.CodecName,
		Profile:       s.Profile,
		Channels:      s.Channels,
		ChannelLayout: s.ChannelLayout,
		BitRate:       parseInt(s.BitRate),
		SampleRate:    int(parseInt(s.SampleRate)),
		Default:       s.Disposition.Default == 1,
		Language:      s.Tags["language"],
		Title:         s.Tags["title"],
	}
}

// SelectBestAudio returns the absolute stream index of the "most normal" audio
// track and whether one exists. Preference: stereo/mono > default > aac > bitrate.
func SelectBestAudio(audios []AudioStream) (int, bool) {
	if len(audios) == 0 {
		return -1, false
	}
	best := 0
	bestScore := audioScore(audios[0])
	for i := 1; i < len(audios); i++ {
		if s := audioScore(audios[i]); s > bestScore {
			best, bestScore = i, s
		}
	}
	return audios[best].Index, true
}

// FindAudioByIndex returns the audio stream with the given absolute index.
func FindAudioByIndex(audios []AudioStream, index int) (AudioStream, bool) {
	for _, a := range audios {
		if a.Index == index {
			return a, true
		}
	}
	return AudioStream{}, false
}

// IsCopySafeAudio reports whether the track can be stream-copied and still be
// "normal" (stereo/mono AAC).
func IsCopySafeAudio(a AudioStream) bool {
	return a.Codec == "aac" && a.Channels > 0 && a.Channels <= 2
}

func audioScore(a AudioStream) int {
	score := 0
	switch {
	case a.Channels > 0 && a.Channels <= 2:
		score += 200
	case a.Channels > 2:
		score -= (a.Channels - 2) * 10
	}
	if a.Default {
		score += 100
	}
	switch a.Codec {
	case "aac":
		score += 50
	case "mp3":
		score += 20
	}
	br := int(a.BitRate / 1000)
	if br > 49 {
		br = 49
	}
	score += br
	return score
}

func isHDR(transfer, primaries string) bool {
	switch transfer {
	case "smpte2084", "arib-std-b67":
		return true
	}
	return primaries == "bt2020"
}

func isDolbyVision(codecTag string, side []struct {
	SideDataType string  `json:"side_data_type"`
	Rotation     float64 `json:"rotation"`
}) bool {
	switch strings.ToLower(codecTag) {
	case "dvh1", "dvhe", "dva1", "dvav":
		return true
	}
	for _, d := range side {
		if strings.Contains(strings.ToLower(d.SideDataType), "dovi") {
			return true
		}
	}
	return false
}

func rotationOf(s *ffStream) int {
	for _, d := range s.SideDataList {
		if strings.EqualFold(d.SideDataType, "Display Matrix") || strings.Contains(strings.ToLower(d.SideDataType), "rotation") {
			return int(d.Rotation)
		}
	}
	if v, ok := s.Tags["rotate"]; ok {
		return int(parseFloat(v))
	}
	return 0
}

func bitDepth(s *ffStream) int {
	if n := int(parseInt(s.BitsPerRaw)); n > 0 {
		return n
	}
	if strings.Contains(s.PixFmt, "12") {
		return 12
	}
	if strings.Contains(s.PixFmt, "10") {
		return 10
	}
	return 8
}

func parseRate(s string) float64 {
	if s == "" || s == "0/0" {
		return 0
	}
	if i := strings.IndexByte(s, '/'); i >= 0 {
		n := parseFloat(s[:i])
		d := parseFloat(s[i+1:])
		if d == 0 {
			return 0
		}
		return n / d
	}
	return parseFloat(s)
}

func parseFloat(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

func parseInt(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}
