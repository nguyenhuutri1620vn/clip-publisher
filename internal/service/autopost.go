package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"clip-publisher/internal/caption"
	"clip-publisher/internal/social"
	"clip-publisher/internal/store"
)

// Automatic posting (FR-5.1–5.4): the app uploads the finished mp4 with its caption to YouTube
// and to a Facebook Page, using the owner's own accounts. Tokens live in the Keychain; only the
// channel/Page names and the YouTube privacy choice are kept in the database.

const (
	socialKey         = "social"
	secYTClientID     = "youtube.client_id"
	secYTClientSecret = "youtube.client_secret"
	secYTRefresh      = "youtube.refresh_token"
	secFBPageToken    = "facebook.page_token"
	fbMaxSeconds      = 90.0
)

// AutoPlatforms are the platforms the app can post to by itself.
var AutoPlatforms = []string{"youtube", "facebook"}

type socialMeta struct {
	YouTubeChannel string `json:"youtube_channel"`
	YouTubePrivacy string `json:"youtube_privacy"`
	FacebookPageID string `json:"facebook_page_id"`
	FacebookPage   string `json:"facebook_page"`
}

// YouTubeAccount is the YouTube connection shown in Settings.
type YouTubeAccount struct {
	Connected bool     `json:"connected"`
	Channel   string   `json:"channel"`
	Privacy   string   `json:"privacy"`
	Privacies []string `json:"privacies"`
	ClientID  string   `json:"clientId"` // shown so the owner sees which Google app is used
}

// FacebookAccount is the Facebook connection shown in Settings.
type FacebookAccount struct {
	Connected bool   `json:"connected"`
	Page      string `json:"page"`
}

// SocialDTO is the connection state shown in Settings.
type SocialDTO struct {
	YouTube      YouTubeAccount  `json:"youtube"`
	Facebook     FacebookAccount `json:"facebook"`
	GraphVersion string          `json:"graphVersion"`
	Permissions  []string        `json:"permissions"`
}

// AutoPostDTO is a running or failed automatic post of one video on one platform.
type AutoPostDTO struct {
	State   string `json:"state"` // queued, uploading, processing, failed
	Percent int    `json:"percent"`
	Error   string `json:"error"`
}

func (s *Service) socialMeta() socialMeta {
	m := socialMeta{YouTubePrivacy: "private"}
	if raw, ok, err := s.d.Store.GetSetting(socialKey); err == nil && ok {
		_ = json.Unmarshal([]byte(raw), &m)
	}
	return m
}

func (s *Service) saveSocialMeta(m socialMeta) error {
	b, _ := json.Marshal(m)
	return s.d.Store.SetSetting(socialKey, string(b))
}

func (s *Service) secret(key string) string {
	v, _ := s.d.Secrets.Get(key)
	return v
}

func (s *Service) googleApp() social.GoogleApp {
	return social.GoogleApp{ClientID: s.secret(secYTClientID), ClientSecret: s.secret(secYTClientSecret)}
}

func (s *Service) connected(platform string) bool {
	m := s.socialMeta()
	switch platform {
	case "youtube":
		return m.YouTubeChannel != "" && s.secret(secYTRefresh) != ""
	case "facebook":
		return m.FacebookPageID != "" && s.secret(secFBPageToken) != ""
	}
	return false
}

// SocialStatus reports which accounts are connected.
func (s *Service) SocialStatus() SocialDTO {
	m := s.socialMeta()
	var d SocialDTO
	d.YouTube.Connected, d.YouTube.Channel = s.connected("youtube"), m.YouTubeChannel
	d.YouTube.Privacy, d.YouTube.Privacies = m.YouTubePrivacy, social.YouTubePrivacy
	d.YouTube.ClientID = s.secret(secYTClientID)
	d.Facebook.Connected, d.Facebook.Page = s.connected("facebook"), m.FacebookPage
	d.GraphVersion, d.Permissions = social.GraphVersion, social.FacebookPermissions
	return d
}

// ConnectYouTube signs in to Google in the browser (open shows the page) and saves the login.
func (s *Service) ConnectYouTube(ctx context.Context, clientID, clientSecret string, open func(string) error) (string, error) {
	app := social.GoogleApp{ClientID: strings.TrimSpace(clientID), ClientSecret: strings.TrimSpace(clientSecret)}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.mu.Lock()
	if s.ytCancel != nil {
		s.ytCancel() // a new attempt replaces one still waiting
	}
	s.ytCancel = cancel
	s.mu.Unlock()
	refresh, err := s.d.YouTube.Authorize(ctx, app, open)
	if errors.Is(err, context.Canceled) {
		return "", errors.New("Đã huỷ kết nối YouTube")
	}
	if err != nil {
		return "", err
	}
	access, err := s.d.YouTube.AccessToken(ctx, app, refresh)
	if err != nil {
		return "", err
	}
	channel, err := s.d.YouTube.Channel(ctx, access)
	if err != nil {
		return "", err
	}
	for k, v := range map[string]string{secYTClientID: app.ClientID, secYTClientSecret: app.ClientSecret, secYTRefresh: refresh} {
		if err := s.d.Secrets.Set(k, v); err != nil {
			return "", err
		}
	}
	m := s.socialMeta()
	m.YouTubeChannel = channel
	return channel, s.saveSocialMeta(m)
}

// CancelConnectYouTube stops waiting for the Google login page (e.g. Google refused it).
func (s *Service) CancelConnectYouTube() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ytCancel != nil {
		s.ytCancel()
		s.ytCancel = nil
	}
}

// DisconnectYouTube forgets the YouTube login (the Google app stays allowed in the Google account
// until the owner removes it there).
func (s *Service) DisconnectYouTube() error {
	for _, k := range []string{secYTRefresh, secYTClientSecret, secYTClientID} {
		if err := s.d.Secrets.Delete(k); err != nil {
			return err
		}
	}
	m := s.socialMeta()
	m.YouTubeChannel = ""
	return s.saveSocialMeta(m)
}

// SetYouTubePrivacy chooses how new uploads start: private, unlisted or public.
func (s *Service) SetYouTubePrivacy(p string) error {
	ok := false
	for _, v := range social.YouTubePrivacy {
		ok = ok || v == p
	}
	if !ok {
		return errors.New("Chế độ hiển thị không hợp lệ")
	}
	m := s.socialMeta()
	m.YouTubePrivacy = p
	return s.saveSocialMeta(m)
}

// FBPageDTO is a Page to choose when connecting Facebook.
type FBPageDTO struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// FacebookPages lists the Pages a Graph API Explorer user token can post to. The Page tokens are
// held in memory until ConnectFacebook picks one.
func (s *Service) FacebookPages(ctx context.Context, appID, appSecret, userToken string) ([]FBPageDTO, error) {
	pages, err := s.d.Facebook.Pages(ctx, appID, appSecret, userToken)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.fbPending = map[string]social.FBPage{}
	out := make([]FBPageDTO, 0, len(pages))
	for _, p := range pages {
		s.fbPending[p.ID] = p
		out = append(out, FBPageDTO{p.ID, p.Name})
	}
	s.mu.Unlock()
	return out, nil
}

// ConnectFacebook saves the Page token of a Page listed by FacebookPages.
func (s *Service) ConnectFacebook(ctx context.Context, pageID string) error {
	s.mu.Lock()
	p, ok := s.fbPending[pageID]
	s.mu.Unlock()
	if !ok {
		return errors.New("Hãy bấm “Lấy danh sách Page” lại rồi chọn Page")
	}
	name, err := s.d.Facebook.PageName(ctx, p)
	if err != nil {
		return err
	}
	if err := s.d.Secrets.Set(secFBPageToken, p.Token); err != nil {
		return err
	}
	m := s.socialMeta()
	m.FacebookPageID, m.FacebookPage = p.ID, or(name, p.Name)
	if err := s.saveSocialMeta(m); err != nil {
		return err
	}
	s.mu.Lock()
	s.fbPending = nil
	s.mu.Unlock()
	return nil
}

// DisconnectFacebook forgets the Page token.
func (s *Service) DisconnectFacebook() error {
	if err := s.d.Secrets.Delete(secFBPageToken); err != nil {
		return err
	}
	m := s.socialMeta()
	m.FacebookPageID, m.FacebookPage = "", ""
	return s.saveSocialMeta(m)
}

func or(v, def string) string {
	if v != "" {
		return v
	}
	return def
}

func postKey(id int64, platform string) string { return fmt.Sprintf("post:%d:%s", id, platform) }

func (s *Service) autoPost(id int64, platform string) *AutoPostDTO {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.autoposts[postKey(id, platform)]; ok {
		c := *a
		return &c
	}
	return nil
}

func (s *Service) setAutoPost(id int64, platform string, update func(a *AutoPostDTO)) {
	s.mu.Lock()
	k := postKey(id, platform)
	a, ok := s.autoposts[k]
	if !ok {
		a = &AutoPostDTO{}
		s.autoposts[k] = a
	}
	update(a)
	s.mu.Unlock()
	s.changed(id)
}

func (s *Service) clearAutoPost(id int64, platform string) {
	s.mu.Lock()
	delete(s.autoposts, postKey(id, platform))
	s.mu.Unlock()
	s.changed(id)
}

// AutoPost queues the upload of a finished video to a platform. Posts run one at a time, apart
// from renders.
func (s *Service) AutoPost(videoID int64, platform string) error {
	if platform != "youtube" && platform != "facebook" {
		return errors.New("Nền tảng này chưa đăng tự động được")
	}
	if !s.connected(platform) {
		return errors.New("Chưa kết nối tài khoản. Vào Cài đặt → Đăng tự động")
	}
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return err
	}
	if v.Status != store.StatusReady {
		return errors.New("Chỉ đăng được video đã render xong")
	}
	posts, _ := s.d.Store.ListPosts(videoID)
	for _, p := range posts {
		if p.Platform == platform {
			return errors.New("Video đã đăng trên nền tảng này rồi")
		}
	}
	if a := s.autoPost(videoID, platform); a != nil && a.State != "failed" {
		return errors.New("Video đang được đăng")
	}
	if strings.TrimSpace(caption.Read(s.videoDir(v))) == "" {
		return errors.New("Video chưa có caption. Hãy viết caption trước khi đăng")
	}
	if _, err := s.PostingFile(videoID); err != nil {
		return err
	}
	s.setAutoPost(videoID, platform, func(a *AutoPostDTO) { *a = AutoPostDTO{State: "queued"} })
	s.postQ.Enqueue(postKey(videoID, platform), func(ctx context.Context) error {
		defer s.awake.hold()()
		err := s.runPost(ctx, videoID, platform)
		if err != nil {
			s.d.Log.Error("autopost", "video", videoID, "platform", platform, "error", err)
			if errors.Is(err, context.Canceled) {
				err = errors.New("Đã huỷ")
			}
			msg := strings.TrimPrefix(err.Error(), social.ErrReconnect.Error()+": ")
			s.setAutoPost(videoID, platform, func(a *AutoPostDTO) { a.State, a.Error = "failed", msg })
			s.d.Notify("Đăng "+label(platform)+" thất bại", fmt.Sprintf("%s: %s", v.Title, msg))
		}
		return err
	})
	return nil
}

// CancelAutoPost stops a queued or running upload, or dismisses a failed one.
func (s *Service) CancelAutoPost(videoID int64, platform string) {
	if !s.postQ.Cancel(postKey(videoID, platform)) {
		s.clearAutoPost(videoID, platform)
	}
}

func label(key string) string {
	if p, ok := platform(key); ok {
		return p.Label
	}
	return key
}

var hashtagRe = regexp.MustCompile(`(^|\s)#[\p{L}\p{N}_]+`)

// shortsTag asks YouTube to file the upload under Shorts (the video is vertical and under 3 min;
// the tag is YouTube's documented hint for videos the automatic check might miss).
const shortsTag = "#Shorts"

// youtubeTitle is the caption without hashtags, ending with #Shorts, at most 100 characters;
// the video title if the caption has no text.
func youtubeTitle(capText, fallback string) string {
	t := strings.Join(strings.Fields(hashtagRe.ReplaceAllString(capText, " ")), " ")
	if t == "" {
		t = fallback
	}
	room := 100 - len([]rune(shortsTag)) - 1
	if r := []rune(t); len(r) > room {
		t = strings.TrimSpace(string(r[:room-1])) + "…"
	}
	return t + " " + shortsTag
}

// youtubeDescription is the caption with #Shorts added if it is not there yet.
func youtubeDescription(capText string) string {
	if strings.Contains(strings.ToLower(capText), strings.ToLower(shortsTag)) {
		return capText
	}
	return strings.TrimSpace(capText + " " + shortsTag)
}

func (s *Service) runPost(ctx context.Context, videoID int64, platform string) error {
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return err
	}
	file, err := s.PostingFile(videoID)
	if err != nil {
		return err
	}
	text := caption.Read(s.videoDir(v))
	lastPct := -1
	progress := func(sent, total int64) {
		pct := 0
		if total > 0 {
			pct = int(sent * 100 / total)
		}
		if pct != lastPct {
			lastPct = pct
			s.setAutoPost(videoID, platform, func(a *AutoPostDTO) { a.State, a.Percent = "uploading", pct })
		}
	}
	s.setAutoPost(videoID, platform, func(a *AutoPostDTO) { a.State, a.Percent, a.Error = "uploading", 0, "" })
	var link, note string
	switch platform {
	case "youtube":
		app := s.googleApp()
		access, err := s.d.YouTube.AccessToken(ctx, app, s.secret(secYTRefresh))
		if err != nil {
			return err
		}
		tags := make([]string, 0, len(caption.Hashtags))
		for _, h := range caption.Hashtags {
			tags = append(tags, strings.TrimPrefix(h, "#"))
		}
		id, err := s.d.YouTube.Upload(ctx, access, file, social.YouTubeVideo{
			Title: youtubeTitle(text, v.Title), Description: youtubeDescription(text), Tags: tags, Privacy: s.socialMeta().YouTubePrivacy,
		}, progress)
		if err != nil {
			return err
		}
		link = social.YouTubeURL(id)
	case "facebook":
		if secs, err := s.d.VideoSeconds(ctx, file); err == nil && secs > fbMaxSeconds {
			return fmt.Errorf("Video dài %.0f giây; Facebook chỉ nhận Reel tối đa 90 giây", secs)
		}
		m := s.socialMeta()
		page := social.FBPage{ID: m.FacebookPageID, Name: m.FacebookPage, Token: s.secret(secFBPageToken)}
		id, err := s.d.Facebook.PublishReel(ctx, page, file, text, progress)
		if err != nil {
			return err
		}
		s.setAutoPost(videoID, platform, func(a *AutoPostDTO) { a.State, a.Percent = "processing", 100 })
		l, done, err := s.d.Facebook.WaitPublished(ctx, page, id)
		if err != nil {
			return err
		}
		link = l
		if !done {
			note = " (Facebook vẫn đang xử lý, vài phút nữa mới hiện)"
		}
	}
	if err := s.d.Store.SetPost(store.Post{VideoID: videoID, Platform: platform, URL: link}); err != nil {
		return err
	}
	s.clearAutoPost(videoID, platform)
	s.d.Log.Info("autopost", "video", videoID, "platform", platform, "url", link)
	s.d.Notify("Đã đăng lên "+label(platform), v.Title+note)
	return nil
}
