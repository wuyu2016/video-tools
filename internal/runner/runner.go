// Package runner executes transcode jobs with configurable concurrency,
// cancellation and progress reporting.
package runner

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"edu.shishuo.tech/video-tools/internal/encode"
	"edu.shishuo.tech/video-tools/internal/ffbin"
	"edu.shishuo.tech/video-tools/internal/probe"
	"edu.shishuo.tech/video-tools/internal/proc"
)

// Status is a job lifecycle state.
type Status string

const (
	StatusQueued   Status = "queued"
	StatusRunning  Status = "running"
	StatusDone     Status = "done"
	StatusFailed   Status = "failed"
	StatusCanceled Status = "canceled"
)

// Job kinds.
const (
	KindTranscode = "transcode"
	KindClip      = "clip"
	KindAAC       = "aac"
)

// Job is a single transcode or clip task.
type Job struct {
	ID         string           `json:"id"`
	Kind       string           `json:"kind,omitempty"`
	InputPath  string           `json:"inputPath"`
	OutputPath string           `json:"outputPath"`
	ClipStart  float64          `json:"clipStart,omitempty"`
	ClipEnd    float64          `json:"clipEnd,omitempty"`
	Status     Status           `json:"status"`
	Progress   float64          `json:"progress"`
	Speed      string           `json:"speed"`
	ETA        string           `json:"eta"`
	Err        string           `json:"err"`
	Info       *probe.MediaInfo `json:"info,omitempty"`
}

// EmitFunc pushes an event to the UI (e.g. Wails runtime.EventsEmit).
type EmitFunc func(event string, data any)

// Runner owns the job list and worker pool.
type Runner struct {
	ff       ffbin.Binaries
	settings encode.Settings
	emit     EmitFunc

	mu          sync.Mutex
	jobs        map[string]*Job
	order       []string
	cancels     map[string]context.CancelFunc
	batchCancel context.CancelFunc
	running     bool
	seq         int
}

// New creates a runner bound to the resolved ffmpeg binaries.
func New(ff ffbin.Binaries, emit EmitFunc) *Runner {
	return &Runner{
		ff:      ff,
		emit:    emit,
		jobs:    map[string]*Job{},
		cancels: map[string]context.CancelFunc{},
	}
}

// SetSettings updates the settings used by the next Start.
func (r *Runner) SetSettings(s encode.Settings) {
	r.mu.Lock()
	r.settings = s
	r.mu.Unlock()
}

// Add appends queued jobs for the given input paths.
func (r *Runner) Add(inputs []string) []Job {
	r.mu.Lock()
	defer r.mu.Unlock()
	added := make([]Job, 0, len(inputs))
	for _, in := range inputs {
		r.seq++
		id := fmt.Sprintf("job-%d", r.seq)
		j := &Job{ID: id, Kind: KindTranscode, InputPath: in, Status: StatusQueued}
		r.jobs[id] = j
		r.order = append(r.order, id)
		added = append(added, *j)
	}
	return added
}

// AddClip appends a queued clip job for the given window.
func (r *Runner) AddClip(input string, start, end float64) Job {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	id := fmt.Sprintf("job-%d", r.seq)
	j := &Job{ID: id, Kind: KindClip, InputPath: input, ClipStart: start, ClipEnd: end, Status: StatusQueued}
	r.jobs[id] = j
	r.order = append(r.order, id)
	return *j
}

// AddAAC appends a queued audio-normalize job (video copy, audio to AAC).
func (r *Runner) AddAAC(input string) Job {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.seq++
	id := fmt.Sprintf("job-%d", r.seq)
	j := &Job{ID: id, Kind: KindAAC, InputPath: input, Status: StatusQueued}
	r.jobs[id] = j
	r.order = append(r.order, id)
	return *j
}

// SetInfo stores probed media info and pushes a snapshot to the UI.
func (r *Runner) SetInfo(id string, info *probe.MediaInfo) {
	r.mu.Lock()
	j := r.jobs[id]
	if j == nil {
		r.mu.Unlock()
		return
	}
	j.Info = info
	snap := *j
	r.mu.Unlock()
	if r.emit != nil {
		r.emit("job:update", snap)
	}
}

// List returns a snapshot of all jobs in insertion order.
func (r *Runner) List() []Job {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Job, 0, len(r.order))
	for _, id := range r.order {
		if j, ok := r.jobs[id]; ok {
			out = append(out, *j)
		}
	}
	return out
}

// Remove deletes a job if it is not currently running.
func (r *Runner) Remove(id string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	j, ok := r.jobs[id]
	if !ok || j.Status == StatusRunning {
		return
	}
	delete(r.jobs, id)
	for i, v := range r.order {
		if v == id {
			r.order = append(r.order[:i], r.order[i+1:]...)
			break
		}
	}
}

// Start runs all queued jobs and returns immediately.
func (r *Runner) Start() {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return
	}
	r.running = true
	settings := r.settings
	queued := make([]*Job, 0, len(r.order))
	for _, id := range r.order {
		if j := r.jobs[id]; j != nil && j.Status == StatusQueued {
			queued = append(queued, j)
		}
	}
	conc := settings.Concurrency
	if conc <= 0 {
		conc = 1
	}
	batchCtx, batchCancel := context.WithCancel(context.Background())
	r.batchCancel = batchCancel
	r.mu.Unlock()

	go func() {
		sem := make(chan struct{}, conc)
		var wg sync.WaitGroup
		for _, job := range queued {
			wg.Add(1)
			go func(j *Job) {
				defer wg.Done()
				select {
				case sem <- struct{}{}:
					defer func() { <-sem }()
				case <-batchCtx.Done():
					r.setStatus(j.ID, StatusCanceled, "已取消")
					return
				}
				r.runJob(batchCtx, j, settings)
			}(job)
		}
		wg.Wait()

		r.mu.Lock()
		r.running = false
		r.batchCancel = nil
		r.mu.Unlock()
		batchCancel()
		if r.emit != nil {
			r.emit("batch:done", r.List())
		}
	}()
}

// Cancel cancels a single job.
func (r *Runner) Cancel(id string) {
	r.mu.Lock()
	c := r.cancels[id]
	r.mu.Unlock()
	if c != nil {
		c()
	}
}

// StartQueued runs a single queued transcode job immediately.
func (r *Runner) StartQueued(id string) error {
	r.mu.Lock()
	j := r.jobs[id]
	settings := r.settings
	ok := j != nil && j.Status == StatusQueued
	r.mu.Unlock()
	if !ok {
		return errors.New("任务不在排队状态")
	}
	go func() {
		r.runJob(context.Background(), j, settings)
		if r.emit != nil {
			r.emit("batch:done", r.List())
		}
	}()
	return nil
}

// StartOne runs a single queued job immediately (one-off actions such as clip).
func (r *Runner) StartOne(id string) {
	r.mu.Lock()
	j := r.jobs[id]
	settings := r.settings
	ok := j != nil && j.Status == StatusQueued
	r.mu.Unlock()
	if !ok {
		return
	}
	go func() {
		r.runJob(context.Background(), j, settings)
		if r.emit != nil {
			r.emit("batch:done", r.List())
		}
	}()
}

// CancelAll cancels running jobs and skips queued ones.
func (r *Runner) CancelAll() {
	r.mu.Lock()
	c := r.batchCancel
	r.mu.Unlock()
	if c != nil {
		c()
	}
}

func (r *Runner) runJob(parent context.Context, job *Job, settings encode.Settings) {
	isClip := job.Kind == KindClip
	isAAC := job.Kind == KindAAC
	var out string
	switch {
	case isClip:
		out = encode.ClipOutputPath(job.InputPath, settings, job.ClipStart, job.ClipEnd)
	case isAAC:
		out = encode.AACOutputPath(job.InputPath, settings)
	default:
		out = encode.OutputPath(job.InputPath, settings)
	}
	r.update(job.ID, func(j *Job) {
		j.OutputPath = out
		j.Status = StatusRunning
		j.Progress = 0
		j.Speed = ""
		j.ETA = ""
		j.Err = ""
	})

	info, err := probe.Probe(r.ff.FFprobe, job.InputPath)
	if err != nil {
		r.fail(job.ID, "探测失败: "+err.Error())
		return
	}
	r.update(job.ID, func(j *Job) { j.Info = info })

	progDur := info.Duration
	var args []string
	switch {
	case isClip:
		args = encode.BuildClipArgs(info, settings, out, job.ClipStart, job.ClipEnd)
		progDur = job.ClipEnd - job.ClipStart
	case isAAC:
		args = encode.BuildAACArgs(info, settings, out)
	default:
		args = encode.BuildArgs(info, settings, out)
	}

	ctx, cancel := context.WithCancel(parent)
	r.mu.Lock()
	r.cancels[job.ID] = cancel
	r.mu.Unlock()
	defer func() {
		cancel()
		r.mu.Lock()
		delete(r.cancels, job.ID)
		r.mu.Unlock()
	}()

	cmd := exec.CommandContext(ctx, r.ff.FFmpeg, args...)
	proc.HideWindow(cmd)
	cmd.WaitDelay = 5 * time.Second
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		r.fail(job.ID, err.Error())
		return
	}
	stderr := &limitedBuffer{max: 64 * 1024}
	cmd.Stderr = stderr

	if err := cmd.Start(); err != nil {
		r.fail(job.ID, err.Error())
		return
	}

	done := make(chan struct{})
	go r.readProgress(job.ID, stdout, progDur, done)

	waitErr := cmd.Wait()
	<-done

	if parent.Err() != nil || ctx.Err() != nil {
		removePartial(out)
		r.setStatus(job.ID, StatusCanceled, "已取消")
		return
	}
	if waitErr != nil {
		removePartial(out)
		r.fail(job.ID, "ffmpeg 失败: "+lastLines(stderr.String(), 6))
		return
	}
	r.update(job.ID, func(j *Job) {
		j.Status = StatusDone
		j.Progress = 100
		j.Speed = ""
		j.ETA = ""
		j.Err = ""
	})
}

func (r *Runner) readProgress(id string, stdout io.Reader, duration float64, done chan<- struct{}) {
	defer close(done)
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var lastEmit time.Time
	var outTimeUs float64
	var speedStr string
	for sc.Scan() {
		key, val, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch key {
		case "out_time_us", "out_time_ms":
			// ffmpeg reports microseconds under both names.
			if v, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
				outTimeUs = v
			}
		case "speed":
			speedStr = strings.TrimSpace(val)
		case "progress":
			r.applyProgress(id, outTimeUs, speedStr, duration, &lastEmit)
		}
	}
}

func (r *Runner) applyProgress(id string, outTimeUs float64, speed string, duration float64, lastEmit *time.Time) {
	sec := outTimeUs / 1e6
	prog := 0.0
	if duration > 0 {
		prog = sec / duration * 100
		if prog > 100 {
			prog = 100
		}
	}
	eta := ""
	if duration > 0 && prog > 0 && prog < 100 {
		if f := parseSpeed(speed); f > 0 {
			eta = formatDuration((duration - sec) / f)
		}
	}
	now := time.Now()
	if prog < 100 && now.Sub(*lastEmit) < 250*time.Millisecond {
		return
	}
	*lastEmit = now
	r.update(id, func(j *Job) {
		j.Progress = math.Round(prog*10) / 10
		j.Speed = speed
		j.ETA = eta
	})
}

func (r *Runner) update(id string, fn func(*Job)) {
	r.mu.Lock()
	j, ok := r.jobs[id]
	var snapshot Job
	if ok {
		fn(j)
		snapshot = *j
	}
	r.mu.Unlock()
	if ok && r.emit != nil {
		r.emit("job:update", snapshot)
	}
}

func (r *Runner) setStatus(id string, st Status, msg string) {
	r.update(id, func(j *Job) {
		j.Status = st
		if msg != "" {
			j.Err = msg
		}
		j.Speed = ""
		j.ETA = ""
	})
}

func (r *Runner) fail(id, msg string) {
	r.update(id, func(j *Job) {
		j.Status = StatusFailed
		j.Err = msg
		j.Speed = ""
		j.ETA = ""
	})
}

// removePartial deletes an incomplete output left behind by a canceled or
// failed ffmpeg run. The source file is never touched.
func removePartial(path string) {
	if path == "" {
		return
	}
	if err := os.Remove(path); err == nil {
		return
	}
	_ = os.RemoveAll(path)
}

type limitedBuffer struct {
	buf bytes.Buffer
	max int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	l.buf.Write(p)
	if l.buf.Len() > l.max {
		b := l.buf.Bytes()
		trimmed := append([]byte(nil), b[l.buf.Len()-l.max:]...)
		l.buf.Reset()
		l.buf.Write(trimmed)
	}
	return len(p), nil
}

func (l *limitedBuffer) String() string { return l.buf.String() }

func parseSpeed(s string) float64 {
	s = strings.TrimSuffix(strings.TrimSpace(s), "x")
	f, _ := strconv.ParseFloat(s, 64)
	return f
}

func formatDuration(sec float64) string {
	if sec < 0 || math.IsInf(sec, 0) || math.IsNaN(sec) {
		return ""
	}
	total := int(sec + 0.5)
	h := total / 3600
	m := (total % 3600) / 60
	s := total % 60
	if h > 0 {
		return fmt.Sprintf("%dh%02dm%02ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm%02ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
