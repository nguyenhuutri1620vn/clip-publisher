package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"clip-publisher/internal/photos"
	"clip-publisher/internal/scriptmodel"
	"clip-publisher/internal/store"
)

// photoTimeout bounds one Commons request (search or download).
const photoTimeout = 15 * time.Second

// FindPhotos searches Wikimedia Commons for query. No result is an empty list, not an error.
func (s *Service) FindPhotos(videoID int64, query string) ([]photos.Candidate, error) {
	if _, err := s.d.Store.GetVideo(videoID); err != nil {
		return nil, err
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, errors.New("Hãy nhập từ khóa")
	}
	ctx, cancel := context.WithTimeout(context.Background(), photoTimeout)
	defer cancel()
	return s.d.Photos.Search(ctx, query, 5)
}

// PickPhoto downloads cand into the video folder, cites it in the script, saves a new version and
// records the photo for slideID. The file is written before the version is saved, so a failed save
// leaves a stray file but never a version without its file.
func (s *Service) PickPhoto(videoID int64, slideID string, cand photos.Candidate) error {
	defer s.lockVideo(videoID)()
	v, err := s.editable(videoID)
	if err != nil {
		return err
	}
	raw, sc, _, err := s.current(v)
	if err != nil {
		return err
	}
	dir := s.videoDir(v)
	ctx, cancel := context.WithTimeout(context.Background(), photoTimeout)
	defer cancel()
	file, err := s.d.Photos.Download(ctx, cand, dir)
	if err != nil {
		return err
	}
	cited, err := sc.WithSlideSource(slideID, file.Credit)
	if err != nil {
		return err
	}
	return s.placeImage(v, dir, raw, cited, slideID, file.Rel, "photo", "frame", photos.ShortCredit(cand),
		photos.Ref{SHA256: file.SHA256, File: file.Rel, Credit: file.Credit, PageURL: cand.PageURL})
}

// placeImage puts file into slideID's scene on top of script (already carrying any source),
// saves one version when anything changed, and records ref with the slide's scene from before
// its first image (so "Bỏ ảnh" goes back to the drawn scene).
func (s *Service) placeImage(v store.Video, dir string, raw, script []byte, slideID, file, kind, fit, credit string, ref photos.Ref) error {
	sc, err := scriptmodel.Parse(script)
	if err != nil {
		return err
	}
	out, prev, err := sc.WithSlideImage(slideID, file, kind, fit, credit)
	if err != nil {
		return err
	}
	idx, _ := photos.Index(dir)
	for _, r := range idx[slideID] {
		if len(r.Prev) > 0 {
			prev = r.Prev // keep the first: the scene before any image
			break
		}
	}
	ref.Prev = prev
	if !bytes.Equal(out, raw) {
		if err := s.saveManual(v, out, "manual", "Thêm ảnh cho cảnh "+slideID); err != nil {
			return err
		}
	}
	return photos.AddRef(dir, slideID, ref)
}

// RemovePhoto takes the image out of a slide: a new version gets back the scene from before the
// first image; the photo's source stays cited.
func (s *Service) RemovePhoto(videoID int64, slideID string) error {
	defer s.lockVideo(videoID)()
	v, err := s.d.Store.GetVideo(videoID)
	if err != nil {
		return err
	}
	if !v.Editable {
		return errNotEditable
	}
	if !slices.Contains([]store.Status{store.StatusScriptReview, store.StatusReady, store.StatusFailed}, v.Status) {
		return errArtworkBusy
	}
	dir := s.videoDir(v)
	idx, err := photos.Index(dir)
	if err != nil {
		return err
	}
	var prev json.RawMessage
	for _, r := range idx[slideID] {
		if len(r.Prev) > 0 {
			prev = r.Prev
			break
		}
	}
	if len(idx[slideID]) == 0 {
		return errors.New("Cảnh này chưa có ảnh")
	}
	if prev == nil { // chosen before photos were placed in scenes: only the record goes
		return photos.RemoveRefs(dir, slideID)
	}
	_, sc, _, err := s.current(v)
	if err != nil {
		return err
	}
	out, err := sc.WithSlidePhotoRemoved(slideID, prev)
	if err != nil {
		return err
	}
	if err := s.saveManual(v, out, "manual", "Bỏ ảnh ở cảnh "+slideID); err != nil {
		return err
	}
	return photos.RemoveRefs(dir, slideID)
}
