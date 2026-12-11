// Package encode builds ffmpeg arguments for converting to H.264 MP4 with a
// single normalized audio track.
package encode

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"edu.shishuo.tech/video-tools/internal/probe"
	"edu.shishuo.tech/video-tools/internal/proc"
)

// HDRMode controls how HDR (HLG/PQ/Dolby Vision) sources are converted.
type HDRMode string

const (
	// HDRTonemap downconverts HDR to 8-bit SDR for maximum compatibility.
	HDRTonemap HDRMode = "tonemap"
	// HDRKeep preserves HDR as 10-bit H.264 (High10), limited player support.
	HDRKeep HDRMode = "keep"
)

// Settings are the user-configurable transcode options.
type Settings struct {
	BitrateKbps      int     `json:"bitrateKbps"`
	CRF              int     `json:"crf"`
	Preset           string  `json:"preset"`
	MaxHeight        int     `json:"maxHeight"`
	HDRMode          HDRMode `json:"hdrMode"`
	Encoder          string  `json:"encoder"`
	AudioMode        string  `json:"audioMode"`        // ""/"auto": copy when safe; "aac": force AAC re-encode
	AudioBitrateKbps int     `json:"audioBitrateKbps"` // used whenever audio is re-encoded
	SampleRate       int     `json:"sampleRate"`       // 0 keeps source; >0 forces re-encode and resamples
	OutputDir        string  `json:"outputDir"`
	NameTemplate     string  `json:"nameTemplate"`
	Concurrency      int     `json:"concurrency"`
}

// WithDefaults fills unset fields with sensible values.
func (s Settings) WithDefaults() Settings {
	if s.Preset == "" {
		s.Preset = "medium"
	}
	if s.BitrateKbps <= 0 {
		s.BitrateKbps = 4000
	}
	if s.CRF < 0 {
		s.CRF = 0
	}
	if s.CRF > 51 {
		s.CRF = 51
	}
	if s.HDRMode == "" {
		s.HDRMode = HDRTonemap
	}
	if s.NameTemplate == "" {
		s.NameTemplate = "{name}_h264.mp4"
	}
	if s.Concurrency <= 0 {
		s.Concurrency = 1
	}
	if s.AudioBitrateKbps <= 0 {
		s.AudioBitrateKbps = 160
	}
	if s.MaxHeight < 0 {
		s.MaxHeight = 0
	}
	return s
}

// tonemapChain maps HDR (HLG/PQ) to bt709 SDR. Requires ffmpeg built with zscale.
const tonemapChain = "zscale=t=linear:npl=100,format=gbrpf32le,zscale=p=bt709,tonemap=hable:desat=0,zscale=t=bt709:m=bt709:r=tv"

// BuildArgs returns the ffmpeg argument list (excluding the program name).
func BuildArgs(info *probe.MediaInfo, s Settings, out string) []string {
	return buildArgs(info, s, out, 0, 0)
}

// BuildClipArgs is BuildArgs with a seek to startSec and a duration of
// endSec-startSec. Seeking before -i keeps the cut frame-accurate while
// re-encoding.
func BuildClipArgs(info *probe.MediaInfo, s Settings, out string, startSec, endSec float64) []string {
	return buildArgs(info, s, out, startSec, endSec-startSec)
}

func buildArgs(info *probe.MediaInfo, s Settings, out string, seek, dur float64) []string {
	s = s.WithDefaults()
	args := []string{"-y", "-hide_banner"}
	if seek > 0 {
		args = append(args, "-ss", fmtSec(seek))
	}
	args = append(args, "-i", info.Path)

	if info.Video != nil {
		args = append(args, "-map", "0:v:0")
	}
	audioIdx, hasAudio := probe.SelectBestAudio(info.Audios)
	if hasAudio {
		args = append(args, "-map", "0:"+strconv.Itoa(audioIdx))
	}
	// Drop subtitles and data streams entirely.
	args = append(args, "-sn", "-dn")

	enc := s.Encoder
	if enc == "" {
		enc = "libx264"
	}
	args = append(args, "-c:v", enc, "-preset", s.Preset)
	if s.CRF > 0 {
		args = append(args, "-crf", strconv.Itoa(s.CRF))
	} else {
		args = append(args, "-b:v", strconv.Itoa(s.BitrateKbps)+"k")
	}

	tonemap := info.Video != nil && info.Video.IsHDR && s.HDRMode == HDRTonemap
	filters := make([]string, 0, 3)
	if s.MaxHeight > 0 && info.Video != nil && info.Video.Height > s.MaxHeight {
		filters = append(filters, fmt.Sprintf("scale=-2:%d", s.MaxHeight))
	}
	if tonemap {
		filters = append(filters, tonemapChain, "format=yuv420p")
	}
	if len(filters) > 0 {
		args = append(args, "-vf", strings.Join(filters, ","))
	}

	keepHDR := info.Video != nil && info.Video.IsHDR && s.HDRMode == HDRKeep
	if keepHDR {
		args = append(args, "-pix_fmt", "yuv420p10le", "-profile:v", "high10")
	} else {
		args = append(args, "-pix_fmt", "yuv420p")
	}

	if hasAudio {
		a, ok := probe.FindAudioByIndex(info.Audios, audioIdx)
		copyAudio := s.AudioMode != "aac" && s.SampleRate == 0 && ok && probe.IsCopySafeAudio(a)
		if copyAudio {
			args = append(args, "-c:a", "copy")
		} else {
			args = append(args, "-c:a", "aac", "-profile:a", "aac_low", "-ac", "2", "-b:a", strconv.Itoa(s.AudioBitrateKbps)+"k")
			if s.SampleRate > 0 {
				args = append(args, "-ar", strconv.Itoa(s.SampleRate))
			}
		}
	} else {
		args = append(args, "-an")
	}

	if dur > 0 {
		args = append(args, "-t", fmtSec(dur))
	}
	args = append(args, "-movflags", "+faststart", "-progress", "pipe:1", "-nostats", out)
	return args
}

func fmtSec(sec float64) string {
	return strconv.FormatFloat(sec, 'f', 3, 64)
}

// OutputPath computes the destination path from the template and avoids
// clobbering the source or an existing file.
func OutputPath(inputPath string, s Settings) string {
	s = s.WithDefaults()
	base := filepath.Base(inputPath)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	outName := strings.ReplaceAll(s.NameTemplate, "{name}", name)
	if !strings.HasSuffix(strings.ToLower(outName), ".mp4") {
		outName += ".mp4"
	}
	dir := s.OutputDir
	if dir == "" {
		dir = filepath.Dir(inputPath)
	}
	target := filepath.Join(dir, outName)
	if filepath.Clean(target) == filepath.Clean(inputPath) {
		target = filepath.Join(dir, name+"_h264.mp4")
	}
	return uniquePath(target)
}

// DetectHWEncoders returns the hardware H.264 encoders compiled into ffmpeg.
// Presence does not guarantee a usable GPU, only that the encoder exists.
func DetectHWEncoders(ffmpeg string) []string {
	cmd := exec.Command(ffmpeg, "-hide_banner", "-encoders")
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	text := string(out)
	var found []string
	for _, name := range []string{"h264_nvenc", "h264_qsv", "h264_amf", "h264_videotoolbox"} {
		if strings.Contains(text, name) {
			found = append(found, name)
		}
	}
	return found
}

// ClipOutputPath names the clip output as {name}_clip_{hh-mm-ss}_{hh-mm-ss}.mp4
// and avoids clobbering the source or an existing file.
func ClipOutputPath(inputPath string, s Settings, startSec, endSec float64) string {
	s = s.WithDefaults()
	base := filepath.Base(inputPath)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	outName := fmt.Sprintf("%s_clip_%s_%s.mp4", name, hms(startSec), hms(endSec))
	dir := s.OutputDir
	if dir == "" {
		dir = filepath.Dir(inputPath)
	}
	target := filepath.Join(dir, outName)
	if filepath.Clean(target) == filepath.Clean(inputPath) {
		target = filepath.Join(dir, name+"_clip.mp4")
	}
	return uniquePath(target)
}

// BuildAACArgs remuxes the video stream untouched and re-encodes the first
// audio track to AAC, honoring Settings.AudioBitrateKbps and SampleRate.
func BuildAACArgs(info *probe.MediaInfo, s Settings, out string) []string {
	s = s.WithDefaults()
	args := []string{"-n", "-hide_banner", "-i", info.Path}
	hasVideo := info.Video != nil
	hasAudio := len(info.Audios) > 0
	if hasVideo {
		args = append(args, "-map", "0:v:0")
	}
	if hasAudio {
		args = append(args, "-map", "0:a:0")
	}
	args = append(args, "-sn", "-dn")
	if hasVideo {
		args = append(args, "-c:v", "copy")
	}
	if hasAudio {
		args = append(args, "-c:a", "aac", "-profile:a", "aac_low", "-b:a", strconv.Itoa(s.AudioBitrateKbps)+"k", "-ac", "2")
		if s.SampleRate > 0 {
			args = append(args, "-ar", strconv.Itoa(s.SampleRate))
		}
	}
	args = append(args, "-movflags", "+faststart", "-progress", "pipe:1", "-nostats", out)
	return args
}

// AACOutputPath names the audio-normalized copy as {name}_aac.mp4.
func AACOutputPath(inputPath string, s Settings) string {
	s = s.WithDefaults()
	base := filepath.Base(inputPath)
	name := strings.TrimSuffix(base, filepath.Ext(base))
	dir := s.OutputDir
	if dir == "" {
		dir = filepath.Dir(inputPath)
	}
	target := filepath.Join(dir, name+"_aac.mp4")
	if filepath.Clean(target) == filepath.Clean(inputPath) {
		target = filepath.Join(dir, name+"_aac_copy.mp4")
	}
	return uniquePath(target)
}

func hms(sec float64) string {
	t := int(sec + 0.5)
	if t < 0 {
		t = 0
	}
	return fmt.Sprintf("%02d-%02d-%02d", t/3600, (t%3600)/60, t%60)
}

func uniquePath(p string) string {
	if !fileExists(p) {
		return p
	}
	ext := filepath.Ext(p)
	base := strings.TrimSuffix(p, ext)
	for i := 1; i < 10000; i++ {
		candidate := base + "_" + strconv.Itoa(i) + ext
		if !fileExists(candidate) {
			return candidate
		}
	}
	return p
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}
