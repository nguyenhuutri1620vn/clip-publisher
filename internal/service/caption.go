package service

import (
	"context"
	"errors"
	"path/filepath"

	"clip-publisher/internal/caption"
	"clip-publisher/internal/workspace"
)

// WriteCaption asks Claude for the post caption of a video's current script and saves it.
func (s *Service) WriteCaption(ctx context.Context, videoID int64) (string, error) {
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return "", err
	}
	_, sc, _, err := s.current(v)
	if err != nil || sc == nil {
		return "", errors.New("Video chưa có script để viết caption")
	}
	in := caption.Input{Title: sc.Title}
	for _, sl := range sc.Slides {
		if sl.Narration != "" {
			in.Narration = append(in.Narration, sl.Narration)
		}
	}
	w := &caption.Writer{Runner: s.d.Runner, Settings: s.d.Settings(), Timeout: s.d.ClaudeTimeout}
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
