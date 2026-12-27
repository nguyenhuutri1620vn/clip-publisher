package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"clip-publisher/internal/store"
)

func lookOK(string) (string, error)   { return "/opt/n/bin/claude", nil }
func lookFail(string) (string, error) { return "", errors.New("nope") }

func TestDefaults(t *testing.T) {
	got := Defaults("/Users/x", lookOK)
	want := Settings{
		VideoRepo:         "/Users/x/Documents/Code/make-video-free",
		VoiceRepo:         "/Users/x/Documents/Code/make-voice-free",
		VideoPython:       "/Users/x/Documents/Code/make-video-free/.venv/bin/python",
		VoiceBin:          "/Users/x/Documents/Code/make-voice-free/.venv/bin/make-voice-free",
		ClaudeBin:         "/opt/n/bin/claude",
		ClaudeModel:       "haiku",
		AIProvider:        ProviderClaude,
		Workspace:         "/Users/x/ClipPublisher",
		DefaultVoice:      "narrator_mid",
		DefaultMusic:      "",
		CleanupDays:       10,
		MusicVolume:       DefaultMusicVolume,
		MaxNewArtwork:     8,
		ArtworkSelfReview: true,
		Video3DRepo:       "/Users/x/Documents/Code/make-video-3d",
		Video3DPython:     "/Users/x/Documents/Code/make-video-3d/.venv/bin/python",
	}
	if got != want {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if Defaults("/h", lookFail).ClaudeBin != "claude" {
		t.Fatal("fallback claude")
	}
}

func TestLoadOverlay(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	def := Defaults("/Users/x", lookOK)
	got, err := Load(st, def)
	if err != nil || got != def {
		t.Fatalf("empty load: %+v %v", got, err)
	}
	st.SetSetting("settings", `{"default_voice":"narrator_deep"}`)
	got, _ = Load(st, def)
	if got.DefaultVoice != "narrator_deep" || got.VideoRepo != def.VideoRepo {
		t.Fatalf("overlay: %+v", got)
	}
	got.DefaultMusic = "a.mp3"
	if err := Save(st, got); err != nil {
		t.Fatal(err)
	}
	again, _ := Load(st, def)
	if again != got {
		t.Fatalf("round trip %+v", again)
	}
}

func TestClaudeModelArgs(t *testing.T) {
	if got := ClaudeModelArgs(Settings{ClaudeModel: "haiku"}); len(got) != 2 || got[0] != "--model" || got[1] != "haiku" {
		t.Fatalf("haiku: %v", got)
	}
	for _, m := range []string{"", ClaudeModelCLI} {
		if got := ClaudeModelArgs(Settings{ClaudeModel: m}); len(got) != 0 {
			t.Fatalf("%q: %v", m, got)
		}
	}
}

func TestListVoicesMusic(t *testing.T) {
	root := t.TempDir()
	s := Settings{VoiceRepo: filepath.Join(root, "voice"), VideoRepo: filepath.Join(root, "video")}
	os.MkdirAll(filepath.Join(s.VoiceRepo, "voices"), 0o755)
	os.MkdirAll(filepath.Join(s.VideoRepo, "music"), 0o755)
	for _, f := range []string{"b.json", "a.json", "x.wav"} {
		os.WriteFile(filepath.Join(s.VoiceRepo, "voices", f), nil, 0o644)
	}
	for _, f := range []string{"m.mp3", "n.txt", "k.flac"} {
		os.WriteFile(filepath.Join(s.VideoRepo, "music", f), nil, 0o644)
	}
	v, err := ListVoices(s)
	if err != nil || !reflect.DeepEqual(v, []string{"a", "b"}) {
		t.Fatalf("voices %v %v", v, err)
	}
	m, err := ListMusic(s)
	if err != nil || !reflect.DeepEqual(m, []string{"k.flac", "m.mp3"}) {
		t.Fatalf("music %v %v", m, err)
	}
	if VoiceProfilePath(s, "a") != filepath.Join(s.VoiceRepo, "voices", "a.json") {
		t.Fatal("profile path")
	}
	if MusicPath(s, "") != "" || MusicPath(s, "m.mp3") != filepath.Join(s.VideoRepo, "music", "m.mp3") {
		t.Fatal("music path")
	}
}

// Review #4: Finder's PATH has no nvm/~/.local, so Defaults must probe the usual install dirs.
func TestFindClaudeProbesUserDirs(t *testing.T) {
	home := t.TempDir()
	bin := filepath.Join(home, ".nvm", "versions", "node", "v23.10.0", "bin")
	os.MkdirAll(bin, 0o755)
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"), 0o755)
	if got := FindClaude(home, lookFail); got != filepath.Join(bin, "claude") {
		t.Fatalf("nvm: %q", got)
	}
	local := filepath.Join(home, ".local", "bin")
	os.MkdirAll(local, 0o755)
	os.WriteFile(filepath.Join(local, "claude"), []byte("#!/bin/sh\n"), 0o755)
	if got := FindClaude(home, lookFail); got != filepath.Join(local, "claude") {
		t.Fatalf("local: %q", got)
	}
	if got := FindClaude(home, lookOK); got != "/opt/n/bin/claude" {
		t.Fatalf("lookPath first: %q", got)
	}
	if Defaults(home, lookFail).ClaudeBin != filepath.Join(local, "claude") {
		t.Fatal("Defaults does not use FindClaude")
	}
}

// App-owned voices and music live in <workspace>/voices and <workspace>/music (the sibling repos
// are read-only). Both folders are listed; on a name clash the workspace copy wins.
func TestWorkspaceVoicesMusic(t *testing.T) {
	root := t.TempDir()
	s := Settings{
		VoiceRepo: filepath.Join(root, "voice"),
		VideoRepo: filepath.Join(root, "video"),
		Workspace: filepath.Join(root, "ws"),
	}
	for _, d := range []string{
		filepath.Join(s.VoiceRepo, "voices"), filepath.Join(s.VideoRepo, "music"),
		filepath.Join(s.Workspace, "voices"), filepath.Join(s.Workspace, "music"),
	} {
		os.MkdirAll(d, 0o755)
	}
	write := func(dir string, names ...string) {
		for _, n := range names {
			os.WriteFile(filepath.Join(dir, n), nil, 0o644)
		}
	}
	write(filepath.Join(s.VoiceRepo, "voices"), "narrator_mid.json", "shared.json")
	write(filepath.Join(s.Workspace, "voices"), "nu_tram.json", "shared.json", "nu_tram.wav", "README.txt")
	write(filepath.Join(s.VideoRepo, "music"), "old.mp3", "same.mp3")
	write(filepath.Join(s.Workspace, "music"), "new.mp3", "same.mp3", "SOURCES.txt")

	v, err := ListVoices(s)
	if err != nil || !reflect.DeepEqual(v, []string{"narrator_mid", "nu_tram", "shared"}) {
		t.Fatalf("voices %v %v", v, err)
	}
	m, err := ListMusic(s)
	if err != nil || !reflect.DeepEqual(m, []string{"new.mp3", "old.mp3", "same.mp3"}) {
		t.Fatalf("music %v %v", m, err)
	}
	if got := VoiceProfilePath(s, "nu_tram"); got != filepath.Join(s.Workspace, "voices", "nu_tram.json") {
		t.Fatalf("workspace voice path %s", got)
	}
	if got := VoiceProfilePath(s, "shared"); got != filepath.Join(s.Workspace, "voices", "shared.json") {
		t.Fatalf("clash should prefer workspace: %s", got)
	}
	if got := VoiceProfilePath(s, "narrator_mid"); got != filepath.Join(s.VoiceRepo, "voices", "narrator_mid.json") {
		t.Fatalf("repo voice path %s", got)
	}
	if got := MusicPath(s, "new.mp3"); got != filepath.Join(s.Workspace, "music", "new.mp3") {
		t.Fatalf("workspace music path %s", got)
	}
	if got := MusicPath(s, "old.mp3"); got != filepath.Join(s.VideoRepo, "music", "old.mp3") {
		t.Fatalf("repo music path %s", got)
	}
}

// A workspace without voices/ or music/ folders still lists the repo ones.
func TestWorkspaceFoldersOptional(t *testing.T) {
	root := t.TempDir()
	s := Settings{VoiceRepo: filepath.Join(root, "voice"), Workspace: filepath.Join(root, "ws")}
	os.MkdirAll(filepath.Join(s.VoiceRepo, "voices"), 0o755)
	os.WriteFile(filepath.Join(s.VoiceRepo, "voices", "a.json"), nil, 0o644)
	v, err := ListVoices(s)
	if err != nil || !reflect.DeepEqual(v, []string{"a"}) {
		t.Fatalf("voices %v %v", v, err)
	}
}

func TestCleanupSettings(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	def := Defaults("/Users/x", lookOK)
	if def.CleanupDays != 10 || def.CleanupAuto {
		t.Fatalf("defaults: %d %v", def.CleanupDays, def.CleanupAuto)
	}
	st.SetSetting("settings", `{"cleanup_days":0}`)
	if got, _ := Load(st, def); got.CleanupDays != 10 {
		t.Fatalf("zero days kept: %d", got.CleanupDays)
	}
	st.SetSetting("settings", `{"cleanup_days":3,"cleanup_auto":true}`)
	if got, _ := Load(st, def); got.CleanupDays != 3 || !got.CleanupAuto {
		t.Fatalf("saved: %d %v", got.CleanupDays, got.CleanupAuto)
	}
}

func previewSettings(t *testing.T) Settings {
	root := t.TempDir()
	s := Settings{VoiceRepo: filepath.Join(root, "voice"), VideoRepo: filepath.Join(root, "video"), Workspace: filepath.Join(root, "ws")}
	for _, d := range []string{filepath.Join(s.Workspace, "voices"), filepath.Join(s.VideoRepo, "music")} {
		os.MkdirAll(d, 0o755)
	}
	vd := filepath.Join(s.Workspace, "voices")
	os.WriteFile(filepath.Join(vd, "a.json"), []byte(`{"engine":"voicestudio","reference_audio":"a.wav","consent":true}`), 0o644)
	os.WriteFile(filepath.Join(vd, "a.wav"), []byte("RIFF"), 0o644)
	os.WriteFile(filepath.Join(vd, "design.json"), []byte(`{"engine":"voicestudio","instruct":"male"}`), 0o644)
	os.WriteFile(filepath.Join(vd, "gone.json"), []byte(`{"engine":"voicestudio","reference_audio":"missing.wav","consent":true}`), 0o644)
	os.WriteFile(filepath.Join(s.VideoRepo, "music", "Sáo trúc.mp3"), []byte("ID3"), 0o644)
	return s
}

func TestVoiceSample(t *testing.T) {
	s := previewSettings(t)
	got, err := VoiceSample(s, "a")
	if err != nil || got != filepath.Join(s.Workspace, "voices", "a.wav") {
		t.Fatalf("got %q %v", got, err)
	}
}

func TestVoiceSampleInstructOnly(t *testing.T) {
	s := previewSettings(t)
	for _, n := range []string{"design", "gone"} {
		if p, err := VoiceSample(s, n); err == nil {
			t.Fatalf("%s: want error, got %q", n, p)
		}
	}
}

func TestMusicFile(t *testing.T) {
	s := previewSettings(t)
	got, err := MusicFile(s, "Sáo trúc.mp3")
	if err != nil || got != filepath.Join(s.VideoRepo, "music", "Sáo trúc.mp3") {
		t.Fatalf("got %q %v", got, err)
	}
}

func TestPreviewRejectsUnlisted(t *testing.T) {
	s := previewSettings(t)
	for _, n := range []string{"../voices/a", "voices/a", "nope", ""} {
		if p, err := VoiceSample(s, n); err == nil {
			t.Fatalf("voice %q: want error, got %q", n, p)
		}
	}
	for _, n := range []string{"../music/Sáo trúc.mp3", "music/Sáo trúc.mp3", "nope.mp3", ""} {
		if p, err := MusicFile(s, n); err == nil {
			t.Fatalf("music %q: want error, got %q", n, p)
		}
	}
}

func TestSettingsArtworkDefaults(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	def := Defaults("/Users/x", lookOK)
	if def.MaxNewArtwork != 8 || !def.ArtworkSelfReview {
		t.Fatalf("fresh %+v", def)
	}
	st.SetSetting("settings", `{"default_voice":"narrator_deep"}`) // saved before the keys existed
	got, _ := Load(st, def)
	if got.MaxNewArtwork != 8 || !got.ArtworkSelfReview {
		t.Fatalf("no keys %+v", got)
	}
	got.MaxNewArtwork, got.ArtworkSelfReview = 3, false
	if err := Save(st, got); err != nil {
		t.Fatal(err)
	}
	again, _ := Load(st, def)
	if again.MaxNewArtwork != 3 || again.ArtworkSelfReview {
		t.Fatalf("round trip %+v", again)
	}
	st.SetSetting("settings", `{"max_new_artwork":0}`)
	if z, _ := Load(st, def); z.MaxNewArtwork != 0 {
		t.Fatalf("zero means draw nothing: %+v", z)
	}
	st.SetSetting("settings", `{"max_new_artwork":-2}`)
	if n, _ := Load(st, def); n.MaxNewArtwork != 8 {
		t.Fatalf("negative → default: %+v", n)
	}
}

func TestAIProviderSettings(t *testing.T) {
	for _, c := range []struct {
		s     Settings
		model string
	}{
		{Settings{AIProvider: ProviderGemini}, "gemini-helium"},
		{Settings{AIProvider: ProviderGemini, AIModel: "x"}, "x"},
		{Settings{AIProvider: ProviderOpenAI}, ""},
	} {
		if got := c.s.AIModelOrDefault(); got != c.model {
			t.Errorf("%+v: %q", c.s, got)
		}
	}
	if !(Settings{}).UsesClaude() || (Settings{AIProvider: ProviderOllama}).UsesClaude() {
		t.Error("UsesClaude")
	}
	if got := (Settings{}).OllamaURL(); got != "http://127.0.0.1:11434" {
		t.Error(got)
	}
}

// Settings saved before providers existed keep using Claude; a chosen provider survives a restart.
func TestAIProviderIsLoaded(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	d := Defaults("/h", lookFail)
	if err := st.SetSetting(settingsKey, `{"claude_model":"sonnet"}`); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(st, d); err != nil || s.AIProvider != ProviderClaude || s.ClaudeModel != "sonnet" {
		t.Fatalf("%+v %v", s, err)
	}
	d.AIProvider, d.AIModel, d.AIBaseURL = ProviderOpenAI, "m", "https://ai.example/v1"
	if err := Save(st, d); err != nil {
		t.Fatal(err)
	}
	if s, err := Load(st, Defaults("/h", lookFail)); err != nil || s.AIProvider != ProviderOpenAI || s.AIModel != "m" || s.AIBaseURL != "https://ai.example/v1" {
		t.Fatalf("%+v %v", s, err)
	}
}
