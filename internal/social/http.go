package social

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
)

// ErrReconnect means the saved login no longer works and the owner must connect again.
var ErrReconnect = errors.New("reconnect")

// Progress reports bytes sent of total.
type Progress func(sent, total int64)

// fileBody opens path for upload, reporting progress as it is read.
type fileBody struct {
	f     *os.File
	total int64
	sent  atomic.Int64
	on    Progress
}

func openFile(path string, on Progress) (*fileBody, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("Không mở được file video: %w", err)
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if on == nil {
		on = func(int64, int64) {}
	}
	return &fileBody{f: f, total: st.Size(), on: on}, nil
}

func (b *fileBody) Read(p []byte) (int, error) {
	n, err := b.f.Read(p)
	if n > 0 {
		b.on(b.sent.Add(int64(n)), b.total)
	}
	return n, err
}

func (b *fileBody) Close() error { return b.f.Close() }

// readJSON decodes a 2xx body into out; anything else becomes an apiError.
func readJSON(resp *http.Response, out any) error {
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		return &apiError{Status: resp.StatusCode, Body: string(body)}
	}
	if out == nil || len(body) == 0 {
		return nil
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("phản hồi không đọc được: %w", err)
	}
	return nil
}

// apiError is a non-2xx answer; Body is kept to find the platform's error reason.
type apiError struct {
	Status int
	Body   string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("HTTP %d: %s", e.Status, short(e.Body, 300))
}

func short(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
