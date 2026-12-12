package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"clip-publisher/internal/pipeline"
	"clip-publisher/internal/runner"
)

// maxThumbJobs caps concurrent ffmpeg thumbnail processes: opening the library requests every
// thumbnail at once.
const maxThumbJobs = 2

const thumbTimeout = 20 * time.Second

var (
	thumbSlots = make(chan struct{}, maxThumbJobs)
	flightMu   sync.Mutex
	flights    = map[string]*thumbFlight{}
)

type thumbFlight struct {
	done chan struct{}
	err  error
}

// ThumbCmd grabs one small frame of mp4 into outJPG.
func ThumbCmd(ffmpeg, mp4, outJPG string) runner.Cmd {
	return runner.Cmd{
		Name: ffmpeg,
		Args: []string{"-y", "-ss", "0.5", "-i", mp4, "-frames:v", "1", "-vf", "scale=270:-1", outJPG},
	}
}

// EnsureThumb creates outJPG unless it exists and is newer than mp4. Concurrent calls for the
// same outJPG share one ffmpeg run, and at most maxThumbJobs run at once. The JPEG is written to
// a sibling temp file and renamed, so a reader never sees half a file.
func EnsureThumb(ctx context.Context, r runner.Runner, mp4, outJPG string) error {
	if fresh(mp4, outJPG) {
		return nil
	}
	flightMu.Lock()
	if f, ok := flights[outJPG]; ok {
		flightMu.Unlock()
		select {
		case <-f.done:
			return f.err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f := &thumbFlight{done: make(chan struct{})}
	flights[outJPG] = f
	flightMu.Unlock()

	// Waiters share this run, so it does not stop when the first request goes away.
	f.err = makeThumb(context.WithoutCancel(ctx), r, mp4, outJPG)
	flightMu.Lock()
	delete(flights, outJPG)
	flightMu.Unlock()
	close(f.done)
	return f.err
}

func fresh(mp4, outJPG string) bool {
	src, err := os.Stat(mp4)
	if err != nil {
		// the mp4 was cleaned up; the thumbnail made earlier still stands
		_, e := os.Stat(outJPG)
		return e == nil
	}
	dst, err := os.Stat(outJPG)
	return err == nil && dst.ModTime().After(src.ModTime())
}

func makeThumb(ctx context.Context, r runner.Runner, mp4, outJPG string) error {
	if _, err := os.Stat(mp4); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(outJPG), 0o755); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, thumbTimeout)
	defer cancel()
	select {
	case thumbSlots <- struct{}{}:
		defer func() { <-thumbSlots }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if fresh(mp4, outJPG) { // made by an earlier run while this one waited for a slot
		return nil
	}
	tmp := strings.TrimSuffix(outJPG, filepath.Ext(outJPG)) + ".partial.jpg" // ffmpeg picks the format from the extension
	env := runner.ChildEnv(os.Environ())
	c := ThumbCmd(pipeline.LookIn(env, "ffmpeg"), mp4, tmp)
	c.Env, c.Timeout = env, thumbTimeout
	res, err := r.Run(ctx, c, nil)
	if err == nil && res.ExitCode != 0 {
		err = fmt.Errorf("ffmpeg thumbnail exit %d", res.ExitCode)
	}
	if err == nil {
		err = os.Rename(tmp, outJPG)
	}
	if err != nil {
		_ = os.Remove(tmp)
	}
	return err
}
