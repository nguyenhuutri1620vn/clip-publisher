// Package llm asks a text model one question and returns its answer. The model may be the Claude
// Code CLI, Google Gemini, a local Ollama, or any service that speaks the OpenAI chat API.
package llm

import (
	"context"
	"errors"
	"fmt"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/runner"
)

// Request is one question. A model can only answer with text: it never gets tools that write.
type Request struct {
	Prompt string
	// Image is a PNG file in Dir the model should look at ("" = none).
	Image string
	// Dir is where the Claude CLI runs ("" = the temporary folder, so no CLAUDE.md is pulled in).
	Dir     string
	Timeout time.Duration
	OnStart func(pgid int) // the CLI's process group; never called for a service over HTTP
	// SkipModel leaves the CLI on its own default model (drawings).
	SkipModel bool
}

// Asker answers questions.
type Asker interface {
	Ask(ctx context.Context, r Request) (string, error)
	// Name is how error messages call the model ("Claude", "Gemini"…).
	Name() string
}

// ErrCanceled means the caller's context ended.
var ErrCanceled = errors.New("đã huỷ")

// Keys reads an API key by name ("" when none is saved).
type Keys func(name string) (string, error)

// KeyName is where the API key of a provider is kept ("" = the provider needs none).
func KeyName(provider string) string {
	switch provider {
	case config.ProviderGemini, config.ProviderOpenAI:
		return "ai_key_" + provider
	}
	return ""
}

// New returns the model chosen in Settings.
func New(s config.Settings, r runner.Runner, keys Keys) Asker {
	key := func() (string, error) {
		n := KeyName(s.AIProvider)
		if n == "" || keys == nil {
			return "", nil
		}
		return keys(n)
	}
	switch s.AIProvider {
	case config.ProviderGemini:
		return &chatAPI{name: "Gemini", base: geminiBase, model: s.AIModelOrDefault(), key: key, needKey: true}
	case config.ProviderOpenAI:
		return &chatAPI{name: "Dịch vụ AI", base: s.AIBaseURL, model: s.AIModel, key: key}
	case config.ProviderOllama:
		return &ollama{base: s.OllamaURL(), model: s.AIModelOrDefault()}
	}
	return &claude{runner: r, settings: s}
}

func timeoutError(name string, d time.Duration) error {
	return fmt.Errorf("%s chạy quá thời gian (%s)", name, d)
}
