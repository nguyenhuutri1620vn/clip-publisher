package scriptgen

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/llm"
	"clip-publisher/internal/runner"
	"clip-publisher/internal/scriptmodel"
)

// Validator checks a script and returns validator errors (nil = valid).
type Validator func(ctx context.Context, script []byte) (errs []string, err error)

// InvalidScriptError means Claude could not produce a valid script within MaxRepairs rounds.
type InvalidScriptError struct {
	Errors []string
	Last   *Output
	Rounds int
}

func (e *InvalidScriptError) Error() string {
	return fmt.Sprintf("Script vẫn lỗi sau %d lần sửa", e.Rounds)
}

// Generator asks the chosen model to create or edit scripts.
type Generator struct {
	Runner     runner.Runner
	Settings   config.Settings
	AI         llm.Asker // nil = the one Settings names, without an API key
	Contract   string
	Examples   []string
	Timeout    time.Duration
	MaxRepairs int
	OnStart    func(pgid int) // optional: lets the caller record the running Claude process

	Catalog      string // theme artwork list sent after the contract ("" = none)
	ArtworkLimit int
	// Prepare runs after each Claude reply and before validate (draws new artwork); nil = skip.
	Prepare func(ctx context.Context, out *Output) error
}

// Generate asks Claude, validates, and feeds errors back up to MaxRepairs times.
func (g *Generator) Generate(ctx context.Context, r Request, validate Validator) (*Output, error) {
	var last *Output
	var errs []string
	r.Catalog, r.ArtworkLimit = g.Catalog, g.ArtworkLimit
	for round := 0; round <= g.MaxRepairs; round++ {
		out, err := g.call(ctx, BuildPrompt(g.Contract, g.Examples, r))
		if err != nil {
			return nil, err
		}
		pretty, err := prettyJSON(out.Script)
		if err != nil {
			return nil, err
		}
		out.Script = softenNarration(pretty)
		if g.Prepare != nil {
			if err := g.Prepare(ctx, out); err != nil {
				return nil, err
			}
		}
		last = out
		errs, err = validate(ctx, out.Script)
		if err != nil {
			return nil, err
		}
		if len(errs) == 0 {
			return out, nil
		}
		notes := out.Notes
		r.Current, r.Notes, r.Errors = out.Script, &notes, errs
	}
	return nil, &InvalidScriptError{Errors: errs, Last: last, Rounds: g.MaxRepairs}
}

func (g *Generator) call(ctx context.Context, prompt string) (*Output, error) {
	ai := g.AI
	if ai == nil {
		ai = llm.New(g.Settings, g.Runner, nil)
	}
	text, err := ai.Ask(ctx, llm.Request{Prompt: prompt, Timeout: g.Timeout, OnStart: g.OnStart})
	if err != nil {
		return nil, err
	}
	return ExtractOutput(text)
}

func prettyJSON(raw json.RawMessage) (json.RawMessage, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, raw, "", "  "); err != nil {
		return nil, fmt.Errorf("script AI trả về không phải JSON hợp lệ: %w", err)
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

// softenNarration writes all-capital narration words in lower case, so the voice engine does not
// read them as English; a script it cannot parse is left for the validator to report.
func softenNarration(script json.RawMessage) json.RawMessage {
	sc, err := scriptmodel.Parse(script)
	if err != nil {
		return script
	}
	out, changed, err := sc.WithSoftenedNarration("")
	if err != nil || !changed {
		return script
	}
	return out
}
