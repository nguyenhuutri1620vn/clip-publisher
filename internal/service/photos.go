package service

import (
	"bytes"
	"context"
	"errors"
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

// PickPhoto downloads cand into the video folder, cites it in the script, puts it in slideID's
// scene as a framed photo (scriptmodel.WithSlidePhoto), saves one new version and records the
// photo with the slide's previous scene. The file is written before the version is saved, so a
// failed save leaves a stray file but never a version without its file. A slide inside an
// animated shot cannot hold a photo: it is refused before anything is downloaded.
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
	if err := sc.CanHoldPhoto(slideID); err != nil {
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

// placeImage puts file into slideID's scene of script (raw with any source already cited),
// saves one new version when that changes anything, and records ref with the slide's previous
// scene. Replacing an image keeps the drawn scene recorded when the first image went in.
func (s *Service) placeImage(v store.Video, dir string, raw, script []byte, slideID, file, kind, fit, credit string, ref photos.Ref) error {
	sc, err := scriptmodel.Parse(script)
	if err != nil {
		return err
	}
	out, prev, err := sc.WithSlideImage(slideID, file, kind, fit, credit)
	if err != nil {
		return err
	}
	index, err := photos.Index(dir)
	if err != nil {
		return err
	}
	if sc.PhotoFile(slideID) != "" {
		if first := photos.FirstPrev(index[slideID]); first != nil {
			prev = first
		}
	}
	ref.Prev = prev
	if !bytes.Equal(out, raw) { // the same image placed again changes nothing
		if err := s.saveManual(v, out, "manual", "Thêm ảnh cho cảnh "+slideID); err != nil {
			return err
		}
	}
	return photos.AddRef(dir, slideID, ref)
}

// RemovePhoto takes the photo out of slideID's scene and puts back the drawn scene it replaced,
// as a new version. The photo stays cited in the sources and its file stays on disk.
func (s *Service) RemovePhoto(videoID int64, slideID string) error {
	defer s.lockVideo(videoID)()
	v, err := s.editable(videoID)
	if err != nil {
		return err
	}
	_, sc, _, err := s.current(v)
	if err != nil {
		return err
	}
	if sc.PhotoFile(slideID) == "" {
		return errors.New("Cảnh này chưa có ảnh")
	}
	dir := s.videoDir(v)
	index, err := photos.Index(dir)
	if err != nil {
		return err
	}
	out, err := sc.WithSlidePhotoRemoved(slideID, photos.FirstPrev(index[slideID]))
	if err != nil {
		return err
	}
	if err := s.saveManual(v, out, "manual", "Bỏ ảnh ở cảnh "+slideID); err != nil {
		return err
	}
	return photos.RemoveRefs(dir, slideID)
}
