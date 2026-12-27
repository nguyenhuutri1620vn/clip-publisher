package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"clip-publisher/internal/config"
	"clip-publisher/internal/llm"
	"clip-publisher/internal/pipeline"
)

// localAITimeout: a model on this Mac reads and writes far slower than a service.
const localAITimeout = 30 * time.Minute

// ai is the model chosen in Settings, with its API key.
func (s *Service) ai() llm.Asker { return llm.New(s.d.Settings(), s.d.Runner, s.d.Secrets.Get) }

func (s *Service) aiTimeout() time.Duration {
	if s.d.Settings().AIProvider == config.ProviderOllama {
		return max(s.d.ClaudeTimeout, localAITimeout)
	}
	return s.d.ClaudeTimeout
}

// SetAIKey keeps the API key of a provider in the Keychain; an empty key removes it.
func (s *Service) SetAIKey(provider, key string) error {
	name := llm.KeyName(provider)
	if name == "" {
		return errors.New("Model này không cần API key")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return s.d.Secrets.Delete(name)
	}
	if strings.ContainsAny(key, " \t\r\n") {
		return errors.New("API key không được có khoảng trắng")
	}
	return s.d.Secrets.Set(name, key)
}

// HasAIKey tells whether a key is saved; the key itself never goes back to the window.
func (s *Service) HasAIKey(provider string) (bool, error) {
	name := llm.KeyName(provider)
	if name == "" {
		return false, nil
	}
	k, err := s.d.Secrets.Get(name)
	return k != "", err
}

// AIModels connects to the provider in set (not saved yet) and lists its models.
func (s *Service) AIModels(ctx context.Context, set config.Settings) ([]string, error) {
	return llm.Models(ctx, llm.New(set, s.d.Runner, s.d.Secrets.Get))
}

// Doctor checks the tools, and the model when it is not the Claude Code CLI.
func (s *Service) Doctor(ctx context.Context) []pipeline.Check {
	set := s.d.Settings()
	out := pipeline.Doctor(ctx, set, s.d.Runner)
	if set.UsesClaude() {
		return out
	}
	a := llm.New(set, s.d.Runner, s.d.Secrets.Get)
	model := set.AIModelOrDefault()
	c := pipeline.Check{Name: "AI viết kịch bản: " + a.Name()}
	ids, err := llm.Models(ctx, a)
	switch {
	case err != nil:
		c.Detail = err.Error()
	case model == "":
		c.Detail = "Chưa chọn model"
	case !hasModel(ids, model):
		c.Detail = fmt.Sprintf("Kết nối được nhưng không thấy model %s", model)
		if set.AIProvider == config.ProviderOllama {
			c.Detail += fmt.Sprintf(". Tải bằng lệnh: ollama pull %s", model)
		}
	default:
		c.OK, c.Detail = true, "Kết nối được, model "+model
	}
	return append(out, c)
}

func hasModel(ids []string, model string) bool {
	for _, id := range ids {
		if id == model || id == model+":latest" {
			return true
		}
	}
	return false
}
