package social

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// GraphVersion is the Graph API version the app was written against (latest in Nov 2026).
const GraphVersion = "v27.0"

// FacebookPermissions are the ones the owner grants in Graph API Explorer.
var FacebookPermissions = []string{"pages_show_list", "pages_read_engagement", "pages_manage_posts"}

// Facebook publishes Reels to a Page through the Graph API. Zero values mean Meta's own.
type Facebook struct {
	HTTP      *http.Client
	GraphBase string        // https://graph.facebook.com/v27.0
	PollEvery time.Duration // status checks after publishing (default 5 s)
	PollFor   time.Duration // how long to wait for Facebook to finish processing (default 5 min)
}

// FBPage is a Page the owner can post to; Token is a Page access token.
type FBPage struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Token string `json:"-"`
}

func (f *Facebook) client() *http.Client {
	if f.HTTP != nil {
		return f.HTTP
	}
	return &http.Client{}
}

func (f *Facebook) graph() string { return or(f.GraphBase, "https://graph.facebook.com/"+GraphVersion) }

func (f *Facebook) do(ctx context.Context, method, rawURL string, form url.Values, out any) error {
	var req *http.Request
	var err error
	if method == http.MethodGet {
		req, err = http.NewRequestWithContext(ctx, method, rawURL+"?"+form.Encode(), nil)
	} else {
		req, err = http.NewRequestWithContext(ctx, method, rawURL, strings.NewReader(form.Encode()))
		if req != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	}
	if err != nil {
		return err
	}
	resp, err := f.client().Do(req)
	if err != nil {
		return fmt.Errorf("Không gọi được Facebook: %w", err)
	}
	return graphErr(readJSON(resp, out))
}

// Pages trades the short-lived user token from Graph API Explorer for a long-lived one, then
// lists the Pages the owner can post to. Page tokens made from a long-lived user token do not
// expire. The app secret is used here only and never stored.
func (f *Facebook) Pages(ctx context.Context, appID, appSecret, userToken string) ([]FBPage, error) {
	appID, appSecret, userToken = strings.TrimSpace(appID), strings.TrimSpace(appSecret), strings.TrimSpace(userToken)
	if appID == "" || appSecret == "" || userToken == "" {
		return nil, errors.New("Cần nhập App ID, App secret và User token")
	}
	var long struct {
		Token string `json:"access_token"`
	}
	err := f.do(ctx, http.MethodGet, f.graph()+"/oauth/access_token", url.Values{
		"grant_type": {"fb_exchange_token"}, "client_id": {appID}, "client_secret": {appSecret},
		"fb_exchange_token": {userToken},
	}, &long)
	if err != nil {
		return nil, err
	}
	var list struct {
		Data []struct {
			ID    string   `json:"id"`
			Name  string   `json:"name"`
			Token string   `json:"access_token"`
			Tasks []string `json:"tasks"`
		} `json:"data"`
	}
	err = f.do(ctx, http.MethodGet, f.graph()+"/me/accounts", url.Values{
		"fields": {"id,name,access_token,tasks"}, "access_token": {long.Token}, "limit": {"100"},
	}, &list)
	if err != nil {
		return nil, err
	}
	var out []FBPage
	for _, p := range list.Data {
		if p.Token != "" && (len(p.Tasks) == 0 || slices.Contains(p.Tasks, "CREATE_CONTENT")) {
			out = append(out, FBPage{ID: p.ID, Name: p.Name, Token: p.Token})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("Không thấy Page nào bạn được đăng bài. Khi tạo token, hãy cấp quyền " +
			strings.Join(FacebookPermissions, ", ") + " và chọn Page của kênh")
	}
	return out, nil
}

// PageName checks a saved Page token still works and returns the Page name.
func (f *Facebook) PageName(ctx context.Context, page FBPage) (string, error) {
	var out struct {
		Name string `json:"name"`
	}
	err := f.do(ctx, http.MethodGet, f.graph()+"/"+page.ID, url.Values{"fields": {"name"}, "access_token": {page.Token}}, &out)
	return out.Name, err
}

// PublishReel uploads the mp4 and publishes it as a Reel on the Page with description as its
// text. It returns the video ID once Facebook accepted it; processing goes on afterwards.
func (f *Facebook) PublishReel(ctx context.Context, page FBPage, path, description string, on Progress) (string, error) {
	var start struct {
		VideoID   string `json:"video_id"`
		UploadURL string `json:"upload_url"`
	}
	reels := f.graph() + "/" + page.ID + "/video_reels"
	if err := f.do(ctx, http.MethodPost, reels, url.Values{
		"upload_phase": {"start"}, "access_token": {page.Token},
	}, &start); err != nil {
		return "", err
	}
	if start.VideoID == "" || start.UploadURL == "" {
		return "", errors.New("Facebook không trả chỗ tải video lên")
	}
	body, err := openFile(path, on)
	if err != nil {
		return "", err
	}
	defer body.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, start.UploadURL, body)
	if err != nil {
		return "", err
	}
	req.ContentLength = body.total
	req.Header.Set("Authorization", "OAuth "+page.Token)
	req.Header.Set("offset", "0")
	req.Header.Set("file_size", strconv.FormatInt(body.total, 10))
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := f.client().Do(req)
	if err != nil {
		return "", fmt.Errorf("Tải video lên Facebook bị ngắt: %w", err)
	}
	if err := graphErr(readJSON(resp, nil)); err != nil {
		return "", err
	}
	if err := f.do(ctx, http.MethodPost, reels, url.Values{
		"upload_phase": {"finish"}, "video_state": {"PUBLISHED"}, "video_id": {start.VideoID},
		"description": {description}, "access_token": {page.Token},
	}, nil); err != nil {
		return "", err
	}
	return start.VideoID, nil
}

// WaitPublished polls the Reel until Facebook has published it, then returns its link. If it is
// still processing when PollFor runs out, it returns the link with done=false.
func (f *Facebook) WaitPublished(ctx context.Context, page FBPage, videoID string) (link string, done bool, err error) {
	every, limit := f.PollEvery, f.PollFor
	if every == 0 {
		every = 5 * time.Second
	}
	if limit == 0 {
		limit = 5 * time.Minute
	}
	deadline := time.Now().Add(limit)
	for {
		var st struct {
			Status struct {
				VideoStatus string `json:"video_status"`
				Processing  struct {
					Status string `json:"status"`
					Error  struct {
						Message string `json:"message"`
					} `json:"error"`
				} `json:"processing_phase"`
				Publishing struct {
					PublishStatus string `json:"publish_status"`
				} `json:"publishing_phase"`
			} `json:"status"`
			Permalink string `json:"permalink_url"`
		}
		err := f.do(ctx, http.MethodGet, f.graph()+"/"+videoID, url.Values{
			"fields": {"status,permalink_url"}, "access_token": {page.Token},
		}, &st)
		if err != nil {
			return "", false, err
		}
		link = reelLink(st.Permalink, videoID)
		s := st.Status
		switch {
		case s.VideoStatus == "error" || s.VideoStatus == "upload_failed" || s.Processing.Status == "error" ||
			s.Publishing.PublishStatus == "error":
			msg := or(s.Processing.Error.Message, s.VideoStatus)
			return "", false, fmt.Errorf("Facebook không xử lý được video: %s", msg)
		case s.Publishing.PublishStatus == "published":
			return link, true, nil
		}
		if time.Now().After(deadline) {
			return link, false, nil
		}
		select {
		case <-ctx.Done():
			return "", false, ctx.Err()
		case <-time.After(every):
		}
	}
}

func reelLink(permalink, videoID string) string {
	switch {
	case strings.HasPrefix(permalink, "https://"):
		return permalink
	case strings.HasPrefix(permalink, "/"):
		return "https://www.facebook.com" + permalink
	}
	return "https://www.facebook.com/reel/" + videoID
}

// graphErr turns Graph API error bodies into short Vietnamese messages.
func graphErr(err error) error {
	var ae *apiError
	if !errors.As(err, &ae) {
		return err
	}
	var body struct {
		Error struct {
			Message string `json:"message"`
			Code    int    `json:"code"`
			Subcode int    `json:"error_subcode"`
			UserMsg string `json:"error_user_msg"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(ae.Body), &body)
	e := body.Error
	msg := or(e.UserMsg, e.Message)
	switch {
	case e.Code == 190:
		return fmt.Errorf("%w: Token Facebook đã hết hạn hoặc bị thu hồi. Hãy kết nối lại trong Cài đặt", ErrReconnect)
	case e.Code == 10 || e.Code == 200 || (e.Code >= 200 && e.Code < 300):
		return fmt.Errorf("%w: Facebook từ chối quyền (%s). Hãy kết nối lại và cấp đủ quyền %s", ErrReconnect, msg,
			strings.Join(FacebookPermissions, ", "))
	case e.Code == 4 || e.Code == 17 || e.Code == 32 || e.Code == 613:
		return errors.New("Facebook báo đăng quá nhiều trong thời gian ngắn. Thử lại sau")
	case e.Code == 1363128:
		return errors.New("Facebook chỉ nhận Reel dài 3 đến 90 giây")
	case msg != "":
		return fmt.Errorf("Facebook báo lỗi: %s", msg)
	}
	return fmt.Errorf("Facebook báo lỗi %s", ae.Error())
}
