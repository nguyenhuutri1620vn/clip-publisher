package library

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"clip-publisher/internal/runner"
)

// fakeFFmpeg writes a JPEG at the command's last argument after a short delay.
type fakeFFmpeg struct {
	runs, running, peak atomic.Int32
	exit                int
}

func (f *fakeFFmpeg) Run(_ context.Context, c runner.Cmd, _ func(string)) (runner.Result, error) {
	f.runs.Add(1)
	n := f.running.Add(1)
	defer f.running.Add(-1)
	for {
		p := f.peak.Load()
		if n <= p || f.peak.CompareAndSwap(p, n) {
			break
		}
	}
	time.Sleep(30 * time.Millisecond)
	if f.exit == 0 {
		_ = os.WriteFile(c.Args[len(c.Args)-1], []byte("jpg"), 0o644)
	}
	return runner.Result{ExitCode: f.exit}, nil
}

func writeMP4(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("mp4"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	_ = os.Chtimes(p, old, old)
	return p
}

func TestEnsureThumbSharesOneRun(t *testing.T) {
	dir := t.TempDir()
	mp4, out := writeMP4(t, dir, "v.mp4"), filepath.Join(dir, "thumbs", "1.jpg")
	ff := &fakeFFmpeg{}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := EnsureThumb(context.Background(), ff, mp4, out); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ff.runs.Load() != 1 {
		t.Fatalf("runs %d, want 1", ff.runs.Load())
	}
	if b, err := os.ReadFile(out); err != nil || string(b) != "jpg" {
		t.Fatalf("thumb %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "thumbs", "1.partial.jpg")); !os.IsNotExist(err) {
		t.Fatal("temp file left behind")
	}
	if err := EnsureThumb(context.Background(), ff, mp4, out); err != nil || ff.runs.Load() != 1 {
		t.Fatalf("fresh thumb re-made: runs %d err %v", ff.runs.Load(), err)
	}
}

func TestEnsureThumbCapsConcurrency(t *testing.T) {
	dir := t.TempDir()
	ff := &fakeFFmpeg{}
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		mp4 := writeMP4(t, dir, filepath.Base(t.Name())+string(rune('a'+i))+".mp4")
		out := filepath.Join(dir, "thumbs", string(rune('a'+i))+".jpg")
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := EnsureThumb(context.Background(), ff, mp4, out); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if ff.runs.Load() != 6 || ff.peak.Load() > maxThumbJobs {
		t.Fatalf("runs %d peak %d", ff.runs.Load(), ff.peak.Load())
	}
}

func TestEnsureThumbFailureLeavesNoFile(t *testing.T) {
	dir := t.TempDir()
	mp4, out := writeMP4(t, dir, "v.mp4"), filepath.Join(dir, "thumbs", "1.jpg")
	if err := EnsureThumb(context.Background(), &fakeFFmpeg{exit: 1}, mp4, out); err == nil {
		t.Fatal("want error")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("thumb written on failure")
	}
}
