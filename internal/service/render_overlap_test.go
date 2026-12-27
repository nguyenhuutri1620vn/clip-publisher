package service

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"clip-publisher/internal/store"
	"clip-publisher/internal/workspace"
)

const overlapScript = `{"schema_version":"2.6","title":"Nỏ thần","sources":["Lĩnh Nam chích quái [CẦN KIỂM TRA: trang]"],
"shots":{"san":{"scene":{"layers":[]}}},
"slides":[{"id":"a","title":"A","narration":"Lời A","shot":"san","moves":[{"actor":"camera","at":0.2,"for":6.2,"to":{"scale":0.9}}]},
{"id":"b","title":"B","narration":"Lời B","shot":"san","claim":true,"source":0,"moves":[{"actor":"camera","at":0.3,"for":3,"to":{"scale":1}}]}]}`

const overlapErr = `ERROR {script} › slides[1].moves[0]: moves of "camera" in shot "san" overlap on scale: starts at 0.2s and 4.3s`

func setupOverlap(t *testing.T) (*env, int64) {
	t.Helper()
	e := setup(t)
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "overlap.json", overlapScript, "Đã tạo script"))
	id := e.create(t)
	t.Setenv("FAKE_MV_ERR", overlapErr)
	return e, id
}

// The real voices are shorter than the script's camera move: the app shortens the move in a new
// version and finishes the render, without the owner pressing anything.
func TestRenderTrimsOverlappingMoves(t *testing.T) {
	e, id := setupOverlap(t)
	t.Setenv("FAKE_MV_ERR_ONCE", filepath.Join(e.dir, "failed-once"))
	before, _ := e.st.GetVersion(id, 1)
	old, _ := os.ReadFile(before.ScriptPath)
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusReady || v.CurrentVersion != 2 {
		t.Fatalf("%+v", v)
	}
	ver, _ := e.st.GetVersion(id, 2)
	if ver.Author != "auto" || !strings.Contains(ver.Summary, "a") {
		t.Fatalf("%+v", ver)
	}
	script, _ := os.ReadFile(ver.ScriptPath)
	if !strings.Contains(string(script), `"for": 4.05`) || !strings.Contains(string(script), "[CẦN KIỂM TRA") {
		t.Fatalf("%s", script)
	}
	if now, _ := os.ReadFile(before.ScriptPath); string(now) != string(old) {
		t.Fatal("version 1 was overwritten")
	}
	rs, _ := e.st.ListRenders(id)
	if len(rs) != 2 || rs[0].State != "DONE" || rs[0].Version != 2 || rs[1].State != "FAILED" || rs[1].Version != 1 ||
		rs[0].MP4Path != workspace.RenderMP4Path(e.ws.VideoDir(v.Slug), 2, rs[0].ID) {
		t.Fatalf("%+v", rs)
	}
	if j, _ := e.st.LastJob(id); j.State != "DONE" {
		t.Fatalf("%+v", j)
	}
}

// One automatic repair per render: when the errors stay, the render fails and says why.
func TestRenderTrimsOnlyOnce(t *testing.T) {
	e, id := setupOverlap(t)
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusFailed || !strings.Contains(v.StatusDetail, "overlap on scale") || v.CurrentVersion != 2 {
		t.Fatalf("%+v", v)
	}
	if rs, _ := e.st.ListRenders(id); len(rs) != 2 {
		t.Fatalf("%+v", rs)
	}
}

// A trimmed script that no longer validates is not saved.
func TestRenderKeepsVersionWhenTrimIsInvalid(t *testing.T) {
	e, id := setupOverlap(t)
	t.Setenv("FAKE_VALIDATE_OUT", "ERROR {script} › slides[0].id: bad")
	t.Setenv("FAKE_VALIDATE_EXIT", "3")
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusFailed || v.CurrentVersion != 1 {
		t.Fatalf("%+v", v)
	}
}
