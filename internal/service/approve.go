package service

import (
	"errors"

	"clip-publisher/internal/store"
)

// SetApproved approves a finished video, or takes the approval back (FR-4.5).
func (s *Service) SetApproved(videoID int64, on bool) error {
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return err
	}
	if on && v.Status != store.StatusReady {
		return errors.New("Chỉ duyệt được video đã render xong")
	}
	if err := s.d.Store.SetApproved(videoID, on); err != nil {
		return err
	}
	s.changed(videoID)
	return nil
}
