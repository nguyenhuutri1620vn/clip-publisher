package scriptgen

import (
	"encoding/json"
	"errors"
	"fmt"

	"clip-publisher/internal/artgen"
	"clip-publisher/internal/claudecli"
	"clip-publisher/internal/scriptmodel"
)

// Output is what Claude returns.
type Output struct {
	Script  json.RawMessage   `json:"script"`
	Notes   scriptmodel.Notes `json:"notes"`
	Summary string            `json:"summary"`
	// NewArtwork are drawings Claude asks for; the script already names them.
	NewArtwork []artgen.Spec `json:"new_artwork"`
}

// ParseEnvelope unwraps `claude -p --output-format json` output (see claudecli.ParseEnvelope).
var ParseEnvelope = claudecli.ParseEnvelope

// ExtractOutput finds the JSON object in Claude's reply (plain, fenced, or surrounded by prose).
func ExtractOutput(text string) (*Output, error) {
	obj, err := claudecli.JSONObject(text)
	if err != nil {
		return nil, err
	}
	var o Output
	if err := json.Unmarshal([]byte(obj), &o); err != nil {
		return nil, fmt.Errorf("JSON của Claude không hợp lệ: %w", err)
	}
	if len(o.Script) == 0 || string(o.Script) == "null" {
		return nil, errors.New(`JSON của Claude thiếu "script"`)
	}
	if o.Notes.Slides == nil {
		o.Notes.Slides = map[string]scriptmodel.SlideNote{}
	}
	return &o, nil
}
