package service

import (
	"errors"
	"slices"

	"clip-publisher/internal/config"
)

// SetMusic changes the background music used by the video's next render ("" means no music).
// Earlier renders keep the music they were made with.
func (s *Service) SetMusic(videoID int64, music string) error {
	defer s.lockVideo(videoID)()
	v, err := s.editable(videoID)
	if err != nil {
		return err
	}
	if s.renderQ.Position(renderKey(videoID)) >= 0 {
		return ErrBusy
	}
	if music != "" {
		list, err := config.ListMusic(s.d.Settings())
		if err != nil || !slices.Contains(list, music) {
			return errors.New("Không tìm thấy file nhạc " + music + " trong thư mục nhạc (workspace/music hoặc make-video-free/music)")
		}
	}
	if v.Music == music {
		return nil
	}
	v.Music = music
	if err := s.d.Store.UpdateVideo(v); err != nil {
		return err
	}
	s.changed(videoID)
	return nil
}
