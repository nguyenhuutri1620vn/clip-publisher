package llm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

func noKeys(string) (string, error) { return "", nil }

func oneKey(k string) Keys { return func(string) (string, error) { return k, nil } }

// noWait records the pauses instead of taking them.
func noWait(t *testing.T) *[]time.Duration {
	t.Helper()
	var got []time.Duration
	old := sleep
	sleep = func(ctx context.Context, d time.Duration) error { got = append(got, d); return ctx.Err() }
	t.Cleanup(func() { sleep = old })
	return &got
}

func openAI(url, model string) config.Settings {
	return config.Settings{AIProvider: config.ProviderOpenAI, AIBaseURL: url, AIModel: model}
}

func TestNewPicksTheProvider(t *testing.T) {
	for p, want := range map[string]string{"": "Claude", "claude": "Claude", "gemini": "Gemini", "ollama": "Ollama", "openai": "Dịch vụ AI"} {
		if got := New(config.Settings{AIProvider: p}, nil, noKeys).Name(); got != want {
			t.Errorf("%q: %s, want %s", p, got, want)
		}
	}
}

func TestChatAPIAsk(t *testing.T) {
	var auth, path string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth, path = r.Header.Get("Authorization"), r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&body)
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"ok\":true}"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	got, err := New(openAI(srv.URL+"/v1/", "m1"), nil, oneKey("k-1")).Ask(context.Background(), Request{Prompt: "xin chào", Timeout: time.Second})
	if err != nil || got != `{"ok":true}` {
		t.Fatalf("%q %v", got, err)
	}
	if auth != "Bearer k-1" || path != "/v1/chat/completions" || body["model"] != "m1" {
		t.Fatalf("%s %s %v", auth, path, body)
	}
	if msg := body["messages"].([]any)[0].(map[string]any); msg["content"] != "xin chào" {
		t.Fatalf("%v", msg)
	}
}

func TestImageIsAttached(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.png"), []byte("PNG"), 0o644); err != nil {
		t.Fatal(err)
	}
	var raw string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		raw = string(b)
		io.WriteString(w, `{"choices":[{"message":{"content":"x"}}],"message":{"content":"x"}}`)
	}))
	defer srv.Close()
	r := Request{Prompt: "p", Image: "a.png", Dir: dir, Timeout: time.Second}
	if _, err := New(openAI(srv.URL, "m"), nil, noKeys).Ask(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, "data:image/png;base64,UE5H") {
		t.Fatal(raw)
	}
	set := config.Settings{AIProvider: config.ProviderOllama, AIBaseURL: srv.URL}
	if _, err := New(set, nil, noKeys).Ask(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(raw, `"images":["UE5H"]`) {
		t.Fatal(raw)
	}
}

func TestBusyServiceIsAskedAgain(t *testing.T) {
	waits := noWait(t)
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		switch n {
		case 1:
			w.WriteHeader(429)
			io.WriteString(w, `[{"error":{"message":"slow down","details":[{"retryDelay":"12s"}]}}]`)
		case 2:
			w.WriteHeader(503)
		default:
			io.WriteString(w, `{"choices":[{"message":{"content":"x"}}]}`)
		}
	}))
	defer srv.Close()
	got, err := New(openAI(srv.URL, "m"), nil, noKeys).Ask(context.Background(), Request{Prompt: "p", Timeout: time.Minute})
	if err != nil || got != "x" || n != 3 {
		t.Fatalf("%q %v after %d calls", got, err, n)
	}
	if len(*waits) != 2 || (*waits)[0] != 13*time.Second || (*waits)[1] != 10*time.Second {
		t.Fatalf("waits %v", *waits)
	}
}

func TestErrorsAreExplained(t *testing.T) {
	noWait(t)
	for _, c := range []struct {
		code int
		body string
		want string
		n    int
	}{
		{429, `{"error":{"message":"quota","details":[{"retryDelay":"40000s"}]}}`, "hết lượt gọi", 1}, // out for the day: no point in waiting
		{429, `{"error":{"message":"quota"}}`, "hết lượt gọi", busyTries},
		{401, `{"error":"no"}`, "không nhận API key", 1},
		{400, `[{"error":{"message":"API key not valid."}}]`, "không nhận API key", 1},
		{404, `{"error":{"message":"no such model"}}`, "không có model này", 1},
		{500, `oops`, "quá tải", busyTries},
		{400, `{"error":{"message":"bad"}}`, "mã 400: bad", 1},
	} {
		n := 0
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n++
			w.WriteHeader(c.code)
			io.WriteString(w, c.body)
		}))
		_, err := New(openAI(srv.URL, "m"), nil, oneKey("secret-key")).Ask(context.Background(), Request{Prompt: "p", Timeout: time.Minute})
		srv.Close()
		if err == nil || !strings.Contains(err.Error(), c.want) || n != c.n {
			t.Errorf("%d %s: %v after %d calls", c.code, c.body, err, n)
		}
		if err != nil && strings.Contains(err.Error(), "secret-key") {
			t.Error("the key is in the message")
		}
	}
}

func TestMissingKeyModelOrSafeAddress(t *testing.T) {
	ask := func(s config.Settings, k Keys) string {
		_, err := New(s, nil, k).Ask(context.Background(), Request{Prompt: "p", Timeout: time.Second})
		if err == nil {
			return ""
		}
		return err.Error()
	}
	for want, got := range map[string]string{
		"chưa có API key của Gemini": ask(config.Settings{AIProvider: config.ProviderGemini}, noKeys),
		"chưa chọn model":            ask(openAI("https://ai.example", ""), noKeys),
		"chưa có địa chỉ":            ask(openAI("", "m"), noKeys),
		"phải bắt đầu bằng https://": ask(openAI("http://ai.example/v1", "m"), oneKey("k")),
		"Ollama chưa chạy":           ask(config.Settings{AIProvider: config.ProviderOllama, AIBaseURL: "http://127.0.0.1:1"}, noKeys),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("want %q, got %q", want, got)
		}
	}
}

func TestKeyDoesNotFollowARedirect(t *testing.T) {
	hit := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	}))
	defer srv.Close()
	if _, err := New(openAI(srv.URL, "m"), nil, oneKey("k")).Ask(context.Background(), Request{Prompt: "p", Timeout: time.Second}); err == nil || hit {
		t.Fatalf("err %v, followed %v", err, hit)
	}
}

func TestTimeoutAndCancel(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		select {
		case <-stop:
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	defer close(stop)
	a := New(openAI(srv.URL, "m"), nil, noKeys)
	if _, err := a.Ask(context.Background(), Request{Prompt: "p", Timeout: 50 * time.Millisecond}); err == nil || !strings.Contains(err.Error(), "quá thời gian") {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(50*time.Millisecond, cancel)
	if _, err := a.Ask(ctx, Request{Prompt: "p", Timeout: time.Minute}); err != ErrCanceled {
		t.Fatal(err)
	}
}

func TestOllamaGetsAWindowForThePrompt(t *testing.T) {
	var body struct {
		Model   string
		Format  string
		Stream  bool
		Options struct {
			NumCtx int `json:"num_ctx"`
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&body)
		io.WriteString(w, `{"message":{"content":"{}"},"done_reason":"stop"}`)
	}))
	defer srv.Close()
	set := config.Settings{AIProvider: config.ProviderOllama, AIBaseURL: srv.URL, AIModel: "small"}
	if _, err := New(set, nil, noKeys).Ask(context.Background(), Request{Prompt: strings.Repeat("à", 27000), Timeout: time.Second}); err != nil {
		t.Fatal(err)
	}
	if body.Model != "small" || body.Format != "json" || body.Stream || body.Options.NumCtx != 24576 {
		t.Fatalf("%+v", body)
	}
}

func TestCutAnswersAreErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"{"},"finish_reason":"length"}],"message":{"content":"{"},"done_reason":"length"}`)
	}))
	defer srv.Close()
	for _, s := range []config.Settings{openAI(srv.URL, "m"), {AIProvider: config.ProviderOllama, AIBaseURL: srv.URL}} {
		if _, err := New(s, nil, noKeys).Ask(context.Background(), Request{Prompt: "p", Timeout: time.Second}); err == nil || !strings.Contains(err.Error(), "bị cắt") {
			t.Fatal(err)
		}
	}
}

func TestModels(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/models":
			io.WriteString(w, `{"data":[{"id":"models/gemini-helium"},{"id":"models/gemini-3.8-flash-tts"}]}`)
		case "/api/tags":
			io.WriteString(w, `{"models":[{"name":"qwen3:8b"}]}`)
		}
	}))
	defer srv.Close()
	got, err := Models(context.Background(), New(openAI(srv.URL, ""), nil, noKeys))
	if err != nil || strings.Join(got, ",") != "gemini-helium,gemini-3.8-flash-tts" {
		t.Fatal(got, err)
	}
	got, err = Models(context.Background(), New(config.Settings{AIProvider: config.ProviderOllama, AIBaseURL: srv.URL}, nil, noKeys))
	if err != nil || strings.Join(got, ",") != "qwen3:8b" {
		t.Fatal(got, err)
	}
	if got, err := Models(context.Background(), New(config.Settings{}, nil, noKeys)); got != nil || err != nil {
		t.Fatal(got, err)
	}
	for id, text := range map[string]bool{"gemini-helium": true, "gemini-4-hydrogen": true, "gemini-3.5-flash-lite": true, "gemini-nano-banana-3": false, "gemini-4-live": false, "gemini-embedding-2": false} {
		if notText.MatchString(id) == text {
			t.Errorf("%s: wrong side of the filter", id)
		}
	}
}

type spy struct{ cmd runner.Cmd }

func (s *spy) Run(_ context.Context, c runner.Cmd, _ func(string)) (runner.Result, error) {
	s.cmd = c
	return runner.Result{Output: `{"type":"result","result":"hi"}`}, nil
}

func TestClaudeCommandLine(t *testing.T) {
	r := &spy{}
	a := New(config.Settings{ClaudeBin: "/x/claude", ClaudeModel: "haiku"}, r, noKeys)
	if got, err := a.Ask(context.Background(), Request{Prompt: "p"}); err != nil || got != "hi" {
		t.Fatal(got, err)
	}
	args := strings.Join(r.cmd.Args, " ")
	if r.cmd.Name != "/x/claude" || r.cmd.Dir != os.TempDir() || !strings.Contains(args, "--model haiku") || strings.Contains(args, "Read") {
		t.Fatalf("%+v", r.cmd)
	}
	if _, err := a.Ask(context.Background(), Request{Prompt: "p", Image: "a.png", Dir: "/d", SkipModel: true}); err != nil {
		t.Fatal(err)
	}
	args = strings.Join(r.cmd.Args, " ")
	if r.cmd.Dir != "/d" || strings.Contains(args, "--model") || !strings.Contains(args, "--allowedTools Read") {
		t.Fatalf("%+v", r.cmd)
	}
}
