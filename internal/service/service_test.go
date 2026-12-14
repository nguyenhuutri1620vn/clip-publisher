package service

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/pipeline"
	"clip-publisher/internal/runner"
	"clip-publisher/internal/store"
	"clip-publisher/internal/workspace"
)

func fakes(name string) string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "testdata", "fakes", name)
}

const validScript = `{"schema_version":"2.2","title":"Nỏ thần","sources":["Lĩnh Nam chích quái [CẦN KIỂM TRA: trang]"],
"slides":[{"id":"a","title":"A","subtitle":"sa","narration":"Lời A"},{"id":"b","title":"B","subtitle":"sb","narration":"Lời B","claim":true,"source":0}]}`

type env struct {
	svc         *Service
	st          *store.Store
	ws          *workspace.Workspace
	dir         string
	mu          sync.Mutex
	events      []string
	notifs      []string
	trashed     []string
	set         *config.Settings
	probe       []string // what the fake posting check reports
	awakeStarts int      // times the fake KeepAwake was started
	awakeOn     bool     // the fake KeepAwake is holding
}

func (e *env) eventCount(name string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, ev := range e.events {
		if ev == name {
			n++
		}
	}
	return n
}

func reply(t *testing.T, dir, name, script, summary string) string {
	t.Helper()
	inner, _ := json.Marshal(map[string]any{
		"script":  json.RawMessage(script),
		"notes":   map[string]any{"slides": map[string]any{"a": map[string]string{"note": "cần ảnh thật", "time_hint": "0:00 – 0:04"}}},
		"summary": summary,
	})
	outer, _ := json.Marshal(map[string]any{"type": "result", "is_error": false, "result": string(inner)})
	p := filepath.Join(dir, name)
	os.WriteFile(p, outer, 0o644)
	return p
}

func setup(t *testing.T) *env {
	t.Helper()
	root := t.TempDir()
	video := filepath.Join(root, "mvf")
	voice := filepath.Join(root, "mvo")
	os.MkdirAll(filepath.Join(video, "docs"), 0o755)
	os.WriteFile(filepath.Join(video, "docs", "raw_requirement.md"),
		[]byte("## 6. Data Contracts\nC\n## 7. CLI\n## Appendix A — x\nA\n## Appendix B — y\n"), 0o644)
	os.MkdirAll(filepath.Join(video, "examples", "hai_ba_trung"), 0o755)
	os.WriteFile(filepath.Join(video, "examples", "hai_ba_trung", "script.json"), []byte(validScript), 0o644)
	os.MkdirAll(filepath.Join(voice, "voices"), 0o755)
	os.WriteFile(filepath.Join(voice, "voices", "narrator_mid.json"), []byte("{}"), 0o644)

	ws, err := workspace.New(filepath.Join(root, "ws"))
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(ws.Root, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	settings := config.Settings{
		VideoRepo: video, VoiceRepo: voice, VideoPython: fakes("fake_python.sh"), VoiceBin: "/bin/echo",
		ClaudeBin: fakes("fake_claude.sh"), Workspace: ws.Root, DefaultVoice: "narrator_mid",
	}
	e := &env{st: st, ws: ws, dir: root, set: &settings}
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, root, "ok.json", validScript, "Đã tạo script"))
	e.svc = New(Deps{
		Store: st, WS: ws, Settings: func() config.Settings { return *e.set }, Runner: runner.ExecRunner{},
		ClaudeTimeout: 10 * time.Second,
		KeepAwake: func() func() {
			e.mu.Lock()
			e.awakeStarts++
			e.awakeOn = true
			e.mu.Unlock()
			return func() {
				e.mu.Lock()
				e.awakeOn = false
				e.mu.Unlock()
			}
		},
		Probe: func(_ context.Context, mp4 string) ([]string, error) {
			e.mu.Lock()
			defer e.mu.Unlock()
			return e.probe, nil
		},
		Emit: func(name string, _ any) {
			e.mu.Lock()
			e.events = append(e.events, name)
			e.mu.Unlock()
		},
		Notify: func(title, body string) {
			e.mu.Lock()
			e.notifs = append(e.notifs, title+"|"+body)
			e.mu.Unlock()
		},
		Trash: func(p string) error {
			e.trashed = append(e.trashed, p)
			return os.RemoveAll(p)
		},
	})
	return e
}

func (e *env) create(t *testing.T) int64 {
	t.Helper()
	id, err := e.svc.CreateFromText("CẢNH 1\nChữ trên hình: Nỏ thần Cổ Loa\nLời đọc: Lời A", "", "")
	if err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	return id
}

func TestCreateFromTextHappyPath(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusScriptReview || v.Title != "Nỏ thần" || v.CurrentVersion != 1 || v.Slug != "no-than-co-loa" ||
		v.VoiceProfile != "narrator_mid" {
		t.Fatalf("%+v", v)
	}
	vs, _ := e.st.ListVersions(id)
	if len(vs) != 1 || vs[0].Author != "claude" || vs[0].Summary != "Đã tạo script" {
		t.Fatalf("%+v", vs)
	}
	in, _ := os.ReadFile(workspace.InputPath(e.ws.VideoDir(v.Slug)))
	if !strings.HasPrefix(string(in), "CẢNH 1") {
		t.Fatalf("input.md %q", in)
	}
	d, err := e.svc.Detail(id)
	if err != nil || len(d.Slides) != 2 || d.Slides[0].Note != "cần ảnh thật" || d.Slides[0].TimeHint != "0:00 – 0:04" ||
		!d.Sources[0].NeedsCheck || !d.Slides[1].Claim {
		t.Fatalf("%+v %v", d, err)
	}
	if e.eventCount("video:changed") == 0 {
		t.Fatal("no events")
	}
}

func TestCreateFromTextInvalidAfterRepairs(t *testing.T) {
	e := setup(t)
	t.Setenv("FAKE_VALIDATE_OUT", "script.json › slides[0].id: bad")
	t.Setenv("FAKE_VALIDATE_EXIT", "3")
	id := e.create(t)
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusFailed || !strings.HasPrefix(v.StatusDetail, "Tạo script:") {
		t.Fatalf("%+v", v)
	}
	if v.CurrentVersion != 1 {
		t.Fatalf("last invalid script not kept for manual fix: %d", v.CurrentVersion)
	}
	j, _ := e.st.LastJob(id)
	if j.Kind != "script" || j.State != "FAILED" {
		t.Fatalf("%+v", j)
	}
}

func TestRenderHappyPath(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusReady {
		t.Fatalf("%+v", v)
	}
	r, _ := e.st.LatestRender(id, "render")
	if r.State != "DONE" || r.Version != 1 {
		t.Fatalf("%+v", r)
	}
	logb, _ := os.ReadFile(r.LogPath)
	if !strings.Contains(string(logb), "$ python -m history_shorts render") {
		t.Fatalf("log %q", logb)
	}
	if len(e.notifs) != 1 || !strings.Contains(e.notifs[0], "Nỏ thần") {
		t.Fatalf("notifs %v", e.notifs)
	}
	if e.eventCount("job:progress") < 5 {
		t.Fatal("too few progress events")
	}
	d, _ := e.svc.Detail(id)
	if len(d.Renders) != 1 || d.Renders[0].URL == "" || d.Slides[1].StartSec != 4.0 {
		t.Fatalf("%+v", d.Renders)
	}
}

func TestRenderFailure(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	t.Setenv("FAKE_MV_EXIT", "5")
	e.svc.Render(id)
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusFailed || !strings.HasPrefix(v.StatusDetail, "Render (render):") ||
		!strings.Contains(v.StatusDetail, "boom") {
		t.Fatalf("%+v", v)
	}
	d, _ := e.svc.Detail(id)
	if len(d.LogTail) == 0 {
		t.Fatal("no log tail")
	}
}

func TestEditBlockedWhileRendering(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	t.Setenv("FAKE_MV_SLEEP", "2")
	e.svc.Render(id)
	time.Sleep(300 * time.Millisecond)
	if err := e.svc.EditSlideText(id, "a", "X", "", "Lời"); !errors.Is(err, ErrBusy) {
		t.Fatalf("edit: %v", err)
	}
	if err := e.svc.Chat(id, "ngắn lại"); !errors.Is(err, ErrBusy) {
		t.Fatalf("chat: %v", err)
	}
	if err := e.svc.Render(id); !errors.Is(err, ErrBusy) {
		t.Fatalf("render twice: %v", err)
	}
	e.svc.WaitIdle()
	vs, _ := e.st.ListVersions(id)
	if len(vs) != 1 {
		t.Fatalf("versions %d", len(vs))
	}
}

func TestCancelRender(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	t.Setenv("FAKE_MV_SLEEP", "5")
	e.svc.Render(id)
	time.Sleep(300 * time.Millisecond)
	if err := e.svc.Cancel(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	r, _ := e.st.LatestRender(id, "render")
	if v.Status != store.StatusScriptReview || r.State != "CANCELED" {
		t.Fatalf("%+v %+v", v, r)
	}
}

func TestCancelQueuedRender(t *testing.T) {
	e := setup(t)
	a := e.create(t)
	b := e.create(t)
	t.Setenv("FAKE_MV_SLEEP", "2")
	e.svc.Render(a)
	e.svc.Render(b)
	d, _ := e.svc.Detail(b)
	if d.Video.QueuePos != 1 {
		t.Fatalf("queue pos %d", d.Video.QueuePos)
	}
	e.svc.Cancel(b)
	e.svc.WaitIdle()
	vb, _ := e.st.GetVideo(b)
	rb, _ := e.st.LatestRender(b, "render")
	if vb.Status != store.StatusScriptReview || rb.State != "CANCELED" {
		t.Fatalf("%+v %+v", vb, rb)
	}
}

func TestRecoverMarksInterrupted(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	e.st.SetStatus(id, store.StatusRendering, "")
	j := store.Job{VideoID: id, Kind: "render", State: "RUNNING"}
	e.st.AddJob(&j)
	if err := e.svc.Recover(); err != nil {
		t.Fatal(err)
	}
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusFailed || v.StatusDetail != "Bị gián đoạn (app đã tắt khi đang chạy)" {
		t.Fatalf("%+v", v)
	}
	if err := e.svc.Retry(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ = e.st.GetVideo(id)
	if v.Status != store.StatusReady {
		t.Fatalf("after retry %+v", v)
	}
}

func TestEditCreatesVersionAndDiff(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	if err := e.svc.EditSlideText(id, "a", "A", "sa", "Lời mới"); err != nil {
		t.Fatal(err)
	}
	d, _ := e.svc.Detail(id)
	if d.CurrentVersion != 2 || d.Versions[1].Author != "manual" || d.Slides[0].Note != "cần ảnh thật" {
		t.Fatalf("%+v", d)
	}
	if len(d.Changes) != 1 || d.Changes[0].ID != "a" || d.Changes[0].Fields[0] != "narration" {
		t.Fatalf("%+v", d.Changes)
	}
	if err := e.svc.EditSlideRaw(id, "b", `{"id":"b","title":"B2"}`); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_VALIDATE_OUT", "script.json › slides[1].narration: required")
	if err := e.svc.EditSlideText(id, "a", "A", "", ""); err == nil || !strings.Contains(err.Error(), "narration: required") {
		t.Fatalf("invalid edit: %v", err)
	}
	if err := e.svc.RestoreVersion(id, 1); err != nil {
		t.Fatal(err)
	}
	d, _ = e.svc.Detail(id)
	if d.CurrentVersion != 4 || d.Versions[3].Author != "restore" || d.Slides[0].Narration != "Lời A" {
		t.Fatalf("%+v", d.Versions)
	}
}

func TestChatCreatesVersion(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	edited := strings.Replace(validScript, "Lời B", "Ngắn", 1)
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "edit.json", edited, "Rút gọn cảnh b"))
	if err := e.svc.Chat(id, "cảnh b ngắn lại"); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	d, _ := e.svc.Detail(id)
	if d.CurrentVersion != 2 || len(d.Chat) != 2 || d.Chat[1].Text != "Rút gọn cảnh b" || d.Video.Status != "SCRIPT_REVIEW" {
		t.Fatalf("%+v", d)
	}
}

func TestPreview(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	if err := e.svc.Preview(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	d, _ := e.svc.Detail(id)
	if d.Slides[0].PreviewURL == "" || !strings.Contains(d.Slides[1].PreviewURL, "02.png") || d.Slides[0].PreviewShot != "" {
		t.Fatalf("%+v", d.Slides)
	}
	if d.Video.Status != "SCRIPT_REVIEW" {
		t.Fatal("preview changed status")
	}
}

const shotScript = `{"schema_version":"2.6","title":"Nỏ thần","sources":["Lĩnh Nam chích quái [CẦN KIỂM TRA: trang]"],
"shots":{"pond":{"scene":{"layers":[{"type":"river"},{"type":"artwork","name":"turtle","id":"turtle"}]}}},
"slides":[{"id":"a","title":"A","narration":"Lời A","shot":"pond","moves":[{"actor":"turtle","for":1,"to":{"x":400}}]},
{"id":"b","title":"B","narration":"Lời B","shot":"pond"},
{"id":"c","title":"C","narration":"Lời C","scene":{"layers":[{"type":"sun"}]}}]}`

func TestPreviewShotContactSheets(t *testing.T) {
	e := setup(t)
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "shots.json", shotScript, "Đã tạo script"))
	t.Setenv("FAKE_PREVIEW_SHOTS", "pond _c")
	id := e.create(t)
	if err := e.svc.Preview(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	d, _ := e.svc.Detail(id)
	if len(d.Slides) != 3 {
		t.Fatalf("%+v", d.Slides)
	}
	for i, want := range []string{"shots/pond.png", "shots/pond.png", "shots/_c.png"} {
		if !strings.HasSuffix(d.Slides[i].PreviewURL, want) {
			t.Errorf("slide %d preview %q, want …%s", i, d.Slides[i].PreviewURL, want)
		}
		if d.Slides[i].PreviewShot == "" {
			t.Errorf("slide %d: previewShot not set", i)
		}
	}
	if d.Slides[0].SceneSummary != "shot: pond · layers: river, artwork" || d.Slides[2].SceneSummary != "layers: sun" {
		t.Errorf("summaries %q / %q", d.Slides[0].SceneSummary, d.Slides[2].SceneSummary)
	}
}

func TestPreviewPNGRejectsBadShotID(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "shots"), 0o755)
	os.WriteFile(filepath.Join(dir, "secret.png"), []byte("x"), 0o644)
	os.WriteFile(filepath.Join(dir, "shots", "ok.png"), []byte("x"), 0o644)
	if previewPNG(dir, 0, "../secret") != "" || previewPNG(dir, 0, "..") != "" {
		t.Fatal("path escape accepted")
	}
	if previewPNG(dir, 0, "ok") == "" || previewPNG(dir, 0, "missing") != "" {
		t.Fatal("lookup")
	}
}

func TestDeleteAppVideoTrashesFolder(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	v, _ := e.st.GetVideo(id)
	if err := e.svc.Delete(id); err != nil {
		t.Fatal(err)
	}
	if len(e.trashed) != 1 || e.trashed[0] != e.ws.VideoDir(v.Slug) {
		t.Fatalf("%v", e.trashed)
	}
	if _, err := e.st.GetVideo(id); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("row not deleted")
	}
}

func TestValidatorWarningsCleaned(t *testing.T) {
	e := setup(t)
	t.Setenv("FAKE_VALIDATE_OUT", "WARN script.json › slides: narration present but no --audio: slides use auto timing and no voice\n"+
		"WARN {script} › slides[1].subtitle: text auto-shrunk to 42 px")
	id := e.create(t)
	d, _ := e.svc.Detail(id)
	var msgs []string
	for _, w := range d.Warnings {
		msgs = append(msgs, w.Message)
	}
	joined := strings.Join(msgs, "|")
	if strings.Contains(joined, "no --audio") || strings.Contains(joined, ".validate") ||
		!strings.Contains(joined, "script.json › slides[1].subtitle") {
		t.Fatalf("%q", joined)
	}
}

// After a restart the warning cache is empty: Detail answers at once and validates in the
// background, then video:changed brings the warnings in.
func TestValidatorWarningsAfterRestartRunInBackground(t *testing.T) {
	e := setup(t)
	t.Setenv("FAKE_VALIDATE_OUT", "WARN {script} › slides[1].subtitle: text auto-shrunk to 42 px")
	id := e.create(t)
	e.svc.mu.Lock()
	e.svc.warnings = map[string][]string{} // as after a restart
	e.svc.mu.Unlock()
	has := func() bool {
		d, err := e.svc.Detail(id)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range d.Warnings {
			if strings.Contains(w.Message, "auto-shrunk") {
				return true
			}
		}
		return false
	}
	if has() {
		t.Fatal("first Detail waited for validate")
	}
	deadline := time.Now().Add(5 * time.Second)
	for !has() {
		if time.Now().After(deadline) {
			t.Fatal("background validate never filled the cache")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Review #1: a second render of the same version must not overwrite the first one's files.
func TestRenderTwiceKeepsEarlierFile(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	e.svc.Render(id)
	e.svc.WaitIdle()
	first, _ := e.st.LatestRender(id, "render")
	t.Setenv("FAKE_MV_EXIT", "5")
	e.svc.Render(id)
	e.svc.WaitIdle()
	second, _ := e.st.LatestRender(id, "render")
	if first.ID == second.ID || first.MP4Path == second.MP4Path || first.LogPath == second.LogPath {
		t.Fatalf("paths reused: %+v %+v", first, second)
	}
	if b, err := os.ReadFile(first.MP4Path); err != nil || len(b) == 0 {
		t.Fatalf("first render damaged: %v", err)
	}
	if lb, _ := os.ReadFile(first.LogPath); !strings.Contains(string(lb), "history_shorts render") {
		t.Fatal("first log truncated")
	}
}

// A re-render uses the current default voice and drops narration recorded with the old voice.
// Music stays what the video picked (SetMusic), not the default.
func TestRerenderFollowsCurrentVoiceSetting(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	e.svc.Render(id)
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)

	e.set.DefaultVoice = "giong_moi"
	e.set.DefaultMusic = "nen.mp3"
	stale := filepath.Join(workspace.VoiceDir(e.svc.videoDir(v)), "a.wav")
	os.MkdirAll(filepath.Dir(stale), 0o755)
	os.WriteFile(stale, []byte("old voice"), 0o644)

	e.svc.Render(id)
	e.svc.WaitIdle()
	v, _ = e.st.GetVideo(id)
	if v.VoiceProfile != "giong_moi" || v.Music != "" {
		t.Fatalf("video not updated to current settings: voice=%q music=%q", v.VoiceProfile, v.Music)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Fatal("narration recorded with the old voice was kept")
	}
	if r, _ := e.st.LatestRender(id, "render"); r.State != "DONE" {
		t.Fatalf("re-render state %+v", r)
	}
}

// Review #2: concurrent clicks must not queue two renders or reuse a version number.
func TestConcurrentRenderQueuesOnce(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	t.Setenv("FAKE_MV_SLEEP", "1")
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func(i int) { defer wg.Done(); errs[i] = e.svc.Render(id) }(i)
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		if err == nil {
			ok++
		} else if !errors.Is(err, ErrBusy) {
			t.Fatalf("unexpected %v", err)
		}
	}
	e.svc.WaitIdle()
	rs, _ := e.st.ListRenders(id)
	if ok != 1 || len(rs) != 1 {
		t.Fatalf("ok=%d renders=%d", ok, len(rs))
	}
}

func TestConcurrentEditsDistinctVersions(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			e.svc.EditSlideText(id, "a", "A", "sa", strings.Repeat("x", i+1))
		}(i)
	}
	wg.Wait()
	vs, _ := e.st.ListVersions(id)
	if len(vs) != 5 {
		t.Fatalf("versions %d", len(vs))
	}
	seen := map[string]bool{}
	for _, v := range vs[1:] {
		b, _ := os.ReadFile(v.ScriptPath)
		sc := string(b)
		if seen[sc] {
			t.Fatalf("version %d content duplicated (file overwritten)", v.N)
		}
		seen[sc] = true
	}
}

// Review #3: processes left from a crashed run are stopped before Retry can start a new one.
func TestRecoverKillsOrphanProcess(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	cmd := exec.Command("/bin/sleep", "30")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { cmd.Wait(); close(done) }()
	t.Cleanup(func() { cmd.Process.Kill() })
	e.st.SetStatus(id, store.StatusRendering, "")
	j := store.Job{VideoID: id, Kind: "render", State: "RUNNING"}
	e.st.AddJob(&j)
	e.st.SetJobPID(j.ID, cmd.Process.Pid)
	e.svc.ownedProcess = func(pid int) bool { return pid == cmd.Process.Pid }
	if err := e.svc.Recover(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("orphan process still running")
	}
}

// Review #6: a chat edit Claude cannot make valid must not replace a working version.
func TestChatInvalidKeepsCurrent(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	e.svc.Render(id)
	e.svc.WaitIdle()
	t.Setenv("FAKE_VALIDATE_OUT", "script.json › slides[0].id: bad")
	if err := e.svc.Chat(id, "làm hỏng đi"); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.CurrentVersion != 1 || v.Status != store.StatusReady {
		t.Fatalf("%+v", v)
	}
	d, _ := e.svc.Detail(id)
	last := d.Chat[len(d.Chat)-1]
	if last.Role != "assistant" || !strings.Contains(last.Text, "Không sửa được") {
		t.Fatalf("%+v", d.Chat)
	}
}

// publishFinal lays out final/<name>/ like make-video-free/tools/publish_final.py.
func publishFinal(t *testing.T, e *env, name, script string) string {
	t.Helper()
	d := filepath.Join(e.svc.d.Settings().VideoRepo, "final", name)
	os.MkdirAll(d, 0o755)
	os.WriteFile(filepath.Join(d, name+".mp4"), []byte("v"), 0o644)
	os.WriteFile(filepath.Join(d, name+".report.json"), []byte(`{"script_sha256":"x","total_duration":9}`), 0o644)
	os.WriteFile(filepath.Join(d, "script.json"), []byte(script), 0o644)
	os.WriteFile(filepath.Join(d, "final.json"), []byte(`{"name":"`+name+`","video":"`+name+`.mp4"}`), 0o644)
	return d
}

func TestImportFinalIdempotent(t *testing.T) {
	e := setup(t)
	d := publishFinal(t, e, "co_loa", validScript)
	n, err := e.svc.Import()
	if err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	if n, _ = e.svc.Import(); n != 0 {
		t.Fatalf("second import %d", n)
	}
	list, _ := e.svc.List()
	if len(list) != 1 || !list[0].Editable || list[0].Status != "READY" || list[0].Duration != 9 || list[0].Title != "Nỏ thần" {
		t.Fatalf("%+v", list)
	}
	if err := e.svc.Hide(list[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d, "co_loa.mp4")); err != nil {
		t.Fatal("hide touched the final file")
	}
	if list, _ := e.svc.List(); len(list) != 0 {
		t.Fatal("import not hidden")
	}
}

// Imports from before final/ existed (output/, worktrees) are drafts: hidden. App videos stay.
func TestImportHidesDraftsOutsideFinal(t *testing.T) {
	e := setup(t)
	app := e.create(t)
	draft := store.Video{Slug: "draft", Title: "draft", Origin: "import", Status: store.StatusReady,
		SourcePath: filepath.Join(e.svc.d.Settings().VideoRepo, "output", "draft.mp4")}
	e.st.CreateVideo(&draft)
	publishFinal(t, e, "co_loa", validScript)
	if _, err := e.svc.Import(); err != nil {
		t.Fatal(err)
	}
	d, _ := e.st.GetVideo(draft.ID)
	a, _ := e.st.GetVideo(app)
	if !d.Hidden || a.Hidden {
		t.Fatalf("draft hidden=%v app hidden=%v", d.Hidden, a.Hidden)
	}
	if list, _ := e.svc.List(); len(list) != 2 {
		t.Fatalf("list %d", len(list))
	}
}

// Publishing the same name again (new script) becomes a new version on the next scan.
func TestImportRefreshesScriptOnRepublish(t *testing.T) {
	e := setup(t)
	d := publishFinal(t, e, "co_loa", validScript)
	e.svc.Import()
	os.WriteFile(filepath.Join(d, "script.json"), []byte(strings.Replace(validScript, "Nỏ thần", "Nỏ thần v2", 1)), 0o644)
	if _, err := e.svc.Import(); err != nil {
		t.Fatal(err)
	}
	list, _ := e.svc.List()
	v, _ := e.st.GetVideo(list[0].ID)
	vs, _ := e.st.ListVersions(v.ID)
	if v.CurrentVersion != 2 || v.Title != "Nỏ thần v2" || vs[1].Author != "import" {
		t.Fatalf("%+v %+v", v, vs)
	}
	e.svc.Import()
	if vs, _ = e.st.ListVersions(v.ID); len(vs) != 2 {
		t.Fatalf("unchanged script made a new version: %d", len(vs))
	}
}

// Deleting a published video moves its final/<name> folder (and the app's copy) to the Trash,
// so the next scan does not bring it back.
func TestDeleteFinalMovesFolderToTrash(t *testing.T) {
	e := setup(t)
	d := publishFinal(t, e, "co_loa", validScript)
	e.svc.Import()
	list, _ := e.svc.List()
	v, _ := e.st.GetVideo(list[0].ID)
	if list[0].Location != d {
		t.Fatalf("location %q", list[0].Location)
	}
	if err := e.svc.Delete(v.ID); err != nil {
		t.Fatal(err)
	}
	if len(e.trashed) != 2 || e.trashed[0] != d || e.trashed[1] != e.ws.VideoDir(v.Slug) {
		t.Fatalf("trashed %v", e.trashed)
	}
	if _, err := e.st.GetVideo(v.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("row not deleted")
	}
	if n, _ := e.svc.Import(); n != 0 {
		t.Fatalf("deleted final came back: %d", n)
	}
}

// An import that is not a final (old draft) is only forgotten; its file is never touched.
func TestDeleteDraftImportOnlyForgets(t *testing.T) {
	e := setup(t)
	src := filepath.Join(e.svc.d.Settings().VideoRepo, "output", "draft.mp4")
	os.MkdirAll(filepath.Dir(src), 0o755)
	os.WriteFile(src, []byte("v"), 0o644)
	draft := store.Video{Slug: "draft", Title: "draft", Origin: "import", Status: store.StatusReady, SourcePath: src}
	e.st.CreateVideo(&draft)
	if err := e.svc.Delete(draft.ID); err != nil {
		t.Fatal(err)
	}
	if len(e.trashed) != 0 {
		t.Fatalf("trashed %v", e.trashed)
	}
	if _, err := os.Stat(src); err != nil {
		t.Fatal("draft file touched")
	}
	if _, err := e.st.GetVideo(draft.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatal("row not deleted")
	}
}

func TestSetMusicAppliesToNextRender(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	musicDir := filepath.Join(e.dir, "mvf", "music")
	os.MkdirAll(musicDir, 0o755)
	os.WriteFile(filepath.Join(musicDir, "trong_dong.mp3"), []byte("x"), 0o644)

	if err := e.svc.SetMusic(id, "missing.mp3"); err == nil {
		t.Fatal("unknown music accepted")
	}
	if err := e.svc.SetMusic(id, "trong_dong.mp3"); err != nil {
		t.Fatal(err)
	}
	if v, _ := e.st.GetVideo(id); v.Music != "trong_dong.mp3" {
		t.Fatalf("music %q", v.Music)
	}
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	r, _ := e.st.LatestRender(id, "render")
	logb, _ := os.ReadFile(r.LogPath)
	if !strings.Contains(string(logb), "--music "+filepath.Join(musicDir, "trong_dong.mp3")) {
		t.Fatalf("log %q", logb)
	}

	if err := e.svc.SetMusic(id, ""); err != nil {
		t.Fatal(err)
	}
	if v, _ := e.st.GetVideo(id); v.Music != "" {
		t.Fatalf("music not cleared: %q", v.Music)
	}
}

const shotEditScript = `{"schema_version":"2.6","title":"Nỏ thần","sources":["Lĩnh Nam chích quái [CẦN KIỂM TRA: trang]"],
"shots":{"san":{"scene":{"layers":[{"type":"characters","items":[{"role":"viet_general","id":"a","x":220}]}]}}},
"slides":[{"id":"a","title":"A","subtitle":"sa","narration":"Lời A","shot":"san"},{"id":"b","title":"B","subtitle":"sb","narration":"Lời B","shot":"san","claim":true,"source":0}]}`

func TestEditShotRawCreatesVersion(t *testing.T) {
	e := setup(t)
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "shots.json", shotEditScript, "Đã tạo script"))
	id := e.create(t)
	d, err := e.svc.Detail(id)
	if err != nil || len(d.Shots) != 1 || d.Shots[0].ID != "san" || !strings.Contains(squash(d.Shots[0].RawJSON), `"x":220`) ||
		d.Slides[0].Shot != "san" {
		t.Fatalf("%+v %v", d.Shots, err)
	}
	raw := `{"scene":{"layers":[{"type":"characters","items":[{"role":"viet_general","id":"a","x":140}]}]}}`
	if err := e.svc.EditShotRaw(id, "san", raw); err != nil {
		t.Fatal(err)
	}
	v, _ := e.st.GetVideo(id)
	if v.CurrentVersion != 2 {
		t.Fatalf("version %d", v.CurrentVersion)
	}
	d, _ = e.svc.Detail(id)
	if !strings.Contains(squash(d.Shots[0].RawJSON), `"x":140`) {
		t.Fatalf("not saved: %s", d.Shots[0].RawJSON)
	}
	vs, _ := e.st.ListVersions(id)
	if vs[len(vs)-1].Summary != "Sửa JSON cảnh quay san" {
		t.Fatalf("%+v", vs)
	}
	if err := e.svc.EditShotRaw(id, "khong-co", raw); err == nil {
		t.Fatal("unknown shot accepted")
	}
}

func squash(s string) string { return strings.Join(strings.Fields(s), "") }

const headErr = `ERROR {script} › slides[0].moves[0]: character actor "a" reaches the head of "b" while it moves`

func TestShotCheckRefusesHeadCollision(t *testing.T) {
	e := setup(t)
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "shots.json", shotEditScript, "Đã tạo script"))
	id := e.create(t)
	t.Setenv("FAKE_SHOTCHECK_OUT", headErr)
	raw := `{"scene":{"layers":[{"type":"characters","items":[{"role":"viet_general","id":"a","x":140}]}]}}`
	err := e.svc.EditShotRaw(id, "san", raw)
	if err == nil || !strings.Contains(err.Error(), `script.json › slides[0].moves[0]: character actor "a" reaches the head of "b"`) {
		t.Fatalf("want head error naming script.json, got %v", err)
	}
	if v, _ := e.st.GetVideo(id); v.CurrentVersion != 1 {
		t.Fatalf("version saved despite the error: %d", v.CurrentVersion)
	}
}

func TestShotCheckIgnoresTimingErrors(t *testing.T) {
	e := setup(t)
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "shots.json", shotEditScript, "Đã tạo script"))
	id := e.create(t)
	// Camera overlaps depend on slide durations, which the app only estimates before voices exist.
	t.Setenv("FAKE_SHOTCHECK_OUT", `ERROR {script} › slides[1].moves[0]: moves of "camera" in shot "san" overlap on scale, x, y: starts at 3.5s and 7.7s`)
	raw := `{"scene":{"layers":[{"type":"characters","items":[{"role":"viet_general","id":"a","x":140}]}]}}`
	if err := e.svc.EditShotRaw(id, "san", raw); err != nil {
		t.Fatal(err)
	}
}

func TestShotCheckStopsOncePassed(t *testing.T) {
	e := setup(t)
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "shots.json", shotEditScript, "Đã tạo script"))
	id := e.create(t)
	t.Setenv("FAKE_SHOTCHECK_HANG", "1")
	start := time.Now()
	raw := `{"scene":{"layers":[{"type":"characters","items":[{"role":"viet_general","id":"a","x":140}]}]}}`
	if err := e.svc.EditShotRaw(id, "san", raw); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 10*time.Second {
		t.Fatalf("the check waited for the drawing: %s", d)
	}
}

func TestShotCheckSkipsOlderSchemas(t *testing.T) {
	e := setup(t)
	id := e.create(t) // validScript is 2.2
	t.Setenv("FAKE_SHOTCHECK_OUT", headErr)
	if err := e.svc.EditSlideText(id, "a", "A2", "sa", "Lời A"); err != nil {
		t.Fatal(err)
	}
}

func TestImportCopiesArtwork(t *testing.T) {
	e := setup(t)
	d := publishFinal(t, e, "co_loa", validScript)
	os.MkdirAll(filepath.Join(d, "artwork", ".tmp"), 0o755)
	os.WriteFile(filepath.Join(d, "artwork", "ngai_do.json"), []byte(`{"artwork":"1"}`), 0o644)
	os.WriteFile(filepath.Join(d, "artwork", "Bad.json"), []byte(`{}`), 0o644)
	os.WriteFile(filepath.Join(d, "artwork", ".tmp", "x.json"), []byte(`{}`), 0o644)
	if n, err := e.svc.Import(); err != nil || n != 1 {
		t.Fatalf("%d %v", n, err)
	}
	list, _ := e.svc.List()
	v, _ := e.st.GetVideo(list[0].ID)
	if v.CurrentVersion != 1 || !v.Editable {
		t.Fatalf("%+v", v)
	}
	art := filepath.Join(e.ws.VideoDir(v.Slug), "artwork")
	b, err := os.ReadFile(filepath.Join(art, "ngai_do.json"))
	if err != nil || string(b) != `{"artwork":"1"}` {
		t.Fatalf("not copied: %v", err)
	}
	entries, _ := os.ReadDir(art)
	if len(entries) != 1 {
		t.Fatalf("copied more than valid files: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(d, "artwork", "ngai_do.json")); err != nil {
		t.Fatal("final touched")
	}
}

func TestRefreshKeepsDifferentArtwork(t *testing.T) {
	e := setup(t)
	d := publishFinal(t, e, "co_loa", validScript)
	os.MkdirAll(filepath.Join(d, "artwork"), 0o755)
	os.WriteFile(filepath.Join(d, "artwork", "ngai_do.json"), []byte(`{"v":1}`), 0o644)
	e.svc.Import()
	os.WriteFile(filepath.Join(d, "artwork", "ngai_do.json"), []byte(`{"v":2}`), 0o644)
	os.WriteFile(filepath.Join(d, "artwork", "co_moi.json"), []byte(`{"v":3}`), 0o644)
	os.WriteFile(filepath.Join(d, "script.json"), []byte(strings.Replace(validScript, "Nỏ thần", "Nỏ thần v2", 1)), 0o644)
	if _, err := e.svc.Import(); err != nil {
		t.Fatal(err)
	}
	list, _ := e.svc.List()
	v, _ := e.st.GetVideo(list[0].ID)
	art := filepath.Join(e.ws.VideoDir(v.Slug), "artwork")
	if b, _ := os.ReadFile(filepath.Join(art, "ngai_do.json")); string(b) != `{"v":1}` {
		t.Fatalf("overwritten: %s", b)
	}
	if b, _ := os.ReadFile(filepath.Join(art, "co_moi.json")); string(b) != `{"v":3}` {
		t.Fatal("new artwork not copied")
	}
	vs, _ := e.st.ListVersions(v.ID)
	if len(vs) != 2 || vs[1].Summary != "Cập nhật từ final (hình ngai_do khác bản đã có, giữ bản cũ)" {
		t.Fatalf("%+v", vs)
	}
}

// A finished render is checked for posting; warnings are kept on the render and named in the
// notification, but the video is still READY.
func TestRenderCheckWarnings(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	e.mu.Lock()
	e.probe = []string{"Video không có tiếng"}
	e.mu.Unlock()
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusReady {
		t.Fatalf("status %s", v.Status)
	}
	d, _ := e.svc.Detail(id)
	if len(d.Renders) == 0 || len(d.Renders[0].Checks) != 1 || d.Renders[0].Checks[0] != "Video không có tiếng" {
		t.Fatalf("%+v", d.Renders)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if last := e.notifs[len(e.notifs)-1]; !strings.Contains(last, "có cảnh báo") || !strings.Contains(last, "không có tiếng") {
		t.Fatalf("notification %q", last)
	}
}

// The Mac is kept awake while a render runs and released when it ends.
func TestRenderKeepsMacAwake(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	e.mu.Lock()
	before := e.awakeStarts
	e.mu.Unlock()
	t.Setenv("FAKE_MV_SLEEP", "1")
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	held := false
	for i := 0; i < 50 && !held; i++ {
		time.Sleep(20 * time.Millisecond)
		e.mu.Lock()
		held = e.awakeOn
		e.mu.Unlock()
	}
	if !held {
		t.Fatal("not kept awake while rendering")
	}
	e.svc.WaitIdle()
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.awakeOn || e.awakeStarts != before+1 {
		t.Fatalf("on=%v starts=%d (before %d)", e.awakeOn, e.awakeStarts, before)
	}
}

func TestAwakeCountsOverlappingHolds(t *testing.T) {
	starts, stops := 0, 0
	a := newAwake(func() func() { starts++; return func() { stops++ } })
	r1 := a.hold()
	r2 := a.hold()
	r1()
	r1() // a release counts once
	if starts != 1 || stops != 0 {
		t.Fatalf("starts=%d stops=%d", starts, stops)
	}
	r2()
	if stops != 1 {
		t.Fatalf("stops=%d", stops)
	}
	a.hold()()
	if starts != 2 || stops != 2 {
		t.Fatalf("starts=%d stops=%d", starts, stops)
	}
}

// A version that still holds a moving-character error (Claude could not repair it) fails before
// make_video.py records any voice.
func TestRenderStopsOnShotErrorBeforeVoices(t *testing.T) {
	e := setup(t)
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, e.dir, "shots.json", shotEditScript, "Đã tạo script"))
	id := e.create(t)
	t.Setenv("FAKE_SHOTCHECK_OUT", headErr)
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	v, _ := e.st.GetVideo(id)
	if v.Status != store.StatusFailed || !strings.Contains(v.StatusDetail, "Cảnh quay còn lỗi") ||
		!strings.Contains(v.StatusDetail, `reaches the head of "b"`) {
		t.Fatalf("%s: %s", v.Status, v.StatusDetail)
	}
	r, _ := e.st.LatestRender(id, "render")
	logb, _ := os.ReadFile(r.LogPath)
	if r.State != "FAILED" || strings.Contains(string(logb), "make-voice-free voice") {
		t.Fatalf("render %s ran the pipeline: %s", r.State, logb)
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.notifs) != 0 {
		t.Fatalf("notified %v", e.notifs)
	}
}

// recordVoices writes every narrated slide's voice as make_video.py leaves it (a .txt in the
// export-narration format and a newer .wav), so no voice is pending.
func recordVoices(t *testing.T, e *env, id int64) {
	t.Helper()
	v, _ := e.st.GetVideo(id)
	_, sc, _, err := e.svc.current(v)
	if err != nil {
		t.Fatal(err)
	}
	dir := workspace.VoiceDir(e.svc.videoDir(v))
	os.MkdirAll(dir, 0o755)
	old := time.Now().Add(-time.Minute)
	for _, sl := range sc.Slides {
		if strings.TrimSpace(sl.Narration) == "" {
			continue
		}
		txt := filepath.Join(dir, sl.ID+".txt")
		os.WriteFile(txt, []byte(pipeline.NarrationFile(sl.Narration)), 0o644)
		os.Chtimes(txt, old, old)
		os.WriteFile(filepath.Join(dir, sl.ID+".wav"), []byte("RIFF"), 0o644)
	}
	if n := pipeline.PendingVoices(dir, sc); n != 0 {
		t.Fatalf("%d voices still pending", n)
	}
}

func remixMusic(t *testing.T, e *env) {
	t.Helper()
	e.set.MusicVolume = 0.25
	musicDir := filepath.Join(e.dir, "mvf", "music")
	os.MkdirAll(musicDir, 0o755)
	for _, n := range []string{"a.mp3", "b.mp3"} {
		os.WriteFile(filepath.Join(musicDir, n), []byte(n), 0o644)
	}
}

// Only the music changed since the last render: the audio is mixed again on that render's
// picture (make-video-free `remix`) instead of rendering again; a new render row and file.
func TestRenderMusicOnlyChangeRemixes(t *testing.T) {
	e := setup(t)
	remixMusic(t, e)
	argv := filepath.Join(e.dir, "remix-argv.txt")
	t.Setenv("FAKE_REMIX_ARGV", argv)
	id := e.create(t)
	if err := e.svc.SetMusic(id, "a.mp3"); err != nil {
		t.Fatal(err)
	}
	e.svc.Render(id)
	e.svc.WaitIdle()
	first, _ := e.st.LatestRender(id, "render")
	if first.State != "DONE" || first.Music != "a.mp3" || first.MusicVolume != 0.25 {
		t.Fatalf("first %+v", first)
	}
	recordVoices(t, e, id)

	if err := e.svc.SetMusic(id, "b.mp3"); err != nil {
		t.Fatal(err)
	}
	if d, _ := e.svc.Detail(id); !d.MusicOnly {
		t.Fatal("detail does not offer the music-only render")
	}
	e.svc.Render(id)
	e.svc.WaitIdle()
	second, _ := e.st.LatestRender(id, "render")
	if second.State != "DONE" || second.ID == first.ID || second.Music != "b.mp3" {
		t.Fatalf("second %+v", second)
	}
	b, _ := os.ReadFile(argv)
	if !strings.Contains(string(b), "--video "+first.MP4Path) || !strings.Contains(string(b), "b.mp3") {
		t.Fatalf("remix args %q", b)
	}
	logb, _ := os.ReadFile(second.LogPath)
	if strings.Contains(string(logb), "make_video") || strings.Contains(string(logb), "history_shorts render") {
		t.Fatalf("rendered in full: %s", logb)
	}
	if mp4, _ := os.ReadFile(second.MP4Path); string(mp4) != "remixed\n" {
		t.Fatalf("mp4 %q", mp4)
	}
	if _, err := os.Stat(first.MP4Path); err != nil {
		t.Fatal("the earlier render was touched")
	}
	if v, _ := e.st.GetVideo(id); v.Status != store.StatusReady {
		t.Fatalf("status %s", v.Status)
	}
	if d, _ := e.svc.Detail(id); d.MusicOnly {
		t.Fatal("still offers a music-only render with nothing changed")
	}
}

// The same music again, a new script version or a voice still to record: render in full.
func TestRenderWithoutMusicChangeIsFull(t *testing.T) {
	e := setup(t)
	remixMusic(t, e)
	argv := filepath.Join(e.dir, "remix-argv.txt")
	t.Setenv("FAKE_REMIX_ARGV", argv)
	id := e.create(t)
	e.svc.SetMusic(id, "a.mp3")
	e.svc.Render(id)
	e.svc.WaitIdle()
	recordVoices(t, e, id)
	e.svc.Render(id) // same music
	e.svc.WaitIdle()
	if err := e.svc.EditSlideText(id, "a", "A2", "sa", "Lời A mới"); err != nil {
		t.Fatal(err)
	}
	e.svc.SetMusic(id, "b.mp3") // new version: picture and voice may differ
	e.svc.Render(id)
	e.svc.WaitIdle()
	if b, err := os.ReadFile(argv); err == nil && strings.Contains(string(b), "--video") {
		t.Fatalf("remixed: %q", b)
	}
	r, _ := e.st.LatestRender(id, "render")
	if r.State != "DONE" || r.Version != 2 {
		t.Fatalf("%+v", r)
	}
}

// A remix that make-video-free refuses (or a make-video-free without remix) falls back to a
// full render in the same job.
func TestRemixFailureFallsBackToFullRender(t *testing.T) {
	for _, env := range []string{"FAKE_REMIX_EXIT", "FAKE_NO_REMIX"} {
		t.Run(env, func(t *testing.T) {
			e := setup(t)
			remixMusic(t, e)
			id := e.create(t)
			e.svc.SetMusic(id, "a.mp3")
			e.svc.Render(id)
			e.svc.WaitIdle()
			recordVoices(t, e, id)
			e.svc.SetMusic(id, "b.mp3")
			t.Setenv(env, "3")
			e.svc.Render(id)
			e.svc.WaitIdle()
			r, _ := e.st.LatestRender(id, "render")
			logb, _ := os.ReadFile(r.LogPath)
			if r.State != "DONE" || !strings.Contains(string(logb), "history_shorts render") {
				t.Fatalf("%s: %s", r.State, logb)
			}
		})
	}
}
