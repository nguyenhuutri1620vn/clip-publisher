package service

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"clip-publisher/internal/store"
	"clip-publisher/internal/workspace"
)

// CleanupResult says how many videos had (or would have) their heavy files removed, and how much
// space that frees.
type CleanupResult struct {
	Videos int      `json:"videos"`
	Bytes  int64    `json:"bytes"`
	Errors []string `json:"errors"`
}

var errCleanupDays = errors.New("Số ngày phải từ 1 trở lên")

// heavyPaths lists the regenerable files of a video folder — every render mp4, the preview and
// slide folders, the voice wavs — and their total size. Scripts, notes, chat, reports and logs
// are not listed.
func heavyPaths(dir string) ([]string, int64) {
	var paths []string
	var total int64
	add := func(p string) {
		n := treeSize(p)
		if n > 0 {
			paths = append(paths, p)
			total += n
		}
	}
	renders := filepath.Join(dir, "renders")
	if entries, err := os.ReadDir(renders); err == nil {
		for _, e := range entries {
			name := e.Name()
			switch {
			case !e.IsDir() && strings.HasSuffix(name, ".mp4"),
				e.IsDir() && (name == "slides" || strings.HasPrefix(name, "preview.")):
				add(filepath.Join(renders, name))
			}
		}
	}
	if entries, err := os.ReadDir(workspace.VoiceDir(dir)); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".wav") {
				add(filepath.Join(workspace.VoiceDir(dir), e.Name()))
			}
		}
	}
	return paths, total
}

// treeSize is the size of a file, or of all files under a folder.
func treeSize(p string) int64 {
	var n int64
	_ = filepath.WalkDir(p, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				n += info.Size()
			}
		}
		return nil
	})
	return n
}

// cleanable reports whether v may be cleaned now: untouched for days, not busy, not queued.
func (s *Service) cleanable(v store.Video, days int) bool {
	cutoff := s.now().Add(-time.Duration(days) * 24 * time.Hour)
	return v.UpdatedAt.Before(cutoff) && !isBusy(v) && !s.hasActiveJob(v.ID)
}

// sweep walks every video (hidden ones too) that may be cleaned; with remove it deletes the heavy
// files for good (they are regenerable, and the Trash would not free the space).
func (s *Service) sweep(days int, remove bool) (CleanupResult, error) {
	res := CleanupResult{Errors: []string{}}
	if days < 1 {
		return res, errCleanupDays
	}
	vs, err := s.d.Store.ListVideos(true)
	if err != nil {
		return res, err
	}
	for _, v := range vs {
		if !s.cleanable(v, days) {
			continue
		}
		if !remove {
			if _, n := heavyPaths(s.videoDir(v)); n > 0 {
				res.Videos++
				res.Bytes += n
			}
			continue
		}
		n, errs := s.cleanVideo(v.ID, days)
		if n > 0 {
			res.Videos++
			res.Bytes += n
		}
		res.Errors = append(res.Errors, errs...)
	}
	return res, nil
}

// cleanVideo removes one video's heavy files under its lock, re-checking that it is still idle.
func (s *Service) cleanVideo(id int64, days int) (int64, []string) {
	defer s.lockVideo(id)()
	v, err := s.d.Store.GetVideo(id)
	if err != nil || !s.cleanable(v, days) {
		return 0, nil
	}
	dir := s.videoDir(v)
	paths, _ := heavyPaths(dir)
	var freed int64
	var errs []string
	for _, p := range paths {
		if rel, err := filepath.Rel(dir, p); err != nil || strings.HasPrefix(rel, "..") {
			continue // only ever inside the video's own folder
		}
		n := treeSize(p)
		if err := os.RemoveAll(p); err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", v.Title, err))
			continue
		}
		freed += n
	}
	if freed > 0 {
		_ = s.d.Store.SetCleaned(id, s.now())
		s.changed(id)
	}
	return freed, errs
}

// CleanupPreview counts what Cleanup(days) would free, deleting nothing.
func (s *Service) CleanupPreview(days int) (CleanupResult, error) { return s.sweep(days, false) }

// Cleanup permanently removes the heavy, regenerable files (mp4 renders, previews, slides, voice
// wavs) of videos untouched for days. Scripts, notes, chat and history are kept.
func (s *Service) Cleanup(days int) (CleanupResult, error) { return s.sweep(days, true) }

// AutoCleanup runs Cleanup at startup when the owner switched it on, and says what it freed.
func (s *Service) AutoCleanup() {
	set := s.d.Settings()
	if !set.CleanupAuto {
		return
	}
	res, err := s.Cleanup(set.CleanupDays)
	if err != nil {
		s.d.Log.Error("auto cleanup", "error", err)
	} else {
		s.d.Log.Info("auto cleanup", "videos", res.Videos, "bytes", res.Bytes)
	}
	if err == nil && res.Bytes > 0 {
		s.d.Notify("Đã dọn dung lượng",
			fmt.Sprintf("Đã giải phóng %s từ %d video cũ", FormatBytes(res.Bytes), res.Videos))
	}
}

// FormatBytes writes a size the way the app shows it: "450 MB", "2.8 GB".
func FormatBytes(n int64) string {
	const mb = 1 << 20
	if n >= 1000*mb {
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	}
	return fmt.Sprintf("%d MB", (n+mb/2)/mb)
}
