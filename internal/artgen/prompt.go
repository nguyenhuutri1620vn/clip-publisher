package artgen

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Contract is the artwork format, read at run time from make-video-free (never hard-coded).
type Contract struct {
	Guide      string            // docs/artwork-guide.md
	FormatA6   string            // the A.6 paragraph of docs/raw_requirement.md
	Palette    []string          // palette keys of themes/son_mai/theme.json
	Examples   map[string]string // name → file text of a few approved library drawings
	LibraryDir string            // themes/son_mai/artwork, for the fallback example
}

// ExampleNames are the approved, detailed drawings shown to Claude (those that exist).
var ExampleNames = []string{"throne", "twelve_flags", "torch"}

// ThemeDir is the theme folder the app uses.
func ThemeDir(videoRepo string) string { return filepath.Join(videoRepo, "themes", "son_mai") }

// LibraryDir is the theme's shared artwork folder.
func LibraryDir(videoRepo string) string { return filepath.Join(ThemeDir(videoRepo), "artwork") }

// LoadContract reads the artwork guide, appendix A.6, the palette keys and example drawings.
func LoadContract(videoRepo string) (Contract, error) {
	guide, err := os.ReadFile(filepath.Join(videoRepo, "docs", "artwork-guide.md"))
	if err != nil {
		return Contract{}, fmt.Errorf("không đọc được hướng dẫn vẽ artwork: %w", err)
	}
	spec, err := os.ReadFile(filepath.Join(videoRepo, "docs", "raw_requirement.md"))
	if err != nil {
		return Contract{}, fmt.Errorf("không đọc được Phụ lục A.6: %w", err)
	}
	doc := string(spec)
	start := strings.Index(doc, "**A.6")
	if start < 0 {
		return Contract{}, errors.New("không tìm thấy Phụ lục A.6 trong make-video-free/docs/raw_requirement.md")
	}
	a6 := doc[start:]
	if end := strings.Index(a6, "**A.7"); end >= 0 {
		a6 = a6[:end]
	}
	themeRaw, err := os.ReadFile(filepath.Join(ThemeDir(videoRepo), "theme.json"))
	if err != nil {
		return Contract{}, fmt.Errorf("không đọc được theme.json: %w", err)
	}
	var theme struct {
		Palette map[string]json.RawMessage `json:"palette"`
	}
	if err := json.Unmarshal(themeRaw, &theme); err != nil || len(theme.Palette) == 0 {
		return Contract{}, errors.New("theme.json không có bảng màu (palette)")
	}
	keys := make([]string, 0, len(theme.Palette))
	for k := range theme.Palette {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	c := Contract{
		Guide: string(guide), FormatA6: strings.TrimSpace(a6), Palette: keys,
		Examples: map[string]string{}, LibraryDir: LibraryDir(videoRepo),
	}
	for _, n := range ExampleNames {
		if b, err := os.ReadFile(filepath.Join(c.LibraryDir, n+".json")); err == nil {
			c.Examples[n] = string(b)
		}
	}
	return c, nil
}

// examples are the contract's examples plus the spec's fallback drawing, in a stable order.
func (c Contract) examples(fallback string) [][2]string {
	var out [][2]string
	for _, n := range ExampleNames {
		if t, ok := c.Examples[n]; ok {
			out = append(out, [2]string{n, t})
		}
	}
	if fallback != "" && ValidName(fallback) && c.Examples[fallback] == "" && c.LibraryDir != "" {
		if b, err := os.ReadFile(filepath.Join(c.LibraryDir, fallback+".json")); err == nil {
			out = append(out, [2]string{fallback, string(b)})
		}
	}
	return out
}

const drawRules = `HARD RULES:
- Reply with ONE JSON artwork object (format "1") and nothing else: no prose, no code fence.
- Colours: only the palette keys listed below. Never black outlines: outline with gold/gold_dk.
- No text or letters, no human faces or figures, no logos, no copy or likeness of a real painting,
  photo or artefact. People are drawn by the app's character kit, not by you.
- The lacquer (sơn mài) look: flat shapes, gold-leaf highlights, eggshell inlay, gentle gradients.
- Motion only if the brief asks for it, using flicker/wave/sway/rise/pulse as the guide explains.
- Respect the limits of the format (parts, path numbers, coordinates).`

// DrawPrompt is the prompt for a first drawing (or a "Vẽ lại" when feedback/prev are given).
func DrawPrompt(c Contract, s Spec, scenes, feedback string, prev []byte) string {
	var b strings.Builder
	b.WriteString("You draw one scene object for a Vietnamese lacquer-painting (sơn mài) history short.\n")
	b.WriteString("The drawing is an artwork JSON file read by make-video-free's renderer.\n\n")
	b.WriteString(drawRules + "\n\n")
	b.WriteString("PALETTE KEYS: " + strings.Join(c.Palette, ", ") + "\n\n")
	b.WriteString("=== ARTWORK GUIDE ===\n" + c.Guide + "\n\n")
	b.WriteString("=== FORMAT (appendix A.6) ===\n" + c.FormatA6 + "\n\n")
	for _, ex := range c.examples(s.Fallback) {
		fmt.Fprintf(&b, "=== APPROVED EXAMPLE %s.json ===\n%s\n\n", ex[0], ex[1])
	}
	b.WriteString("=== WHAT TO DRAW ===\n")
	fmt.Fprintf(&b, "name: %s\ntitle (Vietnamese, use as \"title\"): %s\nbrief: %s\n", s.Name, s.Title, s.Brief)
	if s.Plane != "" {
		fmt.Fprintf(&b, "plane: %s\n", s.Plane)
	}
	if s.Size != "" {
		fmt.Fprintf(&b, "size: %s\n", s.Size)
	}
	if s.Motion != "" {
		fmt.Fprintf(&b, "motion: %s\n", s.Motion)
	}
	if strings.TrimSpace(scenes) != "" {
		b.WriteString("\n=== THE SCENES THAT USE IT (Vietnamese) ===\n" + scenes + "\n")
	}
	if len(prev) > 0 {
		b.WriteString("\n=== PREVIOUS DRAWING (the owner wants a new version) ===\n" + string(prev) + "\n")
	}
	if strings.TrimSpace(feedback) != "" {
		b.WriteString("\n=== OWNER FEEDBACK (Vietnamese) ===\n" + feedback + "\n")
	}
	b.WriteString("\nReply with ONE JSON artwork object and nothing else.\n")
	return b.String()
}

// RepairPrompt asks for the same drawing with the checker's errors fixed.
func RepairPrompt(c Contract, s Spec, scenes string, current []byte, errs []string) string {
	return DrawPrompt(c, s, scenes, "", nil) +
		"\n=== CURRENT DRAWING ===\n" + string(current) +
		"\n\n=== CHECK ERRORS (fix every one, keep the rest) ===\n- " + strings.Join(errs, "\n- ") +
		"\n\nReply with the complete corrected JSON artwork object and nothing else.\n"
}

// ReviewPrompt asks Claude to look at the preview PNG (Read tool only) and fix what reads badly.
func ReviewPrompt(c Contract, s Spec, png string, current []byte) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Open %s with the Read tool, or look at it if it is attached. It is a preview of the artwork below, drawn by the renderer.\n", png)
	fmt.Fprintf(&b, "Compare it with the brief: %s\n", s.Brief)
	b.WriteString("Reply {\"ok\": true} if it reads clearly at phone size and matches the brief.\n")
	b.WriteString("Otherwise reply the complete corrected artwork object. Reply JSON only.\n\n")
	b.WriteString(drawRules + "\n\nPALETTE KEYS: " + strings.Join(c.Palette, ", ") + "\n\n")
	b.WriteString("=== FORMAT (appendix A.6) ===\n" + c.FormatA6 + "\n\n")
	b.WriteString("=== CURRENT DRAWING ===\n" + string(current) + "\n")
	return b.String()
}
