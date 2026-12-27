package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"clip-publisher/internal/config"
	"clip-publisher/internal/social"
	"clip-publisher/internal/store"
)

func aiService(set *config.Settings) *Service {
	return New(Deps{Settings: func() config.Settings { return *set }, Secrets: &social.MemSecrets{}})
}

func TestAIKey(t *testing.T) {
	s := aiService(&config.Settings{})
	if err := s.SetAIKey(config.ProviderClaude, "k"); err == nil {
		t.Fatal("Claude takes no key")
	}
	if err := s.SetAIKey(config.ProviderGemini, "a b"); err == nil {
		t.Fatal("a key with a space was accepted")
	}
	if err := s.SetAIKey(config.ProviderGemini, " k1\n"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.HasAIKey(config.ProviderGemini); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if ok, _ := s.HasAIKey(config.ProviderOpenAI); ok {
		t.Fatal("keys of two providers are mixed up")
	}
	if err := s.SetAIKey(config.ProviderGemini, ""); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.HasAIKey(config.ProviderGemini); ok {
		t.Fatal("the key was not removed")
	}
}

func TestAIIsAskedWithTheSavedKey(t *testing.T) {
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		if strings.HasSuffix(r.URL.Path, "/models") {
			io.WriteString(w, `{"data":[{"id":"m1"}]}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"x"}}]}`)
	}))
	defer srv.Close()
	set := config.Settings{AIProvider: config.ProviderOpenAI, AIBaseURL: srv.URL, AIModel: "m1"}
	s := aiService(&set)
	if err := s.SetAIKey(config.ProviderOpenAI, "k1"); err != nil {
		t.Fatal(err)
	}
	ids, err := s.AIModels(context.Background(), set)
	if err != nil || len(ids) != 1 || auth != "Bearer k1" {
		t.Fatal(ids, err, auth)
	}
	if !hasModel(ids, "m1") || hasModel(ids, "m2") || !hasModel([]string{"a:latest"}, "a") {
		t.Fatal("hasModel")
	}
}

func TestAITimeout(t *testing.T) {
	set := config.Settings{}
	s := aiService(&set)
	if s.aiTimeout() != claudeTimeoutDefault {
		t.Fatal(s.aiTimeout())
	}
	set.AIProvider = config.ProviderOllama
	if s.aiTimeout() != localAITimeout {
		t.Fatal(s.aiTimeout())
	}
}

// Without the Claude CLI on the machine the path still works: a script, a chat edit, a caption.
func TestVideoWithoutClaude(t *testing.T) {
	e := setup(t)
	var mu sync.Mutex
	var prompts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Messages []struct{ Content string }
		}
		_ = json.NewDecoder(r.Body).Decode(&in)
		mu.Lock()
		defer mu.Unlock()
		prompts = append(prompts, in.Messages[0].Content)
		answer := `{"caption":"Nỏ thần giữ thành Cổ Loa"}`
		if len(prompts) < 4 {
			b, _ := json.Marshal(map[string]any{"script": json.RawMessage(validScript), "notes": map[string]any{}, "summary": "xong"})
			answer = "```json\n" + string(b) + "\n```"
		}
		if len(prompts) == 1 {
			answer = "Xin lỗi, tôi chưa hiểu."
		}
		out, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}, "finish_reason": "stop"}}})
		w.Write(out)
	}))
	defer srv.Close()
	e.set.ClaudeBin = "/khong/co/claude"
	e.set.AIProvider, e.set.AIBaseURL, e.set.AIModel = config.ProviderOpenAI, srv.URL, "m1"

	// An answer without a script fails the video with a message, not a crash.
	id := e.create(t)
	if v, _ := e.st.GetVideo(id); v.Status != store.StatusFailed || !strings.Contains(v.StatusDetail, "không trả về JSON") {
		t.Fatalf("%+v", v)
	}
	id = e.create(t)
	if v, _ := e.st.GetVideo(id); v.Status != store.StatusScriptReview || v.CurrentVersion != 1 {
		t.Fatalf("%+v", v)
	}
	if err := e.svc.Chat(id, "cảnh 2 ngắn lại"); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	if v, _ := e.st.GetVideo(id); v.Status != store.StatusScriptReview {
		t.Fatalf("%+v", v)
	}
	if text, err := e.svc.WriteCaption(context.Background(), id); err != nil || !strings.Contains(text, "Cổ Loa") {
		t.Fatal(text, err)
	}
	if len(prompts) != 4 || !strings.Contains(prompts[1], "CẢNH 1") || !strings.Contains(prompts[2], "cảnh 2 ngắn lại") {
		t.Fatalf("%d prompts", len(prompts))
	}
	for _, c := range e.svc.Doctor(context.Background()) {
		if strings.Contains(c.Name, "Claude") {
			t.Fatalf("Doctor still wants Claude: %+v", c)
		}
	}
}
