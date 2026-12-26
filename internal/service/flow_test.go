package service

import (
	"bytes"
	"log/slog"
	"os"
	"strings"
	"sync"
	"testing"

	"clip-publisher/internal/store"
)

// syncBuf is a goroutine-safe log sink.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuf) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// The owner's whole path with fake tools: Claude writes the script, the owner edits a slide,
// previews the frames, renders, and gets a checked, playable video; every job is in the app log.
func TestFlowCreateEditPreviewRender(t *testing.T) {
	e := setup(t)
	var logs syncBuf
	e.svc.d.Log = slog.New(slog.NewTextHandler(&logs, nil))

	id := e.create(t)
	if v, _ := e.st.GetVideo(id); v.Status != store.StatusScriptReview || v.CurrentVersion != 1 {
		t.Fatalf("after create: %+v", v)
	}

	if err := e.svc.EditSlideText(id, "a", "Nỏ thần", "Cổ Loa", "Lời A đã sửa"); err != nil {
		t.Fatal(err)
	}
	if v, _ := e.st.GetVideo(id); v.CurrentVersion != 2 {
		t.Fatalf("edit did not make v2: %+v", v)
	}

	if err := e.svc.Preview(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	d, _ := e.svc.Detail(id)
	if d.Slides[0].PreviewURL == "" || d.Video.Status != "SCRIPT_REVIEW" {
		t.Fatalf("after preview: %+v", d.Video)
	}

	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	d, _ = e.svc.Detail(id)
	if d.Video.Status != "READY" {
		t.Fatalf("after render: %+v", d.Video)
	}
	var full []RenderDTO
	for _, r := range d.Renders {
		if r.Kind == "render" {
			full = append(full, r)
		}
	}
	if len(full) != 1 || full[0].Version != 2 || full[0].State != "DONE" || len(full[0].Checks) != 0 {
		t.Fatalf("renders %+v", d.Renders)
	}
	r, _ := e.st.LatestRender(id, "render")
	if _, err := os.Stat(r.MP4Path); err != nil {
		t.Fatalf("mp4 missing: %v", err)
	}

	got := logs.String()
	for _, want := range []string{"kind=script state=DONE", "kind=preview state=DONE", "kind=render state=DONE"} {
		if !strings.Contains(got, want) {
			t.Errorf("app log lacks %q:\n%s", want, got)
		}
	}
}
