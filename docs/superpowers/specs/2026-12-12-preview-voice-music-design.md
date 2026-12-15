# Preview voice and background music before choosing

## Why
The owner picks a voice and a background track by name only (New video, Settings defaults) and
only hears them after a render (several minutes). After adding new voices and YouTube Audio
Library tracks, they want to listen before choosing.

## Goals / non-goals
- Goal: a "▶ Nghe thử" button next to the voice and music pickers in New video and Settings.
- Goal: instant playback, no synthesis.
- Non-goal: synthesising a custom sentence on demand (≈30 s per call); can come later.
- Anti-goal: serving arbitrary files from disk through the webview.

## Approaches
1. **Play existing files (chosen).** Voice = the profile's `reference_audio` sample; music = the
   track file. Instant, no new process.
2. Synthesise a fixed sentence with make-voice-free on click. Same sentence for every voice, but
   ≈30 s wait and VoiceStudio load per click. Rejected for now.

## Design
- Media routes, served by the existing `/media/*` AssetServer middleware:
  - `/media/music/<name>` → `config.MusicPath` only if `name` is in `config.ListMusic`.
  - `/media/voice/<name>` → the profile's `reference_audio` (relative to the profile's folder,
    as make-voice-free resolves it) only if `name` is in `config.ListVoices`.
  - Anything else → 404. Names are matched against the listing, so no path traversal.
- Frontend: one shared `<audio>`; a `PreviewButton` toggles ▶/■. Starting one preview stops any
  other; changing the selection or leaving the screen stops it. A voice without a sample
  (instruct-only profile) or a missing file shows "Giọng này chưa có mẫu nghe thử" /
  "Không phát được file này".
- No change to the sibling repos (read only).

## Left to the builder
Button styling within the existing `field-row` / `group-row` layout.
