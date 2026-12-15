package service

import (
	"context"
	"errors"
	"fmt"

	"clip-publisher/internal/pipeline"
	"clip-publisher/internal/scriptmodel"
)

// EffectOptions lists the effects the video's current script may use (read from make-video-free).
func (s *Service) EffectOptions(videoID int64) (pipeline.EffectOptions, error) {
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return pipeline.EffectOptions{}, err
	}
	_, sc, _, err := s.current(v)
	if err != nil {
		return pipeline.EffectOptions{}, err
	}
	set := s.d.Settings()
	s.mu.Lock()
	c, ok := s.catalogs[set.VideoRepo]
	s.mu.Unlock()
	if !ok {
		if c, err = pipeline.LoadEffectCatalog(context.Background(), s.d.Runner, set); err != nil {
			return pipeline.EffectOptions{}, err
		}
		s.mu.Lock()
		s.catalogs[set.VideoRepo] = c
		s.mu.Unlock()
	}
	return c.For(sc.SchemaVersion), nil
}

// EditSlideEffects sets one slide's effects chosen in the app; the result is validated and saved
// as a new version like any manual edit.
func (s *Service) EditSlideEffects(videoID int64, slideID string, e scriptmodel.Effects) error {
	defer s.lockVideo(videoID)()
	v, err := s.editable(videoID)
	if err != nil {
		return err
	}
	_, sc, _, err := s.current(v)
	if err != nil {
		return err
	}
	out, err := sc.WithSlideEffects(slideID, e)
	if err != nil {
		return err
	}
	return s.saveManual(v, out, "manual", "Đổi hiệu ứng cảnh "+slideID)
}

// FixSlide applies a one-click fix offered by a warning (scriptmodel.Warning.Fix).
func (s *Service) FixSlide(videoID int64, slideID, fix string) error {
	defer s.lockVideo(videoID)()
	v, err := s.editable(videoID)
	if err != nil {
		return err
	}
	_, sc, _, err := s.current(v)
	if err != nil {
		return err
	}
	switch fix {
	case scriptmodel.FixSoftenCaps:
		out, changed, err := sc.WithSoftenedNarration(slideID)
		if err != nil {
			return err
		}
		if !changed {
			return errors.New("Lời đọc không còn chữ in hoa")
		}
		return s.saveManual(v, out, "manual", "Viết thường chữ in hoa trong lời đọc cảnh "+slideID)
	default:
		return fmt.Errorf("không biết cách sửa %q", fix)
	}
}
