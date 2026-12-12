package scriptmodel

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// A narration word written in capitals ("TRĨ") is spoken by the voice engine as English letters
// or an English word ("FREE"), most of all when a [pause] leaves it alone in its chunk. Capitals
// stay fine on screen (title, subtitle); only narration is softened.

var (
	bracketRe = regexp.MustCompile(`\[[^\]]*\]`) // [pause 300ms], [CẦN KIỂM TRA: …] stay untouched
	wordRe    = regexp.MustCompile(`\p{L}+`)
	romanRe   = regexp.MustCompile(`^[IVXLCDM]+$`) // "Lê XIV" is a numeral, not shouting
)

func isShouted(w string) bool {
	if utf8.RuneCountInString(w) < 2 || romanRe.MatchString(w) {
		return false
	}
	for _, r := range w {
		if !unicode.IsUpper(r) {
			return false
		}
	}
	return true
}

// ShoutedWords lists the all-capital words of a narration, outside [..] markers, in order.
func ShoutedWords(narration string) []string {
	var out []string
	for _, part := range splitBrackets(narration) {
		if part.marker {
			continue
		}
		for _, w := range wordRe.FindAllString(part.text, -1) {
			if isShouted(w) {
				out = append(out, w)
			}
		}
	}
	return out
}

// SoftenCaps writes the all-capital words of a narration in lower case, keeping a capital first
// letter where a sentence starts. Markers in [..] are never changed (CLAUDE.md rule 4).
func SoftenCaps(narration string) string {
	var b strings.Builder
	for _, part := range splitBrackets(narration) {
		if part.marker {
			b.WriteString(part.text)
			continue
		}
		text := part.text
		last := 0
		for _, loc := range wordRe.FindAllStringIndex(text, -1) {
			w := text[loc[0]:loc[1]]
			b.WriteString(text[last:loc[0]])
			if isShouted(w) {
				w = strings.ToLower(w)
				if sentenceStart(b.String()) {
					r, n := utf8.DecodeRuneInString(w)
					w = string(unicode.ToUpper(r)) + w[n:]
				}
			}
			b.WriteString(w)
			last = loc[1]
		}
		b.WriteString(text[last:])
	}
	return b.String()
}

// sentenceStart reports whether a word written after prefix begins a sentence. Pause markers
// do not end a sentence, so "TRĨ… [pause 300ms] căn" keeps "căn" lower case.
func sentenceStart(prefix string) bool {
	p := strings.TrimRightFunc(bracketRe.ReplaceAllString(prefix, ""), unicode.IsSpace)
	if p == "" {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(p)
	return strings.ContainsRune(".!?", r)
}

type textPart struct {
	text   string
	marker bool
}

func splitBrackets(s string) []textPart {
	var out []textPart
	last := 0
	for _, loc := range bracketRe.FindAllStringIndex(s, -1) {
		if loc[0] > last {
			out = append(out, textPart{s[last:loc[0]], false})
		}
		out = append(out, textPart{s[loc[0]:loc[1]], true})
		last = loc[1]
	}
	if last < len(s) {
		out = append(out, textPart{s[last:], false})
	}
	return out
}

// WithSoftenedNarration returns the script JSON with SoftenCaps applied to one slide's narration,
// or to every slide when id is "". changed is false when nothing needed softening.
func (s *Script) WithSoftenedNarration(id string) (out []byte, changed bool, err error) {
	slides := copySlides(s.slides)
	for i, sl := range s.Slides {
		if id != "" && sl.ID != id {
			continue
		}
		soft := SoftenCaps(sl.Narration)
		if soft == sl.Narration {
			continue
		}
		if err := slides[i].set("narration", soft); err != nil {
			return nil, false, err
		}
		changed = true
	}
	if id != "" {
		if _, err := s.index(id); err != nil {
			return nil, false, err
		}
	}
	out, err = s.render(slides)
	return out, changed, err
}
