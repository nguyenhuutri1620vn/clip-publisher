// Package caption asks Claude for a short post caption for a finished video (raw requirement:
// caption per platform). The caption is one line of at most MaxChars characters that carries the
// channel's hashtags.
package caption

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"clip-publisher/internal/claudecli"
	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

// MaxChars is the longest caption, hashtags and spaces included.
const MaxChars = 100

// Hashtags must appear in every caption.
var Hashtags = []string{"#lichsuvietnam", "#matsu"}

// FileName is the caption file in a video's folder.
const FileName = "caption.txt"

// minText and maxText are the length the caption text (without hashtags) aims for.
const minText, maxText = 20, 45

// maxNarration caps how much narration goes into the prompt.
const maxNarration = 3000

// FirstEpisode is the episode number of the first video numbered by the app (the channel had
// posted up to Ep 43 before).
const FirstEpisode = 44

// Input is what the caption is written from.
type Input struct {
	Title     string
	Narration []string // one entry per slide, in order
	Episode   int      // > 0: the caption starts with "Ep N | "
}

// Prefix is the start of an episode's caption ("" for 0).
func Prefix(episode int) string {
	if episode <= 0 {
		return ""
	}
	return fmt.Sprintf("Ep %d | ", episode)
}

var epPrefix = regexp.MustCompile(`(?i)^\s*ep\s*\d+\s*\|\s*`)

// WithEpisode puts "Ep N | " at the start of a caption, replacing any episode prefix it has
// (episode 0 removes it).
func WithEpisode(caption string, episode int) string {
	return Prefix(episode) + epPrefix.ReplaceAllString(Normalize(caption), "")
}

// Len counts characters the way a reader does (runes, not bytes).
func Len(s string) int { return utf8.RuneCountInString(s) }

// Normalize joins the caption into one line with single spaces.
func Normalize(s string) string { return strings.Join(strings.Fields(s), " ") }

// WithHashtags appends the hashtags the caption lacks (matched without regard to case).
func WithHashtags(s string) string {
	s = Normalize(s)
	low := strings.ToLower(s)
	for _, h := range Hashtags {
		if !strings.Contains(low, strings.ToLower(h)) {
			s = strings.TrimSpace(s + " " + h)
		}
	}
	return s
}

// Problems lists what is wrong with a caption, in Vietnamese ("" problems = fine).
func Problems(s string) []string {
	var out []string
	if n := Len(s); n > MaxChars {
		out = append(out, fmt.Sprintf("Caption dài %d ký tự, quá %d", n, MaxChars))
	}
	low := strings.ToLower(s)
	for _, h := range Hashtags {
		if !strings.Contains(low, strings.ToLower(h)) {
			out = append(out, "Caption thiếu "+h)
		}
	}
	return out
}

// Prompt is the request sent to Claude; previous and its length are given on a retry.
func Prompt(in Input, previous string) string {
	var b strings.Builder
	tags := strings.Join(Hashtags, " ")
	fmt.Fprintf(&b, `You write the post caption for a Vietnamese history short video (TikTok, YouTube Shorts, Facebook Reels).

Write like a thoughtful Vietnamese storyteller who respects history: serious and natural, the way a
person speaks, never a textbook line, a news headline or an ad. The caption must make people curious
enough to watch to the end: hint at the mystery, the paradox or the stakes, and hold back the answer.

Rules:
- Vietnamese, one line. Keep the text short: aim for %d to %d characters before the hashtags
  (hard limit: %d characters for your text alone, spaces included).
- Write only the text: the app adds the episode number before it and the hashtags %s after it.
  No hashtags, no "Ep" number.
- Pick ONE striking thing from the video (a paradox, a hidden reason, an unexpected outcome) and
  raise the question it leaves open, or state it so the reader wants the rest. Vary the form: a
  question, an unfinished thought, a quiet contrast.
- Serious tone: no jokes, no slang or teasing ("ủa", "ghê", "luôn á", "trời ơi"), no laughing emoji.
  No emoji at all is best.
- Do not open with a year or a date, do not stack facts, no heavy formal words, no template
  questions like "Bạn có tin không?" or "Bạn có biết?".
- Only facts the narration states; nothing made up. No quotation marks around the caption.

Tone, from other videos (do not copy them):
- Too stiff: "Năm 1428, Lê Lợi trả gươm thần cho Rùa Vàng tại hồ Tả Vọng. Bạn có biết?"
- Too playful: "Mượn gươm xong còn đi trả, vua mình uy tín ghê 🐢"
- Better: "Thanh gươm giúp đánh thắng giặc, vì sao lại phải trả về hồ?"
- Too stiff: "Trận Bạch Đằng 938: chiến thuật cọc gỗ đánh bại quân Nam Hán."
- Better: "Ngô Quyền chỉ chờ một điều: con nước rút"

Reply with only this JSON object: {"caption": "..."}

Video title: %s

Narration:
`, minText, maxText, textBudget(in.Episode), tags, in.Title)
	narr := strings.Join(in.Narration, "\n")
	if Len(narr) > maxNarration {
		narr = string([]rune(narr)[:maxNarration]) + "…"
	}
	b.WriteString(narr)
	b.WriteString("\n")
	if previous != "" {
		fmt.Fprintf(&b, "\nYour previous text had %d characters, more than %d. Write a much shorter one:\n%s\n", Len(previous), textBudget(in.Episode), previous)
	}
	return b.String()
}

// textBudget is how long Claude's text may be once the prefix and hashtags are added.
func textBudget(episode int) int {
	return MaxChars - Len(Prefix(episode)) - Len(strings.Join(Hashtags, " ")) - 1
}

// Compose builds the caption from Claude's text: episode prefix, text, hashtags.
func Compose(episode int, text string) string {
	return WithEpisode(WithHashtags(text), episode)
}

// Writer calls Claude for captions.
type Writer struct {
	Runner   runner.Runner
	Settings config.Settings
	Timeout  time.Duration
	Tries    int // Claude calls before giving up (default 3)
}

// Write returns a caption that passes Problems.
func (w *Writer) Write(ctx context.Context, in Input) (string, error) {
	tries := w.Tries
	if tries <= 0 {
		tries = 3
	}
	previous := ""
	for i := 0; i < tries; i++ {
		text, err := w.call(ctx, Prompt(in, previous))
		if err != nil {
			return "", err
		}
		c := Compose(in.Episode, text)
		if len(Problems(c)) == 0 {
			return c, nil
		}
		previous = Normalize(text)
	}
	return "", fmt.Errorf("Claude chưa viết được caption trong %d ký tự sau %d lần thử", MaxChars, tries)
}

func (w *Writer) call(ctx context.Context, prompt string) (string, error) {
	c := runner.Cmd{
		Name:    w.Settings.ClaudeBin,
		Args:    append(append([]string(nil), claudecli.NoToolsArgs...), config.ClaudeModelArgs(w.Settings)...),
		Stdin:   prompt,
		Dir:     os.TempDir(), // neutral cwd: no project CLAUDE.md pulled into the prompt
		Env:     runner.ChildEnv(os.Environ(), filepath.Dir(w.Settings.ClaudeBin)),
		Timeout: w.Timeout,
	}
	res, err := w.Runner.Run(ctx, c, nil)
	switch {
	case errors.Is(err, runner.ErrTimeout):
		return "", fmt.Errorf("Claude chạy quá thời gian (%s)", w.Timeout)
	case err != nil:
		return "", fmt.Errorf("không chạy được Claude: %w", err)
	case res.ExitCode != 0:
		return "", fmt.Errorf("Claude thoát với mã %d: %s", res.ExitCode, claudecli.LastLine(res.Output))
	}
	text, err := claudecli.ParseEnvelope([]byte(res.Output))
	if err != nil {
		return "", err
	}
	obj, err := claudecli.JSONObject(text)
	if err != nil {
		return "", err
	}
	var out struct {
		Caption string `json:"caption"`
	}
	if err := json.Unmarshal([]byte(obj), &out); err != nil || strings.TrimSpace(out.Caption) == "" {
		return "", errors.New(`Claude không trả về "caption"`)
	}
	return out.Caption, nil
}

// Read returns the saved caption of a video folder ("" when none).
func Read(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
