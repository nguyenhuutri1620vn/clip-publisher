package service

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteAndSaveCaption(t *testing.T) {
	e := setup(t)
	id := e.create(t)
	inner, _ := json.Marshal(map[string]string{"caption": "Nỏ thần bắn một phát chết vạn quân?"})
	env, _ := json.Marshal(map[string]any{"type": "result", "is_error": false, "result": string(inner)})
	p := filepath.Join(e.dir, "caption.json")
	os.WriteFile(p, env, 0o644)
	t.Setenv("FAKE_CLAUDE_REPLY", p)
	t.Setenv("FAKE_CLAUDE_LOG", filepath.Join(e.dir, "cap"))

	got, err := e.svc.WriteCaption(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if got != "Nỏ thần bắn một phát chết vạn quân? #lichsuvietnam #matsu" {
		t.Fatalf("got %q", got)
	}
	prompt, _ := os.ReadFile(filepath.Join(e.dir, "cap.1"))
	if !strings.Contains(string(prompt), "Lời A") {
		t.Fatal("caption prompt lacks the narration")
	}
	d, _ := e.svc.Detail(id)
	if d.Caption != got || d.CaptionMax != 100 || len(d.CaptionTags) != 2 {
		t.Fatalf("%q %d %v", d.Caption, d.CaptionMax, d.CaptionTags)
	}

	if err := e.svc.SaveCaption(id, "  Sửa tay\n#matsu "); err != nil {
		t.Fatal(err)
	}
	if d, _ := e.svc.Detail(id); d.Caption != "Sửa tay #matsu" {
		t.Fatalf("%q", d.Caption)
	}
}
