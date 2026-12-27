package llm

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"clip-publisher/internal/claudecli"
	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

// claude runs `claude -p`.
type claude struct {
	runner   runner.Runner
	settings config.Settings
}

func (*claude) Name() string { return "Claude" }

func (c *claude) Ask(ctx context.Context, r Request) (string, error) {
	args := claudecli.NoToolsArgs
	if r.Image != "" {
		args = claudecli.ReadOnlyArgs // the prompt names the file; Claude opens it itself
	}
	args = append([]string(nil), args...)
	if !r.SkipModel {
		args = append(args, config.ClaudeModelArgs(c.settings)...)
	}
	dir := r.Dir
	if dir == "" {
		dir = os.TempDir()
	}
	res, err := c.runner.Run(ctx, runner.Cmd{
		Name:    c.settings.ClaudeBin,
		Args:    args,
		Stdin:   r.Prompt,
		Dir:     dir,
		Env:     runner.ChildEnv(os.Environ(), filepath.Dir(c.settings.ClaudeBin)),
		Timeout: r.Timeout,
		OnStart: r.OnStart,
	}, nil)
	switch {
	case errors.Is(err, runner.ErrTimeout):
		return "", timeoutError("Claude", r.Timeout)
	case err != nil:
		return "", fmt.Errorf("không chạy được Claude: %w", err)
	case res.ExitCode != 0:
		return "", fmt.Errorf("Claude thoát với mã %d: %s", res.ExitCode, claudecli.LastLine(res.Output))
	}
	return claudecli.ParseEnvelope([]byte(res.Output))
}
