// Package loudness measures the first audio track's volume with ffmpeg's
// volumedetect filter (full audio decode, no re-encode).
package loudness

import (
	"bytes"
	"errors"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"edu.shishuo.tech/video-tools/internal/proc"
)

// Report is the volumedetect result for the first audio track.
type Report struct {
	MeanDB float64 `json:"meanDb"`
	MaxDB  float64 `json:"maxDb"`
}

var (
	meanRe = regexp.MustCompile(`mean_volume:\s*(-?\d+(?:\.\d+)?)\s*dB`)
	maxRe  = regexp.MustCompile(`max_volume:\s*(-?\d+(?:\.\d+)?)\s*dB`)
)

// Detect decodes the first audio stream and parses volumedetect's summary.
func Detect(ffmpeg, path string) (*Report, error) {
	cmd := exec.Command(ffmpeg,
		"-hide_banner", "-nostats",
		"-i", path,
		"-map", "0:a:0",
		"-af", "volumedetect",
		"-f", "null", "-",
	)
	proc.HideWindow(cmd)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	rep, err := parse(stderr.String())
	if err != nil {
		if strings.Contains(stderr.String(), "matches no streams") {
			return nil, errors.New("该视频没有音频流")
		}
		if runErr != nil {
			return nil, runErr
		}
		return nil, err
	}
	return rep, nil
}

func parse(output string) (*Report, error) {
	m := meanRe.FindStringSubmatch(output)
	x := maxRe.FindStringSubmatch(output)
	if m == nil || x == nil {
		return nil, errors.New("未能获取音量信息")
	}
	mean, err := parseDB(m[1])
	if err != nil {
		return nil, err
	}
	max, err := parseDB(x[1])
	if err != nil {
		return nil, err
	}
	return &Report{MeanDB: mean, MaxDB: max}, nil
}

func parseDB(s string) (float64, error) {
	return strconv.ParseFloat(s, 64)
}
