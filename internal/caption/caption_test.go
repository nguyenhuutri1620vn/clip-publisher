package caption

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

func fakeClaude() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "testdata", "fakes", "fake_claude.sh")
}

func reply(t *testing.T, dir, name, caption string) string {
	t.Helper()
	inner, _ := json.Marshal(map[string]string{"caption": caption})
	b, _ := json.Marshal(map[string]any{"type": "result", "is_error": false, "result": string(inner)})
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func writer() *Writer {
	return &Writer{Runner: runner.ExecRunner{}, Settings: config.Settings{ClaudeBin: fakeClaude()}, Timeout: 10 * time.Second}
}

func TestLenCountsVietnameseLetters(t *testing.T) {
	if n := Len("Nữ sĩ giả trai"); n != 14 {
		t.Fatalf("got %d", n)
	}
}

func TestWithHashtagsAddsOnlyMissing(t *testing.T) {
	got := WithHashtags("  Nữ sĩ giả trai\n đi thi? #LichSuVietNam ")
	if got != "Nữ sĩ giả trai đi thi? #LichSuVietNam #matsu" {
		t.Fatalf("got %q", got)
	}
}

func TestProblems(t *testing.T) {
	if p := Problems("Hay lắm #lichsuvietnam #matsu"); len(p) != 0 {
		t.Fatal(p)
	}
	long := strings.Repeat("a", 90) + " #lichsuvietnam #matsu"
	if p := Problems(long); len(p) != 1 || !strings.Contains(p[0], "quá 100") {
		t.Fatal(p)
	}
	if p := Problems("Hay lắm"); len(p) != 2 {
		t.Fatal(p)
	}
}

func TestPromptGivesTheBudgetAndNarration(t *testing.T) {
	p := Prompt(Input{Title: "Nguyễn Thị Duệ", Narration: []string{"Câu một.", "Câu hai."}}, "")
	for _, want := range []string{"hard limit: 78 characters", "#lichsuvietnam #matsu", "aim for 20 to 45 characters", "Nguyễn Thị Duệ", "Câu một.\nCâu hai."} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	if strings.Contains(p, "previous caption") {
		t.Error("first prompt mentions a previous caption")
	}
}

func TestWriteAddsHashtagsAndRetriesWhenTooLong(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAKE_CLAUDE_STATE", filepath.Join(dir, "n"))
	t.Setenv("FAKE_CLAUDE_LOG", filepath.Join(dir, "in"))
	t.Setenv("FAKE_CLAUDE_REPLY_1", reply(t, dir, "r1", strings.Repeat("dài ", 30)))
	t.Setenv("FAKE_CLAUDE_REPLY_2", reply(t, dir, "r2", "Cô gái giả trai đỗ đầu kỳ thi?"))
	got, err := writer().Write(context.Background(), Input{Title: "T", Narration: []string{"N"}})
	if err != nil {
		t.Fatal(err)
	}
	if got != "Cô gái giả trai đỗ đầu kỳ thi? #lichsuvietnam #matsu" {
		t.Fatalf("got %q", got)
	}
	second, _ := os.ReadFile(filepath.Join(dir, "in.2"))
	if !strings.Contains(string(second), "Write a much shorter one") {
		t.Fatal("retry prompt lacks the previous caption")
	}
}

func TestWriteGivesUp(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, dir, "r", strings.Repeat("dài ", 30)))
	if _, err := writer().Write(context.Background(), Input{}); err == nil || !strings.Contains(err.Error(), "100 ký tự") {
		t.Fatalf("err = %v", err)
	}
}

func TestRead(t *testing.T) {
	dir := t.TempDir()
	if Read(dir) != "" {
		t.Fatal("caption without file")
	}
	os.WriteFile(filepath.Join(dir, FileName), []byte("Hay #matsu\n"), 0o644)
	if Read(dir) != "Hay #matsu" {
		t.Fatal(Read(dir))
	}
}

func TestEpisodePrefix(t *testing.T) {
	if got := WithEpisode("Ep 3 |  Câu hỏi? #matsu", 44); got != "Ep 44 | Câu hỏi? #matsu" {
		t.Fatalf("got %q", got)
	}
	if got := WithEpisode("Câu hỏi?", 45); got != "Ep 45 | Câu hỏi?" {
		t.Fatalf("got %q", got)
	}
	if got := WithEpisode("ep 45| Câu hỏi?", 0); got != "Câu hỏi?" {
		t.Fatalf("got %q", got)
	}
	if got := Compose(44, "Cầu do người Nhật dựng, sao lại gọi là chùa?"); got != "Ep 44 | Cầu do người Nhật dựng, sao lại gọi là chùa? #lichsuvietnam #matsu" {
		t.Fatalf("got %q", got)
	}
	if p := Prompt(Input{Episode: 44}, ""); !strings.Contains(p, "hard limit: 70 characters") {
		t.Fatal("episode prefix not taken from the budget")
	}
}

func TestWriteStartsWithTheEpisode(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAKE_CLAUDE_REPLY", reply(t, dir, "r", "Ep 1 | Vì sao không xưng vua? #lichsuvietnam"))
	got, err := writer().Write(context.Background(), Input{Episode: 44})
	if err != nil || got != "Ep 44 | Vì sao không xưng vua? #lichsuvietnam #matsu" {
		t.Fatalf("%q %v", got, err)
	}
}
