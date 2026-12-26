package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"clip-publisher/internal/photos"
	"clip-publisher/internal/store"
	"clip-publisher/internal/workspace"
)

// maxCreditRunes is make-video-free's limit on an image layer's credit.
const maxCreditRunes = 80

// maxOwnImage caps an image the owner brings (bigger files are almost always a mistake).
const maxOwnImage = 50 << 20

// UseOwnImage places an image file the owner chose on a slide: kind "photo" (a real photo,
// framed, credit required) or "illustration" (fills the frame, labelled by the theme, never on a
// claim slide). The file is copied into photos/ once; it is not added to the script's sources.
func (s *Service) UseOwnImage(videoID int64, slideID, path, kind, credit string) error {
	credit = strings.TrimSpace(credit)
	if utf8.RuneCountInString(credit) > maxCreditRunes {
		return errors.New("Nguồn ảnh dài quá 80 ký tự")
	}
	var fit string
	switch kind {
	case "photo":
		if credit == "" {
			return errors.New("Ảnh thật cần ghi nguồn")
		}
		fit = "frame"
	case "illustration":
		fit = "fill"
	default:
		return fmt.Errorf("Loại ảnh không hợp lệ: %q", kind)
	}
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
	raw, sc, _, err := s.current(v)
	if err != nil {
		return err
	}
	if sc == nil {
		return errors.New("Video chưa có script")
	}
	claim := false
	found := false
	for _, sl := range sc.Slides {
		if sl.ID == slideID {
			claim, found = sl.Claim, true
		}
	}
	if !found {
		return fmt.Errorf("không có cảnh %q", slideID)
	}
	if kind == "illustration" && claim {
		return errors.New("Cảnh có dữ kiện lịch sử không dùng được tranh minh hoạ")
	}
	dir := s.videoDir(v)
	rel, sum, err := copyOwnImage(path, dir)
	if err != nil {
		return err
	}
	return s.placeImage(v, dir, raw, raw, slideID, rel, kind, fit, credit,
		photos.Ref{SHA256: sum, File: rel, Credit: credit})
}

// copyOwnImage copies a PNG or JPEG into dir/photos/<sha256>.<ext> (skipped when present).
func copyOwnImage(path, dir string) (rel, sum string, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", "", fmt.Errorf("Không mở được ảnh: %w", err)
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxOwnImage+1))
	if err != nil {
		return "", "", fmt.Errorf("Không đọc được ảnh: %w", err)
	}
	if len(data) > maxOwnImage {
		return "", "", errors.New("Ảnh quá lớn (trên 50 MB)")
	}
	var ext string
	switch http.DetectContentType(data) {
	case "image/png":
		ext = ".png"
	case "image/jpeg":
		ext = ".jpg"
	default:
		return "", "", errors.New("Ảnh không hợp lệ: chỉ nhận JPEG hoặc PNG")
	}
	h := sha256.Sum256(data)
	sum = hex.EncodeToString(h[:])
	rel = "photos/" + sum + ext
	full := filepath.Join(dir, rel)
	if _, err := os.Stat(full); err == nil {
		return rel, sum, nil
	}
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", "", err
	}
	return rel, sum, workspace.WriteFileAtomic(full, data)
}
