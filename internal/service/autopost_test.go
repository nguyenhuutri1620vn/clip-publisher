package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"clip-publisher/internal/social"
)

// fakePlatforms serves the Google token, YouTube and Graph API endpoints the app calls.
type fakePlatforms struct {
	mu      sync.Mutex
	ytMeta  map[string]any
	fbDesc  string
	srv     *httptest.Server
	ytCalls int
}

func newFakePlatforms(t *testing.T) *fakePlatforms {
	f := &fakePlatforms{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		_ = r.ParseForm()
		p := r.URL.Path
		switch {
		case p == "/token":
			io.WriteString(w, `{"access_token":"acc","refresh_token":"ref"}`)
		case p == "/yt/channels":
			io.WriteString(w, `{"items":[{"snippet":{"title":"Mất Sử"}}]}`)
		case p == "/up/videos":
			_ = json.NewDecoder(r.Body).Decode(&f.ytMeta)
			w.Header().Set("Location", f.srv.URL+"/up/session")
		case p == "/up/session":
			io.Copy(io.Discard, r.Body)
			f.ytCalls++
			io.WriteString(w, `{"id":"yt1"}`)
		case p == "/fb/oauth/access_token":
			io.WriteString(w, `{"access_token":"long"}`)
		case p == "/fb/me/accounts":
			io.WriteString(w, `{"data":[{"id":"55","name":"Mất Sử","access_token":"pt","tasks":["CREATE_CONTENT"]}]}`)
		case p == "/fb/55":
			io.WriteString(w, `{"name":"Mất Sử"}`)
		case p == "/fb/55/video_reels" && r.Form.Get("upload_phase") == "start":
			io.WriteString(w, `{"video_id":"900","upload_url":"`+f.srv.URL+`/rup/900"}`)
		case p == "/rup/900":
			io.Copy(io.Discard, r.Body)
			io.WriteString(w, `{"success":true}`)
		case p == "/fb/55/video_reels":
			f.fbDesc = r.Form.Get("description")
			io.WriteString(w, `{"success":true}`)
		case p == "/fb/900":
			io.WriteString(w, `{"status":{"video_status":"ready","publishing_phase":{"publish_status":"published"}},"permalink_url":"/reel/900"}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func TestAutoPostYouTubeAndFacebook(t *testing.T) {
	e := setup(t)
	f := newFakePlatforms(t)
	secs := 120.0
	e.svc.d.YouTube = &social.YouTube{AuthURL: "https://auth.example", TokenURL: f.srv.URL + "/token",
		APIBase: f.srv.URL + "/yt", UploadBase: f.srv.URL + "/up", LoginTimeout: 5 * time.Second}
	e.svc.d.Facebook = &social.Facebook{GraphBase: f.srv.URL + "/fb", PollEvery: time.Millisecond}
	e.svc.d.VideoSeconds = func(context.Context, string) (float64, error) { return secs, nil }

	id := e.create(t)
	if err := e.svc.Render(id); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	if err := e.svc.AutoPost(id, "youtube"); err == nil || !strings.Contains(err.Error(), "kết nối") {
		t.Fatalf("posted without an account: %v", err)
	}
	if err := e.svc.AutoPost(id, "tiktok"); err == nil {
		t.Fatal("tiktok cannot be posted automatically")
	}

	browser := func(raw string) error {
		u, _ := url.Parse(raw)
		q := u.Query()
		go func() {
			if resp, err := http.Get(q.Get("redirect_uri") + "/?code=c&state=" + q.Get("state")); err == nil {
				resp.Body.Close()
			}
		}()
		return nil
	}
	ch, err := e.svc.ConnectYouTube(context.Background(), " cid ", "csecret", browser)
	if err != nil || ch != "Mất Sử" {
		t.Fatalf("channel %q err %v", ch, err)
	}
	if st := e.svc.SocialStatus(); !st.YouTube.Connected || st.YouTube.Privacy != "private" || st.YouTube.ClientID != "cid" {
		t.Fatalf("%+v", st.YouTube)
	}
	if err := e.svc.AutoPost(id, "youtube"); err == nil || !strings.Contains(err.Error(), "caption") {
		t.Fatalf("posted without caption: %v", err)
	}
	if err := e.svc.SaveCaption(id, "Ep 44 | Vì sao nỏ thần mất linh? #lichsuvietnam #matsu"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.SetYouTubePrivacy("public"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.AutoPost(id, "youtube"); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	d, _ := e.svc.Detail(id)
	yt := d.Posts[1]
	if !yt.Posted || yt.URL != "https://www.youtube.com/shorts/yt1" || yt.Auto != nil {
		t.Fatalf("%+v", yt)
	}
	sn := f.ytMeta["snippet"].(map[string]any)
	if sn["title"] != "Ep 44 | Vì sao nỏ thần mất linh? #Shorts" || !strings.Contains(sn["description"].(string), "#matsu") ||
		f.ytMeta["status"].(map[string]any)["privacyStatus"] != "public" {
		t.Fatalf("%v", f.ytMeta)
	}
	if err := e.svc.AutoPost(id, "youtube"); err == nil {
		t.Fatal("posted twice")
	}

	pages, err := e.svc.FacebookPages(context.Background(), "app", "sec", "short")
	if err != nil || len(pages) != 1 {
		t.Fatalf("%v %v", pages, err)
	}
	if err := e.svc.ConnectFacebook(context.Background(), "55"); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.AutoPost(id, "facebook"); err != nil {
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	d, _ = e.svc.Detail(id)
	if fb := d.Posts[2]; fb.Posted || fb.Auto == nil || fb.Auto.State != "failed" || !strings.Contains(fb.Auto.Error, "90 giây") {
		t.Fatalf("a 120 s video went to Facebook: %+v %+v", fb, fb.Auto)
	}
	secs = 75
	if err := e.svc.AutoPost(id, "facebook"); err != nil { // a failed post can be retried
		t.Fatal(err)
	}
	e.svc.WaitIdle()
	d, _ = e.svc.Detail(id)
	if fb := d.Posts[2]; !fb.Posted || fb.URL != "https://www.facebook.com/reel/900" || fb.Auto != nil {
		t.Fatalf("%+v", fb)
	}
	if !strings.HasPrefix(f.fbDesc, "Ep 44 |") {
		t.Fatalf("description %q", f.fbDesc)
	}

	if err := e.svc.DisconnectYouTube(); err != nil {
		t.Fatal(err)
	}
	if st := e.svc.SocialStatus(); st.YouTube.Connected || !st.Facebook.Connected || st.Facebook.Page != "Mất Sử" {
		t.Fatalf("%+v", st)
	}
}

func TestYouTubeTitle(t *testing.T) {
	cases := map[string]string{
		"Ep 3 | Ai dựng cầu? #lichsuvietnam #matsu": "Ep 3 | Ai dựng cầu? #Shorts",
		"#lichsuvietnam":        "Fallback #Shorts",
		"Giữa #tag câu vẫn còn": "Giữa câu vẫn còn #Shorts",
	}
	for in, want := range cases {
		if got := youtubeTitle(in, "Fallback"); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("á", 150)
	if got := youtubeTitle(long, ""); len([]rune(got)) > 100 || !strings.HasSuffix(got, " #Shorts") {
		t.Errorf("len %d %q", len([]rune(got)), got)
	}
	if d := youtubeDescription("Câu hỏi? #matsu"); d != "Câu hỏi? #matsu #Shorts" {
		t.Errorf("description %q", d)
	}
	if d := youtubeDescription("Có sẵn #shorts"); d != "Có sẵn #shorts" {
		t.Errorf("description %q", d)
	}
}

func TestCancelYouTubeLogin(t *testing.T) {
	e := setup(t)
	opened := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := e.svc.ConnectYouTube(context.Background(), "id", "secret", func(string) error { close(opened); return nil })
		done <- err
	}()
	<-opened
	e.svc.CancelConnectYouTube()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "huỷ") {
			t.Fatalf("err %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("login kept waiting after cancel")
	}
}
