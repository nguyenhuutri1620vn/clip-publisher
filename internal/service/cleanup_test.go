package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"clip-publisher/internal/store"
	"clip-publisher/internal/workspace"
)

// rendered creates a video, renders it with the fakes and adds the heavy files a real run leaves.
// It returns the video id, its folder and the total size of the heavy files.
func rendered(t *testing.T, e *env) (int64, string, int64) {
	t.Helper()
	id := e.create(t)
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	dir := e.ws.VideoDir(v.Slug)
	write := func(rel string, n int) {
		p := filepath.Join(dir, rel)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("renders/preview.v1/slides/01.png", 100)
	write("renders/preview.v1/preview.v1.mp4", 200)
	write("renders/slides/01.png", 300)
	write("voice/a.wav", 400)
	write("voice/a.txt", 5)
	var total int64
	filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
		rel, _ := filepath.Rel(dir, p)
		if err == nil && !info.IsDir() && (strings.HasSuffix(p, ".mp4") || strings.HasSuffix(p, ".wav") ||
			strings.HasPrefix(rel, "renders/preview.") || strings.HasPrefix(rel, "renders/slides/")) {
			total += info.Size()
		}
		return nil
	})
	return id, dir, total
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func (e *env) age(days int) {
	e.svc.now = func() time.Time { return time.Now().Add(time.Duration(days) * 24 * time.Hour) }
}

func TestCleanupRemovesHeavyKeepsScripts(t *testing.T) {
	e := setup(t)
	id, dir, total := rendered(t, e)
	r, _ := e.st.LatestRender(id, "render")
	e.age(11)
	res, err := e.svc.Cleanup(10)
	if err != nil || res.Videos != 1 || res.Bytes != total || len(res.Errors) != 0 {
		t.Fatalf("%+v %v (want bytes %d)", res, err, total)
	}
	for _, gone := range []string{r.MP4Path, "renders/preview.v1", "renders/slides", "voice/a.wav"} {
		if !filepath.IsAbs(gone) {
			gone = filepath.Join(dir, gone)
		}
		if exists(gone) {
			t.Fatalf("still there: %s", gone)
		}
	}
	for _, kept := range []string{workspace.ScriptPath(dir, 1), filepath.Join(dir, "voice/a.txt"), r.LogPath, r.ReportPath, workspace.InputPath(dir)} {
		if kept != "" && !exists(kept) {
			t.Fatalf("removed: %s", kept)
		}
	}
	d, _ := e.svc.Detail(id)
	if !d.Video.Cleaned || len(d.Renders) != 1 || !d.Renders[0].Missing {
		t.Fatalf("detail %+v %+v", d.Video, d.Renders)
	}
	if again, _ := e.svc.Cleanup(10); again.Videos != 0 {
		t.Fatalf("cleaned twice: %+v", again)
	}
}

func TestCleanupPreviewDeletesNothing(t *testing.T) {
	e := setup(t)
	id, _, total := rendered(t, e)
	r, _ := e.st.LatestRender(id, "render")
	e.age(11)
	res, err := e.svc.CleanupPreview(10)
	if err != nil || res.Videos != 1 || res.Bytes != total {
		t.Fatalf("%+v %v", res, err)
	}
	if !exists(r.MP4Path) {
		t.Fatal("preview deleted the mp4")
	}
	if v, _ := e.st.GetVideo(id); !v.CleanedAt.IsZero() {
		t.Fatal("preview marked cleaned")
	}
}

func TestCleanupSkipsRecentAndBusy(t *testing.T) {
	e := setup(t)
	id, _, _ := rendered(t, e)
	e.age(5)
	if res, _ := e.svc.Cleanup(10); res.Videos != 0 {
		t.Fatalf("recent cleaned: %+v", res)
	}
	e.age(11)
	e.st.SetStatus(id, store.StatusRendering, "")
	e.age(12) // SetStatus bumped updated_at to the real now
	if res, _ := e.svc.Cleanup(10); res.Videos != 0 {
		t.Fatalf("busy cleaned: %+v", res)
	}
}

func TestCleanupRejectsBadDays(t *testing.T) {
	e := setup(t)
	id, _, _ := rendered(t, e)
	r, _ := e.st.LatestRender(id, "render")
	e.age(30)
	for _, days := range []int{0, -1} {
		if _, err := e.svc.Cleanup(days); err == nil || !strings.Contains(err.Error(), "Số ngày") {
			t.Fatalf("days %d: %v", days, err)
		}
	}
	if !exists(r.MP4Path) {
		t.Fatal("deleted on bad days")
	}
}

func TestRenderClearsCleaned(t *testing.T) {
	e := setup(t)
	id, _, _ := rendered(t, e)
	e.age(11)
	e.svc.Cleanup(10)
	e.svc.now = time.Now
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	if d, _ := e.svc.Detail(id); d.Video.Cleaned || d.Renders[0].Missing {
		t.Fatalf("after render: %+v %+v", d.Video, d.Renders[0])
	}
	e.age(11)
	if res, _ := e.svc.Cleanup(10); res.Videos != 1 {
		t.Fatalf("re-rendered video not cleaned again: %+v", res)
	}
}

func TestAutoCleanupRespectsSwitch(t *testing.T) {
	e := setup(t)
	id, _, _ := rendered(t, e)
	r, _ := e.st.LatestRender(id, "render")
	e.age(11)
	e.set.CleanupDays = 10
	e.svc.AutoCleanup()
	if !exists(r.MP4Path) {
		t.Fatal("auto off but cleaned")
	}
	e.set.CleanupAuto = true
	e.svc.AutoCleanup()
	if exists(r.MP4Path) {
		t.Fatal("auto on but not cleaned")
	}
	n := 0
	for _, s := range e.notifs {
		if strings.HasPrefix(s, "Đã dọn dung lượng|") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("notifs %v", e.notifs)
	}
}

func TestFormatBytes(t *testing.T) {
	for n, want := range map[int64]string{0: "0 MB", 450 << 20: "450 MB", 2900 << 20: "2.8 GB"} {
		if got := FormatBytes(n); got != want {
			t.Fatalf("%d: %q want %q", n, got, want)
		}
	}
}
