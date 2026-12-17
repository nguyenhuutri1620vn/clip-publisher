package social

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// YouTube talks to Google OAuth and the YouTube Data API v3. Zero URLs mean Google's own.
type YouTube struct {
	HTTP       *http.Client
	AuthURL    string // https://accounts.google.com/o/oauth2/v2/auth
	TokenURL   string // https://oauth2.googleapis.com/token
	APIBase    string // https://www.googleapis.com/youtube/v3
	UploadBase string // https://www.googleapis.com/upload/youtube/v3
	// LoginTimeout bounds the wait for the owner to finish the Google login page (default 5 min).
	LoginTimeout time.Duration
}

// GoogleApp is the owner's OAuth client of type "Desktop app" from Google Cloud Console.
type GoogleApp struct {
	ClientID     string
	ClientSecret string
}

// YouTubeScopes: upload videos, and read the channel name to show who is connected.
var YouTubeScopes = []string{
	"https://www.googleapis.com/auth/youtube.upload",
	"https://www.googleapis.com/auth/youtube.readonly",
}

// Privacy values of a YouTube upload.
var YouTubePrivacy = []string{"private", "unlisted", "public"}

func (y *YouTube) client() *http.Client {
	if y.HTTP != nil {
		return y.HTTP
	}
	return &http.Client{Timeout: 0} // uploads can take minutes; requests carry ctx
}

func or(v, def string) string {
	if v != "" {
		return v
	}
	return def
}

func randomString(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// Authorize runs the installed-app OAuth flow: it listens on a loopback port, has open show the
// Google consent page in the browser, waits for the redirect and returns the refresh token.
func (y *YouTube) Authorize(ctx context.Context, app GoogleApp, open func(url string) error) (string, error) {
	if strings.TrimSpace(app.ClientID) == "" || strings.TrimSpace(app.ClientSecret) == "" {
		return "", errors.New("Cần nhập Client ID và Client secret")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("Không mở được cổng để nhận kết quả đăng nhập: %w", err)
	}
	defer ln.Close()
	redirect := "http://" + ln.Addr().String()
	verifier := randomString(48)
	sum := sha256.Sum256([]byte(verifier))
	state := randomString(16)

	type result struct {
		code string
		err  error
	}
	got := make(chan result, 1)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state {
			http.Error(w, "Sai state", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		res := result{code: q.Get("code")}
		msg := "Đã kết nối YouTube. Bạn có thể đóng tab này và quay lại Clip Publisher."
		if e := q.Get("error"); e != "" || res.code == "" {
			res.err = fmt.Errorf("Google không cho phép: %s", or(e, "không có mã"))
			msg = "Chưa kết nối được YouTube (" + or(e, "không có mã") + "). Hãy thử lại trong app."
		}
		fmt.Fprintf(w, "<!doctype html><meta charset=utf-8><p style=\"font:16px sans-serif;margin:40px\">%s</p>", msg)
		select {
		case got <- res:
		default:
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	q := url.Values{
		"client_id":             {app.ClientID},
		"redirect_uri":          {redirect},
		"response_type":         {"code"},
		"scope":                 {strings.Join(YouTubeScopes, " ")},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
		"state":                 {state},
		"access_type":           {"offline"},
		"prompt":                {"consent"},
	}
	if err := open(or(y.AuthURL, "https://accounts.google.com/o/oauth2/v2/auth") + "?" + q.Encode()); err != nil {
		return "", err
	}
	timeout := y.LoginTimeout
	if timeout == 0 {
		timeout = 5 * time.Minute
	}
	var res result
	select {
	case res = <-got:
	case <-time.After(timeout):
		return "", errors.New("Hết thời gian chờ đăng nhập Google")
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if res.err != nil {
		return "", res.err
	}
	var tok struct {
		Refresh string `json:"refresh_token"`
	}
	err = y.token(ctx, url.Values{
		"code": {res.code}, "client_id": {app.ClientID}, "client_secret": {app.ClientSecret},
		"redirect_uri": {redirect}, "grant_type": {"authorization_code"}, "code_verifier": {verifier},
	}, &tok)
	if err != nil {
		return "", err
	}
	if tok.Refresh == "" {
		return "", errors.New("Google không trả refresh token; hãy thử kết nối lại")
	}
	return tok.Refresh, nil
}

// AccessToken trades the refresh token for a short-lived access token.
func (y *YouTube) AccessToken(ctx context.Context, app GoogleApp, refresh string) (string, error) {
	var tok struct {
		Access string `json:"access_token"`
	}
	err := y.token(ctx, url.Values{
		"refresh_token": {refresh}, "client_id": {app.ClientID}, "client_secret": {app.ClientSecret},
		"grant_type": {"refresh_token"},
	}, &tok)
	if err != nil {
		return "", err
	}
	return tok.Access, nil
}

func (y *YouTube) token(ctx context.Context, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, or(y.TokenURL, "https://oauth2.googleapis.com/token"),
		strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := y.client().Do(req)
	if err != nil {
		return fmt.Errorf("Không gọi được Google: %w", err)
	}
	return googleErr(readJSON(resp, out))
}

// Channel returns the title of the connected account's channel.
func (y *YouTube) Channel(ctx context.Context, access string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		or(y.APIBase, "https://www.googleapis.com/youtube/v3")+"/channels?part=snippet&mine=true", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	resp, err := y.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("Không gọi được YouTube: %w", err)
	}
	var out struct {
		Items []struct {
			Snippet struct {
				Title string `json:"title"`
			} `json:"snippet"`
		} `json:"items"`
	}
	if err := googleErr(readJSON(resp, &out)); err != nil {
		return "", err
	}
	if len(out.Items) == 0 {
		return "", errors.New("Tài khoản Google này chưa có kênh YouTube")
	}
	return out.Items[0].Snippet.Title, nil
}

// YouTubeVideo is what an upload sets.
type YouTubeVideo struct {
	Title       string
	Description string
	Tags        []string
	Privacy     string // private, unlisted or public
}

// Upload sends the mp4 with a resumable upload (one PUT) and returns the new video ID.
func (y *YouTube) Upload(ctx context.Context, access, path string, v YouTubeVideo, on Progress) (string, error) {
	body, err := openFile(path, on)
	if err != nil {
		return "", err
	}
	defer body.Close()
	meta, _ := json.Marshal(map[string]any{
		"snippet": map[string]any{
			"title": v.Title, "description": v.Description, "tags": v.Tags,
			"categoryId": "27", // Education
		},
		"status": map[string]any{"privacyStatus": or(v.Privacy, "private"), "selfDeclaredMadeForKids": false},
	})
	start, err := http.NewRequestWithContext(ctx, http.MethodPost,
		or(y.UploadBase, "https://www.googleapis.com/upload/youtube/v3")+"/videos?uploadType=resumable&part=snippet,status",
		bytes.NewReader(meta))
	if err != nil {
		return "", err
	}
	start.Header.Set("Authorization", "Bearer "+access)
	start.Header.Set("Content-Type", "application/json; charset=UTF-8")
	start.Header.Set("X-Upload-Content-Type", "video/mp4")
	start.Header.Set("X-Upload-Content-Length", strconv.FormatInt(body.total, 10))
	resp, err := y.client().Do(start)
	if err != nil {
		return "", fmt.Errorf("Không gọi được YouTube: %w", err)
	}
	loc := resp.Header.Get("Location")
	if err := googleErr(readJSON(resp, nil)); err != nil {
		return "", err
	}
	if loc == "" {
		return "", errors.New("YouTube không trả địa chỉ tải lên")
	}
	put, err := http.NewRequestWithContext(ctx, http.MethodPut, loc, body)
	if err != nil {
		return "", err
	}
	put.ContentLength = body.total
	put.Header.Set("Content-Type", "video/mp4")
	resp, err = y.client().Do(put)
	if err != nil {
		return "", fmt.Errorf("Tải video lên YouTube bị ngắt: %w", err)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := googleErr(readJSON(resp, &out)); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", errors.New("YouTube không trả mã video")
	}
	return out.ID, nil
}

// YouTubeURL is the Shorts link of a video ID.
func YouTubeURL(id string) string { return "https://www.youtube.com/shorts/" + id }

// googleErr turns Google error bodies into short Vietnamese messages.
func googleErr(err error) error {
	var ae *apiError
	if !errors.As(err, &ae) {
		return err
	}
	var body struct {
		Error any `json:"error"`
	}
	_ = json.Unmarshal([]byte(ae.Body), &body)
	switch e := body.Error.(type) {
	case string: // token endpoint: {"error":"invalid_grant",...}
		if e == "invalid_grant" {
			return fmt.Errorf("%w: Đăng nhập YouTube đã hết hạn hoặc bị thu hồi. Hãy kết nối lại trong Cài đặt", ErrReconnect)
		}
		if e == "invalid_client" {
			return errors.New("Client ID hoặc Client secret của Google không đúng")
		}
	case map[string]any: // API: {"error":{"code":403,"message":"...","errors":[{"reason":"..."}]}}
		msg, _ := e["message"].(string)
		if list, ok := e["errors"].([]any); ok {
			for _, it := range list {
				m, _ := it.(map[string]any)
				switch m["reason"] {
				case "quotaExceeded", "uploadLimitExceeded", "rateLimitExceeded":
					return errors.New("YouTube báo đã hết lượt tải lên hôm nay. Thử lại vào ngày mai")
				case "youtubeSignupRequired":
					return errors.New("Tài khoản Google này chưa có kênh YouTube")
				case "insufficientPermissions", "forbidden":
					return fmt.Errorf("%w: YouTube từ chối quyền (%s). Hãy kết nối lại trong Cài đặt", ErrReconnect, msg)
				}
			}
		}
		if ae.Status == http.StatusUnauthorized {
			return fmt.Errorf("%w: Đăng nhập YouTube không còn hợp lệ. Hãy kết nối lại trong Cài đặt", ErrReconnect)
		}
		if msg != "" {
			return fmt.Errorf("YouTube báo lỗi: %s", msg)
		}
	}
	return fmt.Errorf("YouTube báo lỗi %s", ae.Error())
}
