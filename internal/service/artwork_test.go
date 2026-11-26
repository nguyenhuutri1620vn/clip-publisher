package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"clip-publisher/internal/store"
)

// drawnVideo creates a video whose script uses the new drawings ngai_do (slides a, b) and co_moi.
func drawnVideo(t *testing.T) (*env, int64, string) {
	t.Helper()
	e := setup(t)
	argv := withArtwork(t, e)
	t.Setenv("FAKE_CLAUDE_REPLY", replyArt(t, e.dir, "art.json", artScript,
		artSpec("ngai_do", "throne", "a", "b"), artSpec("co_moi", "", "a")))
	id := e.create(t)
	if v, _ := e.st.GetVideo(id); v.Status != store.StatusScriptReview {
		t.Fatalf("%+v", v)
	}
	return e, id, argv
}

func TestRedrawCreatesNewNameAndVersion(t *testing.T) {
	e, id, argv := drawnVideo(t)
	dir := e.artDir(t, id)
	old, _ := os.ReadFile(filepath.Join(dir, "ngai_do.json"))
	if err := e.svc.RedrawArtwork(id, "ngai_do", "to hơn"); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.CurrentVersion != 2 || v.Status != store.StatusScriptReview {
		t.Fatalf("%+v", v)
	}
	if again, _ := os.ReadFile(filepath.Join(dir, "ngai_do.json")); string(again) != string(old) {
		t.Fatal("old drawing changed")
	}
	if _, err := os.Stat(filepath.Join(dir, "ngai_do_2.json")); err != nil {
		t.Fatal("no ngai_do_2.json")
	}
	sc, _ := currentScript(t, e, id)
	if strings.Join(sc.ArtworkSlides("ngai_do_2"), ",") != "a,b" || len(sc.ArtworkSlides("ngai_do")) != 0 {
		t.Fatal("new version does not name ngai_do_2 everywhere")
	}
	vs, _ := e.st.ListVersions(id)
	if vs[len(vs)-1].Author != "manual" || vs[len(vs)-1].Summary != "Vẽ lại hình Hình ngai_do" {
		t.Fatalf("%+v", vs[len(vs)-1])
	}
	b, _ := os.ReadFile(argv)
	if strings.Count(string(b), "draw|") != 3 {
		t.Fatalf("draw calls: %s", b)
	}
}

func TestRedrawPromptHasFeedbackAndPrevious(t *testing.T) {
	e, id, _ := drawnVideo(t)
	prompts := filepath.Join(e.dir, "art-prompts")
	t.Setenv("FAKE_ART_LOG", prompts)
	if err := e.svc.RedrawArtwork(id, "ngai_do", "to hơn, màu đỏ"); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	entries, _ := os.ReadDir(prompts)
	if len(entries) == 0 {
		t.Fatal("no prompt logged")
	}
	p, _ := os.ReadFile(filepath.Join(prompts, entries[0].Name()))
	for _, want := range []string{"to hơn, màu đỏ", "PREVIOUS DRAWING", "brief ngai_do", "ngai_do_2"} {
		if !strings.Contains(string(p), want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
}

func TestRedrawOfRedrawIsX3(t *testing.T) {
	e, id, _ := drawnVideo(t)
	if err := e.svc.RedrawArtwork(id, "ngai_do", ""); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	if err := e.svc.RedrawArtwork(id, "ngai_do_2", ""); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	sc, _ := currentScript(t, e, id)
	if len(sc.ArtworkSlides("ngai_do_3")) != 2 {
		t.Fatal("second redraw is not ngai_do_3")
	}
	if _, err := os.Stat(filepath.Join(e.artDir(t, id), "ngai_do_2.json")); err != nil {
		t.Fatal("ngai_do_2 removed")
	}
}

func TestRedrawFailureNoVersion(t *testing.T) {
	e, id, _ := drawnVideo(t)
	t.Setenv("FAKE_ART_MODE", "always_bad")
	if err := e.svc.RedrawArtwork(id, "ngai_do", ""); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.CurrentVersion != 1 || v.Status != store.StatusScriptReview {
		t.Fatalf("%+v", v)
	}
	d, _ := e.svc.Detail(id)
	var failed []string
	for _, a := range d.Slides[0].Artwork {
		if a.Failed {
			failed = append(failed, a.Name+": "+a.Reason)
		}
	}
	if len(failed) != 1 || !strings.Contains(failed[0], "ngai_do_2: Hình vẫn lỗi") {
		t.Fatalf("failed entries %v", failed)
	}
}

func TestRedrawRefusedWhileBusy(t *testing.T) {
	e, id, _ := drawnVideo(t)
	for _, st := range []store.Status{store.StatusRendering, store.StatusGeneratingScript, store.StatusDrawingArtwork, store.StatusDraft} {
		e.st.SetStatus(id, st, "")
		if err := e.svc.RedrawArtwork(id, "ngai_do", ""); err == nil || err.Error() != "Video đang bận, thử lại sau" {
			t.Fatalf("%s: %v", st, err)
		}
	}
	e.svc.WaitIdle()
	if v, _ := e.st.GetVideo(id); v.CurrentVersion != 1 {
		t.Fatal("version saved while busy")
	}
	e.st.SetStatus(id, store.StatusReady, "")
	if err := e.svc.RedrawArtwork(id, "khong_co", ""); err == nil {
		t.Fatal("unknown name accepted")
	}
}

func TestSlideArtworkDTO(t *testing.T) {
	e, id, _ := drawnVideo(t)
	d, err := e.svc.Detail(id)
	if err != nil {
		t.Fatal(err)
	}
	a := d.Slides[0].Artwork
	if len(a) != 2 || a[0].Name != "ngai_do" || a[0].Title != "Hình ngai_do" || a[0].Failed ||
		!strings.HasSuffix(a[0].PreviewURL, "/artwork/ngai_do.png") || a[1].Name != "co_moi" {
		t.Fatalf("%+v", a)
	}
	if b := d.Slides[1].Artwork; len(b) != 1 || b[0].Name != "ngai_do" {
		t.Fatalf("%+v", b)
	}
}

func TestSlideArtworkDTOShowsFallback(t *testing.T) {
	e := setup(t)
	withArtwork(t, e)
	t.Setenv("FAKE_ART_MODE", "always_bad")
	t.Setenv("FAKE_CLAUDE_REPLY", replyArt(t, e.dir, "art.json", artScript, artSpec("ngai_do", "throne", "a", "b")))
	id := e.create(t)
	d, _ := e.svc.Detail(id)
	a := d.Slides[1].Artwork
	if len(a) != 1 || !a[0].Failed || a[0].Name != "ngai_do" || !strings.Contains(a[0].Reason, "lỗi") {
		t.Fatalf("%+v", a)
	}
}
