package service

import (
	"context"
	"errors"
	"path/filepath"
	"sync"

	"clip-publisher/internal/caption"
	"clip-publisher/internal/workspace"
)

// episodeMu keeps two captions written at once from taking the same episode number.
var episodeMu sync.Mutex

// episode returns the video's episode number, giving it the next one when it has none.
func (s *Service) episode(videoID int64) (int, error) {
	episodeMu.Lock()
	defer episodeMu.Unlock()
	n, err := s.d.Store.Episode(videoID)
	if err != nil || n > 0 {
		return n, err
	}
	top, err := s.d.Store.MaxEpisode()
	if err != nil {
		return 0, err
	}
	n = max(top+1, caption.FirstEpisode)
	return n, s.d.Store.SetEpisode(videoID, n)
}

// WriteCaption asks the chosen model for the post caption of a video's current script and saves it
// ("Ep N | text #hashtags"; the video gets the next episode number on its first caption).
func (s *Service) WriteCaption(ctx context.Context, videoID int64) (string, error) {
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return "", err
	}
	_, sc, _, err := s.current(v)
	if err != nil || sc == nil {
		return "", errors.New("Video chưa có script để viết caption")
	}
	ep, err := s.episode(videoID)
	if err != nil {
		return "", err
	}
	in := caption.Input{Title: sc.Title, Episode: ep}
	for _, sl := range sc.Slides {
		if sl.Narration != "" {
			in.Narration = append(in.Narration, sl.Narration)
		}
	}
	w := &caption.Writer{Runner: s.d.Runner, Settings: s.d.Settings(), AI: s.ai(), Timeout: s.aiTimeout()}
	text, err := w.Write(ctx, in)
	if err != nil {
		return "", err
	}
	if err := s.saveCaption(videoID, text); err != nil {
		return "", err
	}
	return text, nil
}

// SaveCaption stores a caption the owner edited (hashtags are not forced: the owner decides).
func (s *Service) SaveCaption(videoID int64, text string) error {
	return s.saveCaption(videoID, caption.Normalize(text))
}

// SetEpisode changes a video's episode number and the "Ep N | " of its saved caption.
func (s *Service) SetEpisode(videoID int64, n int) error {
	if n < 0 || n > 99999 {
		return errors.New("Số Ep không hợp lệ")
	}
	if err := s.d.Store.SetEpisode(videoID, n); err != nil {
		return err
	}
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return err
	}
	if c := caption.Read(s.videoDir(v)); c != "" {
		return s.saveCaption(videoID, caption.WithEpisode(c, n))
	}
	s.changed(videoID)
	return nil
}

func (s *Service) saveCaption(videoID int64, text string) error {
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return err
	}
	if err := workspace.WriteFileAtomic(filepath.Join(s.videoDir(v), caption.FileName), []byte(text+"\n")); err != nil {
		return err
	}
	s.changed(videoID)
	return nil
}
