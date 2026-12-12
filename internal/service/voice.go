package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"clip-publisher/internal/workspace"
)

// audioManifest is written by make_video.py after the voices; it pairs them and is rebuilt every run.
const audioManifest = "audio_manifest.json"

// ClearVoice deletes the recorded voice of one slide (or of every slide when slideID is ""), plus
// the audio manifest, so the next render records it again. The narration .txt files stay.
func (s *Service) ClearVoice(videoID int64, slideID string) error {
	defer s.lockVideo(videoID)()
	v, err := s.editable(videoID)
	if err != nil {
		return err
	}
	if s.renderQ.Position(renderKey(videoID)) >= 0 {
		return ErrBusy
	}
	dir := workspace.VoiceDir(s.videoDir(v))
	if slideID == "" {
		err = dropVoiceCache(dir)
	} else {
		_, sc, _, err := s.current(v)
		if err != nil {
			return err
		}
		if !sc.Has(slideID) {
			return fmt.Errorf("không có cảnh %q", slideID)
		}
		err = removeFiles(filepath.Join(dir, slideID+".wav"), filepath.Join(dir, slideID+".flac"))
	}
	if err != nil {
		return errors.New("không xoá được file giọng đọc: " + err.Error())
	}
	if err := removeFiles(filepath.Join(dir, audioManifest)); err != nil {
		return errors.New("không xoá được audio_manifest.json: " + err.Error())
	}
	s.changed(videoID)
	return nil
}

func removeFiles(paths ...string) error {
	for _, p := range paths {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}
