package artgen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"clip-publisher/internal/claudecli"
	"clip-publisher/internal/config"
	"clip-publisher/internal/pipeline"
	"clip-publisher/internal/runner"
)

// TmpDir is where work files live inside a video's artwork folder.
const TmpDir = ".tmp"

// Drawer draws artwork with Claude and checks it with history_shorts.
type Drawer struct {
	Runner     runner.Runner
	Settings   config.Settings
	Contract   Contract
	Timeout    time.Duration
	MaxRepairs int            // 3
	OnStart    func(pgid int) // optional: lets the caller record running processes
}

const (
	reasonCanceled = "Đã huỷ"
)

// Draw draws spec into dir (videos/<slug>/artwork) and writes only under dir. scenes is the
// "Hình ảnh" and narration of the slides that use it; feedback/prev are for "Vẽ lại".
func (d *Drawer) Draw(ctx context.Context, dir string, spec Spec, scenes, feedback string, prev []byte) Result {
	res := Result{Spec: spec}
	fail := func(reason string) Result {
		res.Failed, res.Reason, res.Name = true, reason, ""
		return res
	}
	if !ValidName(spec.Name) {
		return fail(fmt.Sprintf("Tên hình %q không hợp lệ", spec.Name))
	}
	target := filepath.Join(dir, spec.Name+".json")
	if _, err := os.Stat(target); err == nil {
		return fail(fmt.Sprintf("Đã có hình tên %s, không ghi đè", spec.Name))
	}
	tmp := filepath.Join(dir, TmpDir)
	work := filepath.Join(tmp, spec.Name+".json")
	png := filepath.Join(tmp, spec.Name+".png")
	clean := func() { _ = os.Remove(work); _ = os.Remove(png) }
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return fail(fmt.Sprintf("Không tạo được thư mục hình: %v", err))
	}
	clean()

	result := func(r Result) Result { // every failure after this point
		clean()
		if ctx.Err() != nil {
			r.Reason = reasonCanceled
			return r // a cancel is not a drawing outcome worth logging
		}
		_ = AppendLog(dir, r)
		return r
	}

	// Draw and repair until the checker accepts it.
	maxRepairs := d.MaxRepairs
	prompt := DrawPrompt(d.Contract, spec, scenes, feedback, prev)
	var current []byte
	for round := 0; ; round++ {
		reply, err := d.claude(ctx, claudecli.NoToolsArgs, os.TempDir(), prompt)
		if err != nil {
			return result(fail(err.Error()))
		}
		obj, errs := artworkObject(reply)
		if errs == nil {
			current = obj
			if err := os.WriteFile(work, obj, 0o644); err != nil {
				return result(fail(fmt.Sprintf("Không ghi được hình: %v", err)))
			}
			errs, err = d.check(ctx, tmp, spec.Name)
			if err != nil {
				return result(fail(err.Error()))
			}
		}
		if len(errs) == 0 {
			res.Rounds = round
			break
		}
		if round >= maxRepairs {
			res.Rounds = round
			return result(fail(fmt.Sprintf("Hình vẫn lỗi sau %d lần sửa", maxRepairs)))
		}
		prompt = RepairPrompt(d.Contract, spec, scenes, current, errs)
	}

	// Preview, then one self-review that may only Read the preview.
	hasPNG := d.preview(ctx, tmp, spec.Name, png)
	if hasPNG && d.Settings.ArtworkSelfReview {
		if reviewed := d.review(ctx, tmp, spec, current, work); reviewed {
			res.Reviewed = true
			hasPNG = d.preview(ctx, tmp, spec.Name, png)
		}
	}
	if ctx.Err() != nil {
		return result(fail(reasonCanceled))
	}

	// Publish: never over an existing file (a hard link fails if the target exists).
	if err := os.Link(work, target); err != nil {
		if errors.Is(err, os.ErrExist) {
			return result(fail(fmt.Sprintf("Đã có hình tên %s, không ghi đè", spec.Name)))
		}
		return result(fail(fmt.Sprintf("Không lưu được hình: %v", err)))
	}
	_ = os.Remove(work)
	if hasPNG {
		_ = os.Rename(png, filepath.Join(dir, spec.Name+".png"))
	}
	res.Name = spec.Name
	if err := AppendLog(dir, res); err != nil {
		return res // the drawing is saved; a missing log line only loses history
	}
	return res
}

// review runs the self-review call; true when a revised drawing passed the check and replaced
// the work file (a failing revision restores the previous one).
func (d *Drawer) review(ctx context.Context, tmp string, spec Spec, current []byte, work string) bool {
	reply, err := d.claude(ctx, claudecli.ReadOnlyArgs, tmp, ReviewPrompt(d.Contract, spec, spec.Name+".png", current))
	if err != nil {
		return false
	}
	text, err := claudecli.JSONObject(reply)
	if err != nil {
		return false
	}
	var probe map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &probe) != nil {
		return false
	}
	if _, isArt := probe["parts"]; !isArt {
		return false // {"ok": true} or something else: keep the drawing
	}
	if err := os.WriteFile(work, []byte(text), 0o644); err != nil {
		return false
	}
	if errs, err := d.check(ctx, tmp, spec.Name); err != nil || len(errs) > 0 {
		_ = os.WriteFile(work, current, 0o644)
		return false
	}
	return true
}

func (d *Drawer) claude(ctx context.Context, args []string, dir, prompt string) (string, error) {
	c := runner.Cmd{
		Name:    d.Settings.ClaudeBin,
		Args:    append([]string(nil), args...),
		Stdin:   prompt,
		Dir:     dir,
		Env:     runner.ChildEnv(os.Environ(), filepath.Dir(d.Settings.ClaudeBin)),
		Timeout: d.Timeout,
		OnStart: d.OnStart,
	}
	res, err := d.Runner.Run(ctx, c, nil)
	switch {
	case ctx.Err() != nil:
		return "", errors.New(reasonCanceled)
	case errors.Is(err, runner.ErrTimeout):
		return "", fmt.Errorf("Claude vẽ quá thời gian (%s)", d.Timeout)
	case err != nil:
		return "", fmt.Errorf("không chạy được Claude: %w", err)
	case res.ExitCode != 0:
		return "", fmt.Errorf("Claude thoát với mã %d: %s", res.ExitCode, claudecli.LastLine(res.Output))
	}
	return claudecli.ParseEnvelope([]byte(res.Output))
}

func (d *Drawer) check(ctx context.Context, dir, name string) ([]string, error) {
	res, err := d.Runner.Run(ctx, pipeline.ArtworkCheckCmd(d.Settings, dir, name), nil)
	if ctx.Err() != nil {
		return nil, errors.New(reasonCanceled)
	}
	if err != nil {
		return nil, fmt.Errorf("không chạy được artwork check: %w", err)
	}
	ok, errs := pipeline.ParseArtworkCheck(res.Output, name)
	if ok {
		return nil, nil
	}
	if len(errs) == 0 {
		errs = []string{"artwork check failed: " + claudecli.LastLine(res.Output)}
	}
	return errs, nil
}

func (d *Drawer) preview(ctx context.Context, dir, name, png string) bool {
	_ = os.Remove(png)
	res, err := d.Runner.Run(ctx, pipeline.ArtworkPreviewCmd(d.Settings, dir, name, png), nil)
	if err != nil || res.ExitCode != 0 {
		return false
	}
	st, err := os.Stat(png)
	return err == nil && st.Size() > 0
}

// artworkObject returns the drawing from a reply, or the error list a repair round sends back.
func artworkObject(reply string) ([]byte, []string) {
	text, err := claudecli.JSONObject(reply)
	if err != nil {
		return nil, []string{"the reply held no JSON object"}
	}
	var v map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		return nil, []string{"the reply is not valid JSON: " + err.Error()}
	}
	if _, ok := v["parts"]; !ok {
		return nil, []string{`the reply is not an artwork object (no "parts")`}
	}
	return []byte(strings.TrimSpace(text) + "\n"), nil
}
