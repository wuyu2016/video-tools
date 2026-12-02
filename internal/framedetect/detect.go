// Package framedetect reports frame count, frame rate, VFR status and keyframe
// timestamps without fully decoding the video.
package framedetect

import (
	"bufio"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"edu.shishuo.tech/video-tools/internal/probe"
	"edu.shishuo.tech/video-tools/internal/proc"
)

// FrameReport is the result of frame detection.
type FrameReport struct {
	NbFrames            int64     `json:"nbFrames"`
	Estimated           bool      `json:"estimated"`
	FPS                 float64   `json:"fps"`
	ComputedFPS         float64   `json:"computedFps"`
	RFrameRate          string    `json:"rFrameRate"`
	AvgFrameRate        string    `json:"avgFrameRate"`
	IsVFR               bool      `json:"isVfr"`
	Duration            float64   `json:"duration"`
	Keyframes           []float64 `json:"keyframes"`
	KeyframeCount       int       `json:"keyframeCount"`
	AvgKeyframeInterval float64   `json:"avgKeyframeInterval"`
	MaxKeyframeInterval float64   `json:"maxKeyframeInterval"`
}

const maxKeyframes = 20000

// ProgressFunc receives the scan progress as a 0..1 fraction.
type ProgressFunc func(fraction float64)

// Detect builds a frame report from already-probed media info. When the container
// lacks nb_frames, the count is estimated from duration x fps.
func Detect(ffprobe string, info *probe.MediaInfo) (*FrameReport, error) {
	return DetectProgress(ffprobe, info, nil)
}

// Describe builds the metadata-only report (frame count, fps, VFR) without
// decoding the file.
func Describe(info *probe.MediaInfo) *FrameReport {
	rep := &FrameReport{}
	if info == nil {
		return rep
	}
	if info.Video != nil {
		rep.FPS = info.Video.FPS
		rep.RFrameRate = info.Video.RFrameRate
		rep.AvgFrameRate = info.Video.AvgFrameRate
		rep.IsVFR = info.Video.IsVFR
		rep.NbFrames = info.Video.NbFrames
		if rep.NbFrames <= 0 && info.Duration > 0 && rep.FPS > 0 {
			rep.NbFrames = int64(info.Duration * rep.FPS)
			rep.Estimated = true
		}
	}
	rep.Duration = info.Duration
	if info.Duration > 0 && rep.NbFrames > 0 {
		rep.ComputedFPS = float64(rep.NbFrames) / info.Duration
	}
	return rep
}

// DetectProgress is the full report: metadata plus a keyframe scan.
func DetectProgress(ffprobe string, info *probe.MediaInfo, progress ProgressFunc) (*FrameReport, error) {
	rep := Describe(info)
	if info == nil {
		return rep, nil
	}
	keyframes, err := keyframeTimes(ffprobe, info.Path, info.Duration, progress)
	if err == nil {
		rep.Keyframes = keyframes
		rep.KeyframeCount = len(keyframes)
		if n := len(keyframes); n > 1 {
			for i := 1; i < n; i++ {
				if gap := keyframes[i] - keyframes[i-1]; gap > rep.MaxKeyframeInterval {
					rep.MaxKeyframeInterval = gap
				}
			}
			rep.AvgKeyframeInterval = (keyframes[n-1] - keyframes[0]) / float64(n-1)
		}
	}
	return rep, nil
}

func keyframeTimes(ffprobe, path string, duration float64, progress ProgressFunc) ([]float64, error) {
	cmd := exec.Command(ffprobe,
		"-v", "error",
		"-select_streams", "v:0",
		"-skip_frame", "nokey",
		"-show_entries", "frame=pts_time",
		"-of", "default=nw=1",
		path,
	)
	proc.HideWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	times := make([]float64, 0, 64)
	lastPct := -1.0
	var lastEmit time.Time
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		v, ok := strings.CutPrefix(line, "pts_time=")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		ts, perr := strconv.ParseFloat(v, 64)
		if perr != nil {
			continue
		}
		times = append(times, ts)
		if progress != nil && duration > 0 {
			pct := ts / duration
			if pct > 1 {
				pct = 1
			}
			if pct-lastPct >= 0.01 && time.Since(lastEmit) >= 200*time.Millisecond {
				lastPct = pct
				lastEmit = time.Now()
				progress(pct)
			}
		}
		if len(times) >= maxKeyframes {
			break
		}
	}
	if err := cmd.Wait(); err != nil {
		return times, err
	}
	return times, sc.Err()
}
