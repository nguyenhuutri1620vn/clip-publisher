package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"clip-publisher/internal/store"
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
