package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"clip-publisher/internal/store"
	"clip-publisher/internal/workspace"
)

const valid3D = `{"schema_version": "3d-1.0", "title": "Cổ Loa", "sources": ["Toàn thư"], "slides": [
 {"id": "a", "title": "Cổ Loa", "narration": "Lời A", "camera": {"move": "orbit"}, "objects": [{"type": "citadel"}]},
 {"id": "b", "title": "Nỏ thần", "narration": "Lời B", "claim": true, "objects": [{"type": "drum"}]}]}`

// setup3D adds a make-video-3d checkout whose python is the fake, wrapped to log each call.
func setup3D(t *testing.T) (*env, string) {
	e := setup(t)
	repo := filepath.Join(e.dir, "mv3")
	os.MkdirAll(filepath.Join(repo, "docs"), 0o755)
	os.WriteFile(filepath.Join(repo, "docs", "contract.md"), []byte("# CONTRACT 3D\nobjects: citadel, drum\n"), 0o644)
	os.MkdirAll(filepath.Join(repo, "examples", "co_loa_3d"), 0o755)
	os.WriteFile(filepath.Join(repo, "examples", "co_loa_3d", "script.json"), []byte(valid3D), 0o644)
	calls := filepath.Join(e.dir, "py3d.log")
	wrapper := filepath.Join(e.dir, "py3d.sh")
	os.WriteFile(wrapper, []byte("#!/bin/sh\necho \"$*\" >> '"+calls+"'\nexec '"+fakes("fake_python.sh")+"' \"$@\"\n"), 0o755)
	e.set.Video3DRepo, e.set.Video3DPython = repo, wrapper
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "ok3d.json", valid3D, "Đã tạo script 3D"))
	return e, calls
}

func TestCreate3DUsesTheThreeDContractAndRenderer(t *testing.T) {
	e, calls := setup3D(t)
	log := filepath.Join(e.dir, "prompt")
	t.Setenv("FAKE_CLAUDE_LOG", log)
	id, err := e.svc.CreateFromText3D("CẢNH 1\nChữ trên hình: Cổ Loa\nLời đọc: Lời A", "", "")
	if err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusScriptReview {
		t.Fatalf("%+v", v)
	}
	prompt, _ := os.ReadFile(log + ".1")
	for _, want := range []string{"make-video-3d", "# CONTRACT 3D", `"3d-1.0"`} {
		if !strings.Contains(string(prompt), want) {
			t.Fatalf("prompt lacks %q", want)
		}
	}
	if strings.Contains(string(prompt), "ARTWORK CATALOG") || strings.Contains(string(prompt), `"schema_version": "2.6"`) {
		t.Fatal("3D prompt must not carry the 2D rules")
	}
	d, err := e.svc.Detail(id)
	if err != nil || d.Engine != "3d" || len(d.Slides) != 2 || !d.Slides[1].Claim {
		t.Fatalf("%+v %v", d, err)
	}
	b, _ := os.ReadFile(calls)
	if !strings.Contains(string(b), "-m scene3d validate") {
		t.Fatalf("validate did not go through make-video-3d's python: %q", b)
	}

	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ = e.st.GetVideo(id)
	if v.Status != store.StatusReady {
		t.Fatalf("%+v", v)
	}
	b, _ = os.ReadFile(calls)
	if !strings.Contains(string(b), "tools/make_video.py --script") {
		t.Fatalf("render did not go through make-video-3d: %q", b)
	}
}

func TestChatOn3DKeepsTheEngine(t *testing.T) {
	e, _ := setup3D(t)
	id, err := e.svc.CreateFromText3D("CẢNH 1\nLời đọc: Lời A", "", "")
	if err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	log := filepath.Join(e.dir, "chat-prompt")
	t.Setenv("FAKE_CLAUDE_LOG", log)
	if err := e.svc.Chat(id, "đổi camera cảnh a"); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	prompt, _ := os.ReadFile(log + ".1")
	if !strings.Contains(string(prompt), "# CONTRACT 3D") || !strings.Contains(string(prompt), "make-video-3d") {
		t.Fatalf("chat on a 3D video must use the 3D contract")
	}
}

func Test2DVideoStays2D(t *testing.T) {
	e, calls := setup3D(t)
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "ok2d.json", validScript, "Đã tạo script"))
	id := e.create(t)
	d, _ := e.svc.Detail(id)
	if d.Engine != "2d" {
		t.Fatalf("engine %q", d.Engine)
	}
	if b, _ := os.ReadFile(calls); len(b) != 0 {
		t.Fatalf("a 2D video called make-video-3d: %q", b)
	}
}

const validLinked = `{"schema_version": "3d-2.0", "title": "Đêm tập kích", "sources": ["Toàn thư"], "slides": [
 {"id": "a", "title": "Khai hoả", "narration": "Lời A", "place": "camp", "cast": [{"role": "general"}, {"role": "soldier", "action": "shoot", "count": 3}],
  "link": {"type": "projectile", "by": "soldier", "to": "flag", "why": "phát súng mở màn"}},
 {"id": "b", "narration": "Lời B", "claim": true, "place": "battlefield", "props": [{"type": "flag"}]}]}`

// setupLinked is setup3D with a make-video-3d that knows linked films.
func setupLinked(t *testing.T) *env {
	e, _ := setup3D(t)
	repo := e.set.Video3DRepo
	os.WriteFile(filepath.Join(repo, "docs", "contract-3d-2.md"), []byte("# CONTRACT LINKED\nplaces: camp\n"), 0o644)
	os.MkdirAll(filepath.Join(repo, "examples", "bach_dang"), 0o755)
	os.WriteFile(filepath.Join(repo, "examples", "bach_dang", "script.json"), []byte(validLinked), 0o644)
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "oklinked.json", validLinked, "Đã tạo phim 3D"))
	return e
}

func TestNew3DVideosAreLinkedFilms(t *testing.T) {
	e := setupLinked(t)
	log := filepath.Join(e.dir, "prompt")
	t.Setenv("FAKE_CLAUDE_LOG", log)
	id, err := e.svc.CreateFromText3D("CẢNH 1\nLời đọc: Lời A", "", "")
	if err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	b, _ := os.ReadFile(log + ".1")
	prompt := string(b)
	if !strings.Contains(prompt, "# CONTRACT LINKED") || !strings.Contains(prompt, "projectile") || !strings.Contains(prompt, "Đêm tập kích") {
		t.Fatal("a new 3D video must be written by the linked contract, rules and example")
	}
	if strings.Contains(prompt, "# CONTRACT 3D") || strings.Contains(prompt, `"type": "citadel"`) {
		t.Fatal("the 3d-1.0 contract and example must stay out")
	}
	d, err := e.svc.Detail(id)
	if err != nil || d.Engine != "3d" || len(d.Slides) != 2 {
		t.Fatalf("%+v %v", d, err)
	}
	a := d.Slides[0]
	if a.Link == nil || a.Link.Type != "projectile" || a.Link.Why != "phát súng mở màn" || d.Slides[1].Link != nil {
		t.Fatalf("link %+v %+v", a.Link, d.Slides[1].Link)
	}
	if a.SceneSummary != "camp · general, soldier ×3" || d.Slides[1].SceneSummary != "battlefield · flag" {
		t.Fatalf("summary %q %q", a.SceneSummary, d.Slides[1].SceneSummary)
	}
	if a.LinkURL != "" {
		t.Fatalf("no preview yet: %q", a.LinkURL)
	}
	v, _ := e.st.GetVideo(id)
	slides := filepath.Join(filepath.Dir(workspace.PreviewMP4Path(e.svc.videoDir(v), v.CurrentVersion)), "slides")
	os.MkdirAll(slides, 0o755)
	os.WriteFile(filepath.Join(slides, "01-link.png"), []byte("x"), 0o644)
	if d, _ = e.svc.Detail(id); !strings.Contains(d.Slides[0].LinkURL, "01-link.png") {
		t.Fatalf("link preview %q", d.Slides[0].LinkURL)
	}
}

func TestChatOnAnOlder3DScriptKeepsItsSchema(t *testing.T) {
	e, _ := setup3D(t)
	id, err := e.svc.CreateFromText3D("CẢNH 1\nLời đọc: Lời A", "", "") // written before make-video-3d knew linked films
	if err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	repo := e.set.Video3DRepo
	os.WriteFile(filepath.Join(repo, "docs", "contract-3d-2.md"), []byte("# CONTRACT LINKED\n"), 0o644)
	log := filepath.Join(e.dir, "chat-prompt")
	t.Setenv("FAKE_CLAUDE_LOG", log)
	if err := e.svc.Chat(id, "đổi camera cảnh a"); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	b, _ := os.ReadFile(log + ".1")
	if !strings.Contains(string(b), "# CONTRACT 3D") || strings.Contains(string(b), "# CONTRACT LINKED") {
		t.Fatal("an edit keeps the schema of the script it edits")
	}
}
