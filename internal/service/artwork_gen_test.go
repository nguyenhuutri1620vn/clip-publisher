package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"clip-publisher/internal/artgen"
	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/store"
)

const artScript = `{"schema_version":"2.5","title":"Ngai vàng","sources":["Nguồn"],
"slides":[
 {"id":"a","title":"A","narration":"Lời A","scene":{"layers":[{"type":"artwork","name":"ngai_do","x":540,"y":1100},{"type":"artwork","name":"co_moi","x":200,"y":900}]}},
 {"id":"b","title":"B","narration":"Lời B","scene":{"layers":[{"type":"artwork","name":"ngai_do","x":540,"y":1100}]}}]}`

func artSpec(name, fallback string, slides ...string) map[string]any {
	m := map[string]any{"name": name, "title": "Hình " + name, "brief": "brief " + name, "slides": slides}
	if fallback != "" {
		m["fallback"] = fallback
	} else {
		m["fallback"] = nil
	}
	return m
}

func replyArt(t *testing.T, dir, name, script string, specs ...map[string]any) string {
	t.Helper()
	inner, _ := json.Marshal(map[string]any{
		"script":      json.RawMessage(script),
		"notes":       map[string]any{"slides": map[string]any{"a": map[string]string{"note": "Ghi chú.", "time_hint": "0:00 – 0:04"}}},
		"summary":     "Đã tạo script",
		"new_artwork": specs,
	})
	outer, _ := json.Marshal(map[string]any{"type": "result", "is_error": false, "result": string(inner)})
	p := filepath.Join(dir, name)
	os.WriteFile(p, outer, 0o644)
	return p
}

// withArtwork gives the fake make-video-free an artwork contract and library, routes Claude calls
// through the router fake and records drawing calls.
func withArtwork(t *testing.T, e *env) (argv string) {
	t.Helper()
	repo := e.set.VideoRepo
	os.WriteFile(filepath.Join(repo, "docs", "raw_requirement.md"),
		[]byte("## 6. Data Contracts\nC\n## 7. CLI\n## Appendix A — x\n**A.6 Artwork files.** A6\n**A.7 Kit.**\n## Appendix B — y\n"), 0o644)
	os.WriteFile(filepath.Join(repo, "docs", "artwork-guide.md"), []byte("# guide\n"), 0o644)
	lib := filepath.Join(repo, "themes", "son_mai", "artwork")
	os.MkdirAll(lib, 0o755)
	os.WriteFile(filepath.Join(repo, "themes", "son_mai", "theme.json"), []byte(`{"palette":{"gold":"#fff"}}`), 0o644)
	os.WriteFile(filepath.Join(lib, "throne.json"), []byte(`{"artwork":"1","title":"Ngai","description":"Ngai vàng","parts":[]}`), 0o644)
	e.set.ClaudeBin = fakes("fake_claude_router.sh")
	e.set.MaxNewArtwork = 8
	argv = filepath.Join(e.dir, "art-argv.txt")
	t.Setenv("FAKE_ART_ARGV", argv)
	t.Setenv("FAKE_ART_STATE", filepath.Join(e.dir, "art-state"))
	return argv
}

func drawCalls(argv string) int {
	b, _ := os.ReadFile(argv)
	return strings.Count(string(b), "draw|")
}

func (e *env) artDir(t *testing.T, id int64) string {
	v, _ := e.st.GetVideo(id)
	return filepath.Join(e.ws.VideoDir(v.Slug), "artwork")
}

func currentScript(t *testing.T, e *env, id int64) (*scriptmodel.Script, scriptmodel.Notes) {
	t.Helper()
	v, _ := e.st.GetVideo(id)
	raw, sc, notes, err := e.svc.current(v)
	if err != nil || raw == nil {
		t.Fatalf("current: %v", err)
	}
	return sc, notes
}

func TestCreateDrawsNewArtwork(t *testing.T) {
	e := setup(t)
	argv := withArtwork(t, e)
	t.Setenv("FAKE_CLAUDE_REPLY", replyArt(t, e.dir, "art.json", artScript,
		artSpec("ngai_do", "throne", "a", "b"), artSpec("co_moi", "", "a")))
	id := e.create(t)
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusScriptReview || v.CurrentVersion != 1 {
		t.Fatalf("%+v", v)
	}
	dir := e.artDir(t, id)
	for _, n := range []string{"ngai_do.json", "ngai_do.png", "co_moi.json"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Fatalf("missing %s", n)
		}
	}
	if n := drawCalls(argv); n != 2 {
		t.Fatalf("%d drawing calls", n)
	}
	sc, _ := currentScript(t, e, id)
	if strings.Join(sc.ArtworkSlides("ngai_do"), ",") != "a,b" {
		t.Fatal("script lost the new artwork")
	}
}

func TestRepairRoundDoesNotRedraw(t *testing.T) {
	e := setup(t)
	argv := withArtwork(t, e)
	t.Setenv("FAKE_VALIDATE_FAIL_ONCE", filepath.Join(e.dir, "failed-once"))
	t.Setenv("FAKE_CLAUDE_REPLY", replyArt(t, e.dir, "art.json", artScript,
		artSpec("ngai_do", "throne", "a", "b"), artSpec("co_moi", "", "a")))
	id := e.create(t)
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusScriptReview {
		t.Fatalf("%+v", v)
	}
	if n := drawCalls(argv); n != 2 {
		t.Fatalf("%d drawing calls over two rounds", n)
	}
}

func TestRepairRoundKeepsFallbackWithoutRedraw(t *testing.T) {
	e := setup(t)
	argv := withArtwork(t, e)
	t.Setenv("FAKE_ART_MODE", "always_bad")
	t.Setenv("FAKE_VALIDATE_FAIL_ONCE", filepath.Join(e.dir, "failed-once"))
	t.Setenv("FAKE_CLAUDE_REPLY", replyArt(t, e.dir, "art.json", artScript, artSpec("ngai_do", "throne", "a", "b")))
	id := e.create(t)
	if n := drawCalls(argv); n != 4 { // one spec, 1 + 3 repairs, in the first round only
		t.Fatalf("%d drawing calls", n)
	}
	sc, _ := currentScript(t, e, id)
	if len(sc.ArtworkSlides("ngai_do")) != 0 || len(sc.ArtworkSlides("throne")) != 2 {
		t.Fatal("fallback not applied in the second round")
	}
}

func TestBadSpecsDropped(t *testing.T) {
	e := setup(t)
	argv := withArtwork(t, e)
	t.Setenv("FAKE_CLAUDE_REPLY", replyArt(t, e.dir, "art.json", artScript,
		artSpec("throne", "", "a"), artSpec("Bad Name", "", "a"), artSpec("ngai_do", "", "a"), artSpec("ngai_do", "", "b")))
	id := e.create(t)
	if n := drawCalls(argv); n != 1 {
		t.Fatalf("%d drawing calls", n)
	}
	dir := e.artDir(t, id)
	if _, err := os.Stat(filepath.Join(dir, "throne.json")); err == nil {
		t.Fatal("theme name drawn into the video")
	}
	entries, _ := os.ReadDir(dir)
	for _, en := range entries {
		if strings.Contains(en.Name(), "Bad") {
			t.Fatalf("bad name drawn: %s", en.Name())
		}
	}
}

func TestExistingFileCountsAsDrawn(t *testing.T) {
	e := setup(t)
	argv := withArtwork(t, e)
	t.Setenv("FAKE_CLAUDE_REPLY", replyArt(t, e.dir, "art.json", artScript, artSpec("ngai_do", "", "a")))
	id := e.create(t)
	before, _ := os.ReadFile(filepath.Join(e.artDir(t, id), "ngai_do.json"))
	if err := e.svc.Chat(id, "sửa cảnh a"); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	if n := drawCalls(argv); n != 1 {
		t.Fatalf("%d drawing calls", n)
	}
	after, _ := os.ReadFile(filepath.Join(e.artDir(t, id), "ngai_do.json"))
	if string(before) != string(after) {
		t.Fatal("drawing rewritten")
	}
}

func TestCancelWhileDrawing(t *testing.T) {
	e := setup(t)
	withArtwork(t, e)
	t.Setenv("FAKE_ART_SLEEP", "5")
	t.Setenv("FAKE_CLAUDE_REPLY", replyArt(t, e.dir, "art.json", artScript, artSpec("ngai_do", "throne", "a")))
	id, err := e.svc.CreateFromText("CẢNH 1\nChữ trên hình: Ngai\nLời đọc: A", "", "")
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		v, _ := e.st.GetVideo(id)
		if v.Status == store.StatusDrawingArtwork {
			if !strings.HasPrefix(v.StatusDetail, "Đang vẽ hình") {
				t.Fatalf("detail %q", v.StatusDetail)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("never drawing: %+v", v)
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	if err := e.svc.Cancel(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusFailed || v.StatusDetail != "Đã huỷ: Tạo script" || v.CurrentVersion != 0 {
		t.Fatalf("%+v", v)
	}
	entries, _ := os.ReadDir(e.artDir(t, id))
	for _, en := range entries {
		if en.Name() != artgen.TmpDir {
			t.Fatalf("left %s", en.Name())
		}
	}
	tmp, _ := os.ReadDir(filepath.Join(e.artDir(t, id), artgen.TmpDir))
	if len(tmp) != 0 {
		t.Fatalf(".tmp left %v", tmp)
	}
}

func TestFallbackNoteSaved(t *testing.T) {
	e := setup(t)
	withArtwork(t, e)
	t.Setenv("FAKE_ART_MODE", "always_bad")
	t.Setenv("FAKE_CLAUDE_REPLY", replyArt(t, e.dir, "art.json", artScript,
		artSpec("ngai_do", "throne", "a", "b"), artSpec("co_moi", "", "a")))
	id := e.create(t)
	sc, notes := currentScript(t, e, id)
	if len(sc.ArtworkSlides("throne")) != 2 || len(sc.ArtworkSlides("co_moi")) != 0 {
		t.Fatal("fallbacks not applied")
	}
	if notes.Slides["a"].Note != `Ghi chú. Không vẽ được hình mới "Hình ngai_do", đang dùng throne Không vẽ được hình mới "Hình co_moi", đã bỏ hình này` {
		t.Fatalf("a: %q", notes.Slides["a"].Note)
	}
	if notes.Slides["b"].Note != `Không vẽ được hình mới "Hình ngai_do", đang dùng throne` {
		t.Fatalf("b: %q", notes.Slides["b"].Note)
	}
}

func TestOverLimitUsesFallback(t *testing.T) {
	e := setup(t)
	argv := withArtwork(t, e)
	e.set.MaxNewArtwork = 1
	t.Setenv("FAKE_CLAUDE_REPLY", replyArt(t, e.dir, "art.json", artScript,
		artSpec("ngai_do", "throne", "a", "b"), artSpec("co_moi", "", "a")))
	id := e.create(t)
	if n := drawCalls(argv); n != 1 {
		t.Fatalf("%d drawing calls", n)
	}
	sc, notes := currentScript(t, e, id)
	if len(sc.ArtworkSlides("co_moi")) != 0 || !strings.Contains(notes.Slides["a"].Note, `"Hình co_moi", đã bỏ hình này`) {
		t.Fatal("over-limit artwork not dropped with a note")
	}
}

// Before make-video-free M14 a script cannot use a video's own drawings: nothing is drawn, the
// declared drawings fall back to their catalog item, and Claude is told to use the catalog only.
func TestCreateWithoutArtworkDirDrawsNothing(t *testing.T) {
	e := setup(t)
	argv := withArtwork(t, e)
	t.Setenv("FAKE_NO_ARTWORK_DIR", "1")
	t.Setenv("FAKE_CLAUDE_REPLY", replyArt(t, e.dir, "art.json", artScript,
		artSpec("ngai_do", "throne", "a", "b")))
	id := e.create(t)
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusScriptReview {
		t.Fatalf("%+v", v)
	}
	if n := drawCalls(argv); n != 0 {
		t.Fatalf("%d drawing calls", n)
	}
	if _, err := os.Stat(e.artDir(t, id)); !os.IsNotExist(err) {
		t.Fatalf("artwork folder made: %v", err)
	}
	sc, _ := currentScript(t, e, id)
	if len(sc.ArtworkSlides("ngai_do")) != 0 || strings.Join(sc.ArtworkSlides("throne"), ",") != "a,b" {
		t.Fatal("declared drawing did not fall back to the catalog item")
	}
	if err := e.svc.RedrawArtwork(id, "ngai_do", ""); err == nil || !strings.Contains(err.Error(), "M14") {
		t.Fatalf("redraw allowed: %v", err)
	}
}
