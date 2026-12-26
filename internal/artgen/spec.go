// Package artgen has Claude draw scene artwork (make-video-free artwork JSON, appendix A.6) for one
// video: one `claude -p` call per drawing with no tools, checked with `history_shorts artwork
// check --dir`, repaired, previewed and optionally self-reviewed with the Read tool only.
package artgen

import "regexp"

// Spec is one drawing Claude asked for while writing the script ("new_artwork").
type Spec struct {
	Name     string   `json:"name"`
	Title    string   `json:"title"`
	Brief    string   `json:"brief"`
	Plane    string   `json:"plane,omitempty"`
	Size     string   `json:"size,omitempty"`
	Motion   string   `json:"motion,omitempty"`
	Slides   []string `json:"slides"`
	Fallback string   `json:"fallback,omitempty"` // "" = remove the layer on failure
}

// Result is what came of drawing one Spec.
type Result struct {
	Spec     Spec   `json:"spec"`
	Name     string `json:"name"`     // final file name drawn ("" when Failed)
	Rounds   int    `json:"rounds"`   // check repair rounds used
	Reviewed bool   `json:"reviewed"` // self-review changed the drawing
	Failed   bool   `json:"failed"`
	Reason   string `json:"reason,omitempty"` // Vietnamese, for notes/log
}

// NameRe is make-video-free's artwork name rule.
var NameRe = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)

// ValidName reports whether name may be an artwork file stem.
func ValidName(name string) bool { return NameRe.MatchString(name) }
