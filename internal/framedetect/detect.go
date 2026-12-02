// Package framedetect reports frame count, frame rate, VFR status and keyframe
// timestamps without fully decoding the video.
package framedetect

import (
	"bufio"
	"os/exec"
	"strconv"
	"strings"

	"edu.shishuo.tech/video-tools/internal/probe"
	"edu.shishuo.tech/video-tools/internal/proc"
)

// FrameReport is the result of frame detection.
type FrameReport struct {
	NbFrames      int64     `json:"nbFrames"`
	Estimated     bool      `json:"estimated"`
	FPS           float64   `json:"fps"`
	RFrameRate    string    `json:"rFrameRate"`
	AvgFrameRate  string    `json:"avgFrameRate"`
	IsVFR         bool      `json:"isVfr"`
	Keyframes     []float64 `json:"keyframes"`
	KeyframeCount int       `json:"keyframeCount"`
}

const maxKeyframes = 20000

// Detect builds a frame report from already-probed media info. When the container
// lacks nb_frames, the count is estimated from duration x fps.
func Detect(ffprobe string, info *probe.MediaInfo) (*FrameReport, error) {
	rep := &FrameReport{}
	if info != nil && info.Video != nil {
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
	if info == nil {
		return rep, nil
	}
	keyframes, err := keyframeTimes(ffprobe, info.Path)
	if err == nil {
		rep.Keyframes = keyframes
		rep.KeyframeCount = len(keyframes)
	}
	return rep, nil
}

func keyframeTimes(ffprobe, path string) ([]float64, error) {
	cmd := exec.Command(ffprobe,
		"-v", "error",
		"-select_streams", "v:0",
		"-skip_frame", "nokey",
		"-show_entries", "frame=pts_time",
		"-of", "csv=p=0",
		path,
	)
	proc.HideWindow(cmd)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	times := make([]float64, 0, 64)
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if v, err := strconv.ParseFloat(line, 64); err == nil {
			times = append(times, v)
			if len(times) >= maxKeyframes {
				break
			}
		}
	}
	return times, nil
}
