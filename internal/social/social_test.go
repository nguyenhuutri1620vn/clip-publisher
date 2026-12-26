package social

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func tempMP4(t *testing.T, size int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "v.mp4")
	if err := os.WriteFile(p, []byte(strings.Repeat("x", size)), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestYouTubeAuthorizeLoopback(t *testing.T) {
	var challenge string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "authorization_code" || r.Form.Get("code") != "the-code" {
			t.Errorf("token form %v", r.Form)
		}
		sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != challenge {
			t.Error("PKCE verifier does not match the challenge")
		}
		io.WriteString(w, `{"access_token":"a","refresh_token":"r-123"}`)
	}))
	defer srv.Close()
	y := &YouTube{TokenURL: srv.URL, AuthURL: "https://auth.example/o"}
	// The "browser": read the consent URL, then hit the loopback redirect as Google would.
	open := func(raw string) error {
		u, _ := url.Parse(raw)
		q := u.Query()
		challenge = q.Get("code_challenge")
		if q.Get("access_type") != "offline" || !strings.Contains(q.Get("scope"), "youtube.upload") {
			t.Errorf("auth url %s", raw)
		}
		go func() {
			resp, err := http.Get(q.Get("redirect_uri") + "/?code=the-code&state=" + q.Get("state"))
			if err == nil {
				resp.Body.Close()
			}
		}()
		return nil
	}
	refresh, err := y.Authorize(context.Background(), GoogleApp{"id", "secret"}, open)
	if err != nil || refresh != "r-123" {
		t.Fatalf("refresh %q err %v", refresh, err)
	}
}

func TestYouTubeAuthorizeDenied(t *testing.T) {
	y := &YouTube{AuthURL: "https://auth.example/o", LoginTimeout: 5 * time.Second}
	open := func(raw string) error {
		u, _ := url.Parse(raw)
		q := u.Query()
		go func() {
			resp, err := http.Get(q.Get("redirect_uri") + "/?error=access_denied&state=" + q.Get("state"))
			if err == nil {
				resp.Body.Close()
			}
		}()
		return nil
	}
	if _, err := y.Authorize(context.Background(), GoogleApp{"id", "secret"}, open); err == nil ||
		!strings.Contains(err.Error(), "access_denied") {
		t.Fatalf("err %v", err)
	}
}

func TestYouTubeExpiredRefreshNeedsReconnect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		io.WriteString(w, `{"error":"invalid_grant","error_description":"Token has been expired or revoked."}`)
	}))
	defer srv.Close()
	y := &YouTube{TokenURL: srv.URL}
	_, err := y.AccessToken(context.Background(), GoogleApp{"id", "s"}, "old")
	if !errors.Is(err, ErrReconnect) {
		t.Fatalf("err %v", err)
	}
}

func TestYouTubeUpload(t *testing.T) {
	var meta map[string]any
	var got int
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" && r.Method == http.MethodPost {
			t.Errorf("auth %q", r.Header.Get("Authorization"))
		}
		switch r.Method {
		case http.MethodPost:
			if r.URL.Query().Get("uploadType") != "resumable" || r.Header.Get("X-Upload-Content-Length") != "5000" {
				t.Errorf("start %s %v", r.URL, r.Header)
			}
			_ = json.NewDecoder(r.Body).Decode(&meta)
			w.Header().Set("Location", srv.URL+"/session/1")
		case http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			got = len(b)
			io.WriteString(w, `{"id":"abc123","status":{"uploadStatus":"uploaded"}}`)
		}
	}))
	defer srv.Close()
	y := &YouTube{UploadBase: srv.URL}
	var last int64
	id, err := y.Upload(context.Background(), "tok", tempMP4(t, 5000),
		YouTubeVideo{Title: "Ep 1 | Câu hỏi?", Description: "d #lichsuvietnam", Privacy: "public"},
		func(sent, total int64) { last = sent })
	if err != nil || id != "abc123" {
		t.Fatalf("id %q err %v", id, err)
	}
	if got != 5000 || last != 5000 {
		t.Fatalf("sent %d progress %d", got, last)
	}
	sn := meta["snippet"].(map[string]any)
	st := meta["status"].(map[string]any)
	if sn["title"] != "Ep 1 | Câu hỏi?" || st["privacyStatus"] != "public" {
		t.Fatalf("meta %v", meta)
	}
}

func TestYouTubeQuotaMessage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		io.WriteString(w, `{"error":{"code":403,"message":"quota","errors":[{"reason":"quotaExceeded"}]}}`)
	}))
	defer srv.Close()
	y := &YouTube{UploadBase: srv.URL}
	_, err := y.Upload(context.Background(), "tok", tempMP4(t, 10), YouTubeVideo{}, nil)
	if err == nil || !strings.Contains(err.Error(), "hết lượt") {
		t.Fatalf("err %v", err)
	}
}

func TestFacebookPagesAndPublish(t *testing.T) {
	var mu sync.Mutex
	var uploaded int
	var finish url.Values
	polls := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		_ = r.ParseForm()
		switch {
		case r.URL.Path == "/oauth/access_token":
			if r.Form.Get("fb_exchange_token") != "short" || r.Form.Get("client_secret") != "sec" {
				t.Errorf("exchange %v", r.Form)
			}
			io.WriteString(w, `{"access_token":"long"}`)
		case r.URL.Path == "/me/accounts":
			if r.Form.Get("access_token") != "long" {
				t.Errorf("accounts token %v", r.Form)
			}
			io.WriteString(w, `{"data":[
				{"id":"1","name":"Mất Sử","access_token":"pt1","tasks":["CREATE_CONTENT","MODERATE"]},
				{"id":"2","name":"Chỉ xem","access_token":"pt2","tasks":["ANALYZE"]}]}`)
		case r.URL.Path == "/1/video_reels" && r.Form.Get("upload_phase") == "start":
			io.WriteString(w, `{"video_id":"777","upload_url":"`+srv.URL+`/rupload/777"}`)
		case r.URL.Path == "/rupload/777":
			if r.Header.Get("Authorization") != "OAuth pt1" || r.Header.Get("offset") != "0" || r.Header.Get("file_size") != "300" {
				t.Errorf("upload headers %v", r.Header)
			}
			b, _ := io.ReadAll(r.Body)
			uploaded = len(b)
			io.WriteString(w, `{"success":true}`)
		case r.URL.Path == "/1/video_reels" && r.Form.Get("upload_phase") == "finish":
			finish = r.Form
			io.WriteString(w, `{"success":true}`)
		case r.URL.Path == "/777":
			polls++
			if polls == 1 {
				io.WriteString(w, `{"status":{"video_status":"processing","processing_phase":{"status":"in_progress"},"publishing_phase":{"publish_status":"draft"}}}`)
				return
			}
			io.WriteString(w, `{"status":{"video_status":"ready","publishing_phase":{"publish_status":"published"}},"permalink_url":"/reel/777"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	f := &Facebook{GraphBase: srv.URL, PollEvery: time.Millisecond, PollFor: 5 * time.Second}
	ctx := context.Background()
	pages, err := f.Pages(ctx, "app", "sec", "short")
	if err != nil || len(pages) != 1 || pages[0].Name != "Mất Sử" || pages[0].Token != "pt1" {
		t.Fatalf("pages %+v err %v", pages, err)
	}
	id, err := f.PublishReel(ctx, pages[0], tempMP4(t, 300), "Ep 1 | Hỏi? #matsu", nil)
	if err != nil || id != "777" {
		t.Fatalf("id %q err %v", id, err)
	}
	if uploaded != 300 || finish.Get("video_state") != "PUBLISHED" || finish.Get("description") != "Ep 1 | Hỏi? #matsu" {
		t.Fatalf("uploaded %d finish %v", uploaded, finish)
	}
	link, done, err := f.WaitPublished(ctx, pages[0], id)
	if err != nil || !done || link != "https://www.facebook.com/reel/777" {
		t.Fatalf("link %q done %v err %v", link, done, err)
	}
}

func TestFacebookErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		if strings.Contains(r.URL.Path, "video_reels") {
			io.WriteString(w, `{"error":{"message":"Error validating access token","type":"OAuthException","code":190}}`)
			return
		}
		io.WriteString(w, `{"status":{"video_status":"error","processing_phase":{"status":"error","error":{"message":"too long"}}}}`)
	}))
	defer srv.Close()
	f := &Facebook{GraphBase: srv.URL}
	_, err := f.PublishReel(context.Background(), FBPage{ID: "1", Token: "x"}, tempMP4(t, 10), "d", nil)
	if !errors.Is(err, ErrReconnect) {
		t.Fatalf("err %v", err)
	}
}

func TestFacebookProcessingError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"status":{"video_status":"error","processing_phase":{"status":"error","error":{"message":"too long"}}}}`)
	}))
	defer srv.Close()
	f := &Facebook{GraphBase: srv.URL}
	_, _, err := f.WaitPublished(context.Background(), FBPage{ID: "1", Token: "x"}, "9")
	if err == nil || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("err %v", err)
	}
}

func TestMemSecrets(t *testing.T) {
	var s MemSecrets
	_ = s.Set("a", "1")
	if v, _ := s.Get("a"); v != "1" {
		t.Fatal(v)
	}
	_ = s.Delete("a")
	if v, _ := s.Get("a"); v != "" {
		t.Fatal(v)
	}
}
