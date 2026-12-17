package service

import (
	"errors"
	"net/url"
	"os"
	"strings"

	"clip-publisher/internal/store"
)

// Platform is a place a video is posted to by hand (FR-5.6).
type Platform struct {
	Key       string `json:"key"`
	Label     string `json:"label"`
	UploadURL string `json:"uploadUrl"`
}

// Platforms are the channel's platforms, in the order the posting pack shows them.
var Platforms = []Platform{
	{"tiktok", "TikTok", "https://www.tiktok.com/tiktokstudio/upload"},
	{"youtube", "YouTube", "https://www.youtube.com/upload"},
	{"facebook", "Facebook", "https://business.facebook.com/latest/reels_composer"},
}

func platform(key string) (Platform, bool) {
	for _, p := range Platforms {
		if p.Key == key {
			return p, true
		}
	}
	return Platform{}, false
}

// PostDTO is one platform of the posting pack.
type PostDTO struct {
	Platform
	Posted   bool   `json:"posted"`
	PostedAt string `json:"postedAt"`
	URL      string `json:"url"`
	// CanAuto: the app can post here by itself (account connected); Auto is a running or failed post.
	CanAuto bool         `json:"canAuto"`
	Auto    *AutoPostDTO `json:"auto"`
}

func (s *Service) postDTOs(videoID int64) []PostDTO {
	done := map[string]store.Post{}
	posts, _ := s.d.Store.ListPosts(videoID)
	for _, p := range posts {
		done[p.Platform] = p
	}
	out := make([]PostDTO, 0, len(Platforms))
	for _, pl := range Platforms {
		d := PostDTO{Platform: pl, CanAuto: s.connected(pl.Key), Auto: s.autoPost(videoID, pl.Key)}
		if p, ok := done[pl.Key]; ok {
			d.Posted, d.PostedAt, d.URL = true, p.PostedAt.Local().Format("02/01/2006 15:04"), p.URL
		}
		out = append(out, d)
	}
	return out
}

// postedOn maps video ID to the platforms it was posted on.
func (s *Service) postedOn() map[int64][]string {
	out := map[int64][]string{}
	posts, _ := s.d.Store.ListPosts(0)
	for _, p := range posts {
		out[p.VideoID] = append(out[p.VideoID], p.Platform)
	}
	return out
}

// MarkPosted records that the owner posted a finished video on a platform; link is optional.
func (s *Service) MarkPosted(videoID int64, key, link string) error {
	if _, ok := platform(key); !ok {
		return errors.New("Nền tảng không hợp lệ")
	}
	link = strings.TrimSpace(link)
	if link != "" {
		u, err := url.Parse(link)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return errors.New("Link bài đăng phải bắt đầu bằng https://")
		}
	}
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return err
	}
	if v.Status != store.StatusReady {
		return errors.New("Chỉ đánh dấu đã đăng cho video đã render xong")
	}
	if err := s.d.Store.SetPost(store.Post{VideoID: videoID, Platform: key, URL: link}); err != nil {
		return err
	}
	s.changed(videoID)
	return nil
}

// UnmarkPosted takes back a "posted" mark (posted by mistake, or the post was removed).
func (s *Service) UnmarkPosted(videoID int64, key string) error {
	if err := s.d.Store.DeletePost(videoID, key); err != nil {
		return err
	}
	s.changed(videoID)
	return nil
}

// UploadURL is the page where a platform takes a new video.
func UploadURL(key string) (string, error) {
	p, ok := platform(key)
	if !ok {
		return "", errors.New("Nền tảng không hợp lệ")
	}
	return p.UploadURL, nil
}

// PostingFile is the mp4 to upload: the newest finished render of the current script version,
// else the newest finished render.
func (s *Service) PostingFile(videoID int64) (string, error) {
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return "", err
	}
	if v.Origin == "import" && v.SourcePath != "" {
		if _, err := os.Stat(v.SourcePath); err == nil {
			return v.SourcePath, nil
		}
	}
	renders, err := s.d.Store.ListRenders(videoID)
	if err != nil {
		return "", err
	}
	var fallback string
	for _, r := range renders { // newest first
		if r.Kind != "render" || r.State != "DONE" {
			continue
		}
		if _, err := os.Stat(r.MP4Path); err != nil {
			continue
		}
		if r.Version == v.CurrentVersion {
			return r.MP4Path, nil
		}
		if fallback == "" {
			fallback = r.MP4Path
		}
	}
	if fallback == "" {
		return "", errors.New("Video chưa có bản render nào để đăng")
	}
	return fallback, nil
}
