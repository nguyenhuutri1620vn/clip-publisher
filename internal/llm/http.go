package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	geminiBase = "https://generativelanguage.googleapis.com/v1beta/openai"
	maxReply   = 16 << 20
	// busyTries is how often a rate-limited or overloaded service is asked in all.
	busyTries = 4
	// longestWait: a service that wants a longer pause has run out for the day.
	longestWait = 90 * time.Second
)

// sleep waits between tries (tests replace it).
var sleep = func(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// statusError is a reply other than 200.
type statusError struct {
	code  int
	body  string
	after time.Duration // the pause the service asked for (0 = it did not say)
}

func (e *statusError) Error() string { return fmt.Sprintf("mã %d: %s", e.code, e.body) }

// do sends one JSON request and decodes the reply into out.
func do(ctx context.Context, method, u, key string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	res, err := client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) { // the address is not useful to the owner; the cause is
			err = ue.Err
		}
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxReply))
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return &statusError{code: res.StatusCode, body: errorText(raw), after: retryAfter(res.Header, raw)}
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("trả về dữ liệu không đọc được: %w", err)
	}
	return nil
}

// client never follows a redirect: the key and the script go only to the address in Settings.
var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// errorText finds the message in an error body: {"error":{"message":…}}, {"error":"…"}, or a list of those.
func errorText(raw []byte) string {
	s := strings.TrimSpace(string(raw))
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil && len(list) > 0 {
		raw = list[0]
	}
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(raw, &e) == nil && len(e.Error) > 0 {
		var o struct {
			Message string `json:"message"`
		}
		var t string
		if json.Unmarshal(e.Error, &o) == nil && o.Message != "" {
			s = o.Message
		} else if json.Unmarshal(e.Error, &t) == nil && t != "" {
			s = t
		}
	}
	if r := []rune(s); len(r) > 300 {
		s = string(r[:300]) + "…"
	}
	return s
}

var retryDelay = regexp.MustCompile(`"retryDelay"\s*:\s*"([0-9.]+)s"`)

func retryAfter(h http.Header, raw []byte) time.Duration {
	v := h.Get("Retry-After")
	if m := retryDelay.FindSubmatch(raw); m != nil {
		v = string(m[1])
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || f <= 0 {
		return 0
	}
	return time.Duration(f * float64(time.Second))
}

// patient repeats call while the service is busy.
func patient(ctx context.Context, call func() error) error {
	wait := 5 * time.Second
	for try := 1; ; try++ {
		err := call()
		var se *statusError
		if err == nil || !errors.As(err, &se) || try == busyTries {
			return err
		}
		if se.code != http.StatusTooManyRequests && se.code < 500 {
			return err
		}
		d := wait
		if se.after > 0 {
			d = se.after + time.Second
		}
		if d > longestWait {
			return err
		}
		if sleep(ctx, d) != nil {
			return ctx.Err()
		}
		wait *= 2
	}
}

// explain turns a failure into a message for the owner.
func explain(ctx context.Context, name string, timeout time.Duration, err error) error {
	var se *statusError
	var ne net.Error
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return ErrCanceled
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout():
		return timeoutError(name, timeout)
	case errors.As(err, &se):
		switch {
		case se.code == http.StatusTooManyRequests:
			return fmt.Errorf("%s báo hết lượt gọi (giới hạn theo phút hoặc theo ngày). Chờ rồi thử lại, hoặc đổi model trong Cài đặt. Chi tiết: %s", name, se.body)
		case se.code == http.StatusUnauthorized, se.code == http.StatusForbidden, strings.Contains(strings.ToLower(se.body), "api key"):
			return fmt.Errorf("%s không nhận API key. Kiểm tra lại key trong Cài đặt. Chi tiết: %s", name, se.body)
		case se.code == http.StatusNotFound:
			return fmt.Errorf("%s không có model này hoặc sai địa chỉ. Chọn lại trong Cài đặt. Chi tiết: %s", name, se.body)
		case se.code >= 500:
			return fmt.Errorf("%s đang quá tải hoặc gặp sự cố (mã %d). Thử lại sau. Chi tiết: %s", name, se.code, se.body)
		}
		return fmt.Errorf("%s báo lỗi, mã %d: %s", name, se.code, se.body)
	}
	return fmt.Errorf("không gọi được %s: %w", name, err)
}

func withTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, d)
}

func readImage(r Request) (string, error) {
	if r.Image == "" {
		return "", nil
	}
	b, err := os.ReadFile(filepath.Join(r.Dir, r.Image))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}

// ---- the OpenAI chat API (Gemini, OpenRouter, Groq, LM Studio…) ----

// notText matches Gemini models that do not answer with text.
var notText = regexp.MustCompile(`image|tts|live|embedding|transcribe|banana|robotics|omni|decision|audio|veo|imagen|lyria|aqa|computer-use`)

type chatAPI struct {
	name, base, model string
	key               func() (string, error)
	needKey           bool
}

func (c *chatAPI) Name() string { return c.name }

// secureBase refuses to send a key in clear text over the network.
func secureBase(base string) (string, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(base), "/"))
	if err != nil || u.Host == "" {
		return "", errors.New("chưa có địa chỉ dịch vụ AI. Điền trong Cài đặt")
	}
	if u.Scheme == "https" || u.Scheme == "http" && isLocal(u.Hostname()) {
		return u.String(), nil
	}
	return "", errors.New("địa chỉ dịch vụ AI phải bắt đầu bằng https:// (http:// chỉ dùng cho máy này)")
}

func isLocal(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

func (c *chatAPI) prepare() (base, key string, err error) {
	if base, err = secureBase(c.base); err != nil {
		return "", "", err
	}
	if key, err = c.key(); err != nil {
		return "", "", err
	}
	if key == "" && c.needKey {
		return "", "", fmt.Errorf("chưa có API key của %s. Điền trong Cài đặt", c.name)
	}
	return base, key, nil
}

func (c *chatAPI) Ask(ctx context.Context, r Request) (string, error) {
	base, key, err := c.prepare()
	if err != nil {
		return "", err
	}
	if c.model == "" {
		return "", errors.New("chưa chọn model AI. Chọn trong Cài đặt")
	}
	img, err := readImage(r)
	if err != nil {
		return "", err
	}
	var content any = r.Prompt
	if img != "" {
		content = []any{
			map[string]any{"type": "text", "text": r.Prompt},
			map[string]any{"type": "image_url", "image_url": map[string]string{"url": "data:image/png;base64," + img}},
		}
	}
	in := map[string]any{"model": c.model, "messages": []any{map[string]any{"role": "user", "content": content}}}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}
	cctx, cancel := withTimeout(ctx, r.Timeout)
	defer cancel()
	if err := patient(cctx, func() error { return do(cctx, http.MethodPost, base+"/chat/completions", key, in, &out) }); err != nil {
		return "", explain(ctx, c.name, r.Timeout, err)
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", fmt.Errorf("%s không trả lời", c.name)
	}
	if out.Choices[0].FinishReason == "length" {
		return "", fmt.Errorf("câu trả lời của %s bị cắt vì quá dài", c.name)
	}
	return out.Choices[0].Message.Content, nil
}

func (c *chatAPI) models(ctx context.Context) ([]string, error) {
	base, key, err := c.prepare()
	if err != nil {
		return nil, err
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := do(ctx, http.MethodGet, base+"/models", key, nil, &out); err != nil {
		return nil, explain(ctx, c.name, modelsTimeout, err)
	}
	ids := make([]string, 0, len(out.Data))
	for _, m := range out.Data {
		id := strings.TrimPrefix(m.ID, "models/")
		if c.base == geminiBase && notText.MatchString(id) {
			continue
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// ---- Ollama (models on this Mac) ----

type ollama struct{ base, model string }

func (*ollama) Name() string { return "Ollama" }

// answerTokens is the room left for the answer: a whole 3D script is up to about 9,000 tokens.
const answerTokens = 10240

// contextTokens sizes the window for a prompt: Vietnamese and JSON run near 2.5 characters a
// token, plus room for the answer. Ollama's own default (4096) would silently cut the prompt.
func contextTokens(prompt string) int {
	n := len([]rune(prompt))*2/5 + answerTokens
	return (n + 4095) / 4096 * 4096
}

func (o *ollama) Ask(ctx context.Context, r Request) (string, error) {
	base, err := secureBase(o.base)
	if err != nil {
		return "", err
	}
	img, err := readImage(r)
	if err != nil {
		return "", err
	}
	msg := map[string]any{"role": "user", "content": r.Prompt}
	if img != "" {
		msg["images"] = []string{img}
	}
	in := map[string]any{
		"model": o.model, "messages": []any{msg}, "stream": false, "format": "json", "think": false,
		"keep_alive": "1m", // long enough for a repair round, then the memory goes back to the render
		"options":    map[string]any{"num_ctx": contextTokens(r.Prompt)},
	}
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		DoneReason string `json:"done_reason"`
	}
	cctx, cancel := withTimeout(ctx, r.Timeout)
	defer cancel()
	if err := do(cctx, http.MethodPost, base+"/api/chat", "", in, &out); err != nil {
		return "", o.explain(ctx, r.Timeout, err)
	}
	if strings.TrimSpace(out.Message.Content) == "" {
		return "", errors.New("Ollama không trả lời")
	}
	if out.DoneReason == "length" {
		return "", errors.New("câu trả lời của Ollama bị cắt vì quá dài")
	}
	return out.Message.Content, nil
}

func (o *ollama) explain(ctx context.Context, timeout time.Duration, err error) error {
	var oe *net.OpError
	if errors.As(err, &oe) && oe.Op == "dial" {
		return errors.New("Ollama chưa chạy. Mở app Ollama rồi thử lại")
	}
	return explain(ctx, "Ollama", timeout, err)
}

func (o *ollama) models(ctx context.Context) ([]string, error) {
	base, err := secureBase(o.base)
	if err != nil {
		return nil, err
	}
	var out struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := do(ctx, http.MethodGet, base+"/api/tags", "", nil, &out); err != nil {
		return nil, o.explain(ctx, modelsTimeout, err)
	}
	ids := make([]string, 0, len(out.Models))
	for _, m := range out.Models {
		ids = append(ids, m.Name)
	}
	return ids, nil
}

const modelsTimeout = 15 * time.Second

// Models lists what the chosen provider offers (for Claude: the names its CLI takes).
func Models(ctx context.Context, a Asker) ([]string, error) {
	l, ok := a.(interface {
		models(context.Context) ([]string, error)
	})
	if !ok {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, modelsTimeout)
	defer cancel()
	return l.models(ctx)
}
