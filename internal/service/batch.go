package service

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"clip-publisher/internal/store"
)

// Limits of a folder import (FR-1.3).
const (
	maxBatchFiles = 50
	maxScriptSize = 200 << 10 // bytes per script file
)

// ScriptFile is one script found in a folder to import.
type ScriptFile struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Title   string `json:"title"`   // what the video will be called at first
	Preview string `json:"preview"` // the first characters, to recognise the file
	Problem string `json:"problem"` // why it cannot be imported ("" = fine)
}

// FolderScan is the result of reading a folder of scripts.
type FolderScan struct {
	Dir   string       `json:"dir"`
	Files []ScriptFile `json:"files"`
}

func isScriptFile(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	return (ext == ".md" || ext == ".txt") && !strings.HasPrefix(name, ".")
}

// readScriptFile reads one script, or says why it cannot be used.
func readScriptFile(path string) (string, string) {
	if !isScriptFile(filepath.Base(path)) {
		return "", "Chỉ nhận file .md hoặc .txt"
	}
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return "", "Không đọc được file"
	case !info.Mode().IsRegular():
		return "", "Không phải file thường"
	case info.Size() > maxScriptSize:
		return "", fmt.Sprintf("File quá lớn (%d KB, tối đa %d KB)", info.Size()>>10, maxScriptSize>>10)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", "Không đọc được file"
	}
	if !utf8.Valid(b) {
		return "", "File không phải văn bản UTF-8"
	}
	text := strings.TrimSpace(strings.TrimPrefix(string(b), "\uFEFF"))
	if text == "" {
		return "", "File trống"
	}
	return text, ""
}

// ScanScriptFolder lists the .md and .txt scripts of a folder, sorted by name (not recursive).
func ScanScriptFolder(dir string) (FolderScan, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return FolderScan{}, fmt.Errorf("Không đọc được thư mục: %w", err)
	}
	scan := FolderScan{Dir: dir, Files: []ScriptFile{}}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && isScriptFile(e.Name()) {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		return scan, errors.New("Thư mục không có file .md hoặc .txt nào")
	}
	for i, name := range names {
		path := filepath.Join(dir, name)
		f := ScriptFile{Path: path, Name: name}
		if i >= maxBatchFiles {
			f.Problem = fmt.Sprintf("Mỗi lần nhập tối đa %d file", maxBatchFiles)
		} else {
			text, problem := readScriptFile(path)
			f.Problem = problem
			if problem == "" {
				f.Title = titleHint(text)
				f.Preview = string([]rune(text)[:min(utf8.RuneCountInString(text), 160)])
			}
		}
		scan.Files = append(scan.Files, f)
	}
	return scan, nil
}

// CreateFromFiles makes one video per script file; Claude writes the scripts one after another.
// With autoRender, each video is rendered as soon as its script is written and valid.
func (s *Service) CreateFromFiles(paths []string, voice, music string, autoRender bool) ([]int64, error) {
	if len(paths) == 0 {
		return nil, errors.New("Chưa chọn file nào")
	}
	if len(paths) > maxBatchFiles {
		return nil, fmt.Errorf("Mỗi lần nhập tối đa %d file", maxBatchFiles)
	}
	texts := make([]string, len(paths))
	for i, p := range paths {
		text, problem := readScriptFile(p)
		if problem != "" {
			return nil, fmt.Errorf("%s: %s", filepath.Base(p), problem)
		}
		texts[i] = text
	}
	var ids []int64
	for _, text := range texts {
		id, err := s.createFromText(text, voice, music, autoRender, false)
		if err != nil {
			return ids, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// autoRenderAfterScript renders a video that was imported with "render right away".
func (s *Service) autoRenderAfterScript(videoID int64) {
	on, err := s.d.Store.TakeAutoRender(videoID)
	if err != nil || !on {
		return
	}
	if err := s.Render(videoID); err != nil {
		_ = s.d.Store.SetStatus(videoID, store.StatusScriptReview, "Chưa tự render được: "+err.Error())
		s.changed(videoID)
	}
}
