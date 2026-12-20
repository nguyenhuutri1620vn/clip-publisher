// Package scriptgen turns the owner's free-form scene text into a history-shorts script.json by
// calling the Claude Code CLI, then repairs it until `history_shorts validate` accepts it.
package scriptgen

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"clip-publisher/internal/artgen"
)

// section returns the text from the line starting with `start` up to (not incl.) the next line
// starting with `end`, or to the end of the document.
func section(doc, start, end string) (string, bool) {
	lines := strings.Split(doc, "\n")
	from := -1
	for i, l := range lines {
		if from < 0 && strings.HasPrefix(l, start) {
			from = i
			continue
		}
		if from >= 0 && strings.HasPrefix(l, end) {
			return strings.Join(lines[from:i], "\n"), true
		}
	}
	if from < 0 {
		return "", false
	}
	return strings.Join(lines[from:], "\n"), true
}

// LoadContract reads the script.json contract (§6 + Appendix A) from make-video-free's spec.
func LoadContract(videoRepo string) (string, error) {
	b, err := os.ReadFile(filepath.Join(videoRepo, "docs", "raw_requirement.md"))
	if err != nil {
		return "", fmt.Errorf("không đọc được hợp đồng script.json: %w", err)
	}
	doc := string(b)
	data, ok1 := section(doc, "## 6. Data Contracts", "## 7.")
	appA, ok2 := section(doc, "## Appendix A", "## Appendix B")
	if !ok1 || !ok2 {
		return "", errors.New("không tìm thấy mục 6 / Phụ lục A trong make-video-free/docs/raw_requirement.md")
	}
	return data + "\n\n" + appA, nil
}

// examplePaths are the scripts shown to Claude, relative to make-video-free. co_loa is the schema
// 2.6 pilot (animated shots, moves, camera, transitions), the shape new scripts should take; the
// older examples show scenes and the female roles. The warrior-kit fixture shows the male roles'
// syntax, since no example video uses them yet.
var examplePaths = []string{
	filepath.Join("examples", "co_loa", "script.json"),
	filepath.Join("examples", "hai_ba_trung", "script.json"),
	filepath.Join("examples", "vuong_trieu_nu", "script.json"),
	filepath.Join("tests", "data", "warrior_script.json"),
}

// LoadExamples returns the example scripts that exist in make-video-free.
func LoadExamples(videoRepo string) ([]string, error) {
	var out []string
	for _, p := range examplePaths {
		b, err := os.ReadFile(filepath.Join(videoRepo, p))
		if err == nil {
			out = append(out, string(b))
		}
	}
	if len(out) == 0 {
		return nil, errors.New("không tìm thấy script mẫu trong make-video-free/examples")
	}
	return out, nil
}

// LoadContract3D reads make-video-3d's script contract (docs/contract.md, the whole file).
func LoadContract3D(repo string) (string, error) {
	b, err := os.ReadFile(filepath.Join(repo, "docs", "contract.md"))
	if err != nil {
		return "", fmt.Errorf("không đọc được hợp đồng script 3D (make-video-3d/docs/contract.md): %w", err)
	}
	return string(b), nil
}

// LoadExamples3D returns make-video-3d's example scripts (examples/*/script.json).
func LoadExamples3D(repo string) ([]string, error) {
	paths, _ := filepath.Glob(filepath.Join(repo, "examples", "*", "script.json"))
	sort.Strings(paths)
	var out []string
	for _, p := range paths {
		if b, err := os.ReadFile(p); err == nil {
			out = append(out, string(b))
		}
	}
	if len(out) == 0 {
		return nil, errors.New("không tìm thấy script mẫu trong make-video-3d/examples")
	}
	return out, nil
}

// LoadArtworkCatalog lists the theme's artwork library, one "name — title — description" per
// line (read at run time; an empty library is "").
func LoadArtworkCatalog(videoRepo string) (string, error) {
	dir := artgen.LibraryDir(videoRepo)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", fmt.Errorf("không đọc được thư viện artwork: %w", err)
	}
	var lines []string
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		if e.IsDir() || !ok || !artgen.ValidName(name) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		var f struct {
			Title       string `json:"title"`
			Description string `json:"description"`
		}
		_ = json.Unmarshal(b, &f)
		lines = append(lines, name+" — "+f.Title+" — "+f.Description)
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n"), nil
}
