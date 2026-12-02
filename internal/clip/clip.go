// Package clip parses and validates cut windows for re-encoded clipping.
package clip

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// MinDuration is the smallest allowed clip window (exclusive).
const MinDuration = 5 * time.Minute

// Parse accepts plain seconds ("90.5"), "mm:ss" or "hh:mm:ss".
func Parse(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("时间不能为空")
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0, fmt.Errorf("时间格式无效: %s", s)
	}
	vals := make([]float64, len(parts))
	for i, p := range parts {
		v, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if err != nil || v < 0 {
			return 0, fmt.Errorf("时间格式无效: %s", s)
		}
		vals[i] = v
	}
	switch len(vals) {
	case 1:
		return vals[0], nil
	case 2:
		return vals[0]*60 + vals[1], nil
	default:
		return vals[0]*3600 + vals[1]*60 + vals[2], nil
	}
}

// Validate checks the window against the media duration. The window must be
// strictly longer than MinDuration (5 minutes).
func Validate(start, end, mediaDuration float64) error {
	if start < 0 {
		return fmt.Errorf("开始时间不能为负")
	}
	if end <= start {
		return fmt.Errorf("结束时间必须大于开始时间")
	}
	if mediaDuration > 0 && end > mediaDuration+0.5 {
		return fmt.Errorf("结束时间超出视频时长（%.1f 秒）", mediaDuration)
	}
	if end-start <= MinDuration.Seconds() {
		return fmt.Errorf("剪辑时长必须大于 5 分钟（当前 %.0f 秒）", end-start)
	}
	return nil
}
