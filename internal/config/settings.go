// Package config holds the app settings: where the sibling projects and tools live.
package config

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"clip-publisher/internal/store"
)

// Settings are the user-editable paths and defaults (PRD F1).
type Settings struct {
	VideoRepo   string `json:"video_repo"`
	VoiceRepo   string `json:"voice_repo"`
	VideoPython string `json:"video_python"`
	VoiceBin    string `json:"voice_bin"`
	ClaudeBin   string `json:"claude_bin"`
	ClaudeModel string `json:"claude_model"` // passed as `claude --model`; ClaudeModelCLI = the CLI's own default
	// AIProvider writes scripts, captions and drawings: ProviderClaude (default), ProviderGemini,
	// ProviderOllama or ProviderOpenAI. API keys are kept in the Keychain, never here.
	AIProvider   string `json:"ai_provider"`
	AIModel      string `json:"ai_model"`    // model of a provider other than Claude; "" = its default
	AIBaseURL    string `json:"ai_base_url"` // address for ProviderOpenAI, or an Ollama that is not on the usual port
	Workspace    string `json:"workspace"`
	DefaultVoice string `json:"default_voice"`
	DefaultMusic string `json:"default_music"`
	// CleanupDays: videos untouched for this many days get their heavy files removed.
	CleanupDays int `json:"cleanup_days"`
	// CleanupAuto runs that cleanup every time the app starts.
	CleanupAuto bool `json:"cleanup_auto"`
	// MusicVolume is the --music-volume passed to make_video.py (0 to 2; the tool's own default is 0.6).
	MusicVolume float64 `json:"music_volume"`
	// MaxNewArtwork caps the artwork Claude draws for one video (0 = draw nothing).
	MaxNewArtwork int `json:"max_new_artwork"`
	// ArtworkSelfReview lets Claude look at each drawing's preview once and fix it.
	ArtworkSelfReview bool `json:"artwork_self_review"`
	// Video3DRepo / Video3DPython locate make-video-3d, the renderer of "3d-…" scripts.
	Video3DRepo   string `json:"video3d_repo"`
	Video3DPython string `json:"video3d_python"`
}

// DefaultCleanupDays is the cleanup age used when none is saved.
const DefaultCleanupDays = 10

// DefaultMusicVolume keeps background music under the narration.
const DefaultMusicVolume = 0.25

// DefaultMaxNewArtwork is the default cap on new artwork per video.
const DefaultMaxNewArtwork = 8

const settingsKey = "settings"

// Who answers the app's questions.
const (
	ProviderClaude = "claude"
	ProviderGemini = "gemini"
	ProviderOllama = "ollama"
	ProviderOpenAI = "openai" // any service with the OpenAI chat API
)

const defaultOllamaURL = "http://127.0.0.1:11434"

// defaultAIModel is used while no model is picked (ProviderOpenAI has none: it must be picked).
var defaultAIModel = map[string]string{ProviderGemini: "gemini-helium", ProviderOllama: "qwen3:8b"}

// AIModelOrDefault is the model to ask, for a provider other than Claude.
func (s Settings) AIModelOrDefault() string {
	if s.AIModel != "" {
		return s.AIModel
	}
	return defaultAIModel[s.AIProvider]
}

// OllamaURL is where Ollama listens.
func (s Settings) OllamaURL() string {
	if s.AIBaseURL != "" {
		return s.AIBaseURL
	}
	return defaultOllamaURL
}

// UsesClaude tells whether the Claude Code CLI is the chosen model.
func (s Settings) UsesClaude() bool { return s.AIProvider == "" || s.AIProvider == ProviderClaude }

// ClaudeModelCLI means "do not pass --model": Claude Code uses its own default model.
const ClaudeModelCLI = "default"

// ClaudeModels are the model choices offered in Settings, cheapest first.
var ClaudeModels = []string{"haiku", "sonnet", "opus", ClaudeModelCLI}

// ClaudeModelArgs returns the `--model` arguments for s (none for ClaudeModelCLI or empty).
func ClaudeModelArgs(s Settings) []string {
	if s.ClaudeModel == "" || s.ClaudeModel == ClaudeModelCLI {
		return nil
	}
	return []string{"--model", s.ClaudeModel}
}

// Defaults returns the settings for a home directory.
func Defaults(home string, lookPath func(string) (string, error)) Settings {
	code := filepath.Join(home, "Documents", "Code")
	video := filepath.Join(code, "make-video-free")
	voice := filepath.Join(code, "make-voice-free")
	video3d := filepath.Join(code, "make-video-3d")
	claude := FindClaude(home, lookPath)
	return Settings{
		VideoRepo:         video,
		VoiceRepo:         voice,
		VideoPython:       filepath.Join(video, ".venv", "bin", "python"),
		VoiceBin:          filepath.Join(voice, ".venv", "bin", "make-voice-free"),
		ClaudeBin:         claude,
		ClaudeModel:       "haiku",
		AIProvider:        ProviderClaude,
		Workspace:         filepath.Join(home, "ClipPublisher"),
		DefaultVoice:      "narrator_mid",
		CleanupDays:       DefaultCleanupDays,
		MusicVolume:       DefaultMusicVolume,
		MaxNewArtwork:     DefaultMaxNewArtwork,
		ArtworkSelfReview: true,
		Video3DRepo:       video3d,
		Video3DPython:     filepath.Join(video3d, ".venv", "bin", "python"),
	}
}

// FindClaude locates the Claude Code CLI. An app started from Finder has a minimal PATH (no nvm,
// no ~/.local/bin), so the usual install folders are probed too. Falls back to bare "claude".
func FindClaude(home string, lookPath func(string) (string, error)) string {
	if p, err := lookPath("claude"); err == nil && filepath.IsAbs(p) {
		return p
	}
	candidates := []string{
		filepath.Join(home, ".local", "bin", "claude"),
		filepath.Join(home, ".claude", "local", "claude"),
		"/opt/homebrew/bin/claude",
		"/usr/local/bin/claude",
	}
	nvm, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin", "claude"))
	sort.Sort(sort.Reverse(sort.StringSlice(nvm))) // newest node first (lexical is good enough)
	candidates = append(candidates, nvm...)
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return c
		}
	}
	return "claude"
}

// Load overlays the saved non-empty fields on defaults. DefaultMusic may be saved empty on purpose,
// so it is taken from the saved value whenever settings were saved.
func Load(st *store.Store, defaults Settings) (Settings, error) {
	raw, ok, err := st.GetSetting(settingsKey)
	if err != nil || !ok {
		return defaults, err
	}
	var saved Settings
	if err := json.Unmarshal([]byte(raw), &saved); err != nil {
		return defaults, err
	}
	out := defaults
	pick := func(dst *string, v string) {
		if v != "" {
			*dst = v
		}
	}
	pick(&out.VideoRepo, saved.VideoRepo)
	pick(&out.VoiceRepo, saved.VoiceRepo)
	pick(&out.VideoPython, saved.VideoPython)
	pick(&out.VoiceBin, saved.VoiceBin)
	pick(&out.Video3DRepo, saved.Video3DRepo)
	pick(&out.Video3DPython, saved.Video3DPython)
	if saved.ClaudeBin != "claude" { // a bare name cannot be resolved under Finder's PATH
		pick(&out.ClaudeBin, saved.ClaudeBin)
	}
	pick(&out.ClaudeModel, saved.ClaudeModel)
	pick(&out.AIProvider, saved.AIProvider)
	out.AIModel, out.AIBaseURL = saved.AIModel, saved.AIBaseURL
	pick(&out.Workspace, saved.Workspace)
	pick(&out.DefaultVoice, saved.DefaultVoice)
	out.DefaultMusic = saved.DefaultMusic
	if saved.CleanupDays > 0 {
		out.CleanupDays = saved.CleanupDays
	}
	out.CleanupAuto = saved.CleanupAuto
	if saved.MusicVolume > 0 { // 0 means "never saved" here; "no music" is the empty default_music
		out.MusicVolume = saved.MusicVolume
	}
	// Keys added later: absent in an older saved file → keep the default.
	var extra struct {
		MaxNewArtwork     *int  `json:"max_new_artwork"`
		ArtworkSelfReview *bool `json:"artwork_self_review"`
	}
	_ = json.Unmarshal([]byte(raw), &extra)
	if extra.MaxNewArtwork != nil && *extra.MaxNewArtwork >= 0 {
		out.MaxNewArtwork = *extra.MaxNewArtwork
	}
	if extra.ArtworkSelfReview != nil {
		out.ArtworkSelfReview = *extra.ArtworkSelfReview
	}
	return out, nil
}

// Save stores the settings.
func Save(st *store.Store, s Settings) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return st.SetSetting(settingsKey, string(b))
}

func listFiles(dir string, keep func(name string) (string, bool)) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if name, ok := keep(e.Name()); ok {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out, nil
}

// Voices and music come from two folders: the app's own <workspace>/voices and <workspace>/music
// (the sibling repos are read-only, CLAUDE.md rule 1), then make-voice-free/voices and
// make-video-free/music. On a name clash the workspace copy wins. A missing folder lists nothing.

func voiceDirs(s Settings) []string {
	return assetDirs(s.Workspace, "voices", filepath.Join(s.VoiceRepo, "voices"))
}

func musicDirs(s Settings) []string {
	return assetDirs(s.Workspace, "music", filepath.Join(s.VideoRepo, "music"))
}

func assetDirs(workspace, sub, repoDir string) []string {
	if workspace == "" {
		return []string{repoDir}
	}
	return []string{filepath.Join(workspace, sub), repoDir}
}

// listUnion lists every dir (missing ones skipped) and returns the sorted, de-duplicated names.
func listUnion(dirs []string, keep func(name string) (string, bool)) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, d := range dirs {
		names, err := listFiles(d, keep)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

// firstExisting returns dir/file in the first dir that has it, else in the last dir.
func firstExisting(dirs []string, file string) string {
	for _, d := range dirs {
		p := filepath.Join(d, file)
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return filepath.Join(dirs[len(dirs)-1], file)
}

// ListVoices returns the voice profile names (workspace voices + make-voice-free/voices).
func ListVoices(s Settings) ([]string, error) {
	return listUnion(voiceDirs(s), func(n string) (string, bool) {
		return strings.TrimSuffix(n, ".json"), strings.HasSuffix(n, ".json")
	})
}

// VoiceProfilePath is the JSON profile file of a voice name.
func VoiceProfilePath(s Settings, name string) string {
	return firstExisting(voiceDirs(s), name+".json")
}

var musicExt = map[string]bool{".mp3": true, ".wav": true, ".m4a": true, ".flac": true}

// ListMusic returns the music file names (workspace music + make-video-free/music).
func ListMusic(s Settings) ([]string, error) {
	return listUnion(musicDirs(s), func(n string) (string, bool) {
		return n, musicExt[strings.ToLower(filepath.Ext(n))]
	})
}

// MusicPath is the absolute path of a music name ("" means no music).
func MusicPath(s Settings, name string) string {
	if name == "" {
		return ""
	}
	return firstExisting(musicDirs(s), name)
}

var errNoPreview = errors.New("no preview file")

// listed reports whether name is one of the names list returns (guards preview paths).
func listed(list func(Settings) ([]string, error), s Settings, name string) bool {
	names, err := list(s)
	return err == nil && name != "" && slices.Contains(names, name)
}

// VoiceSample is the reference recording of a listed voice profile, for the "Nghe thử" button.
// reference_audio is resolved against the profile's folder, as make-voice-free does. A designed
// voice (instruct only) has no sample.
func VoiceSample(s Settings, name string) (string, error) {
	if !listed(ListVoices, s, name) {
		return "", errNoPreview
	}
	profile := VoiceProfilePath(s, name)
	raw, err := os.ReadFile(profile)
	if err != nil {
		return "", err
	}
	var doc struct {
		ReferenceAudio string `json:"reference_audio"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil || doc.ReferenceAudio == "" {
		return "", errNoPreview
	}
	p := doc.ReferenceAudio
	if !filepath.IsAbs(p) {
		p = filepath.Join(filepath.Dir(profile), p)
	}
	if st, err := os.Stat(p); err != nil || st.IsDir() {
		return "", errNoPreview
	}
	return p, nil
}

// MusicFile is the file of a listed music track, for the "Nghe thử" button.
func MusicFile(s Settings, name string) (string, error) {
	if !listed(ListMusic, s, name) {
		return "", errNoPreview
	}
	return MusicPath(s, name), nil
}
