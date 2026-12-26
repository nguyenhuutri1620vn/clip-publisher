# Storage cleanup — design

Date: 2026-12-11 · Size: small change (short design)

## Why

`~/ClipPublisher/videos` holds 3.7 GB for 57 videos. Almost all of it is regenerable output:
old and current mp4 renders (~2.0 GB), `renders/slides` (~690 MB), `renders/preview.v*`
(~600 MB) and `voice/*.wav` (~450 MB). Scripts, notes and chat are a few MB. The channel owner
wants that space back without losing the work that matters (scripts and their history).

## Goals

- Free the heavy, regenerable files of videos nobody touched for N days (default 10).
- A manual "Dọn dẹp" action in Settings with a preview (video count + GB) and a confirmation.
- An optional "Tự dọn khi mở app" switch, **off by default**, using the same N.
- A cleaned video stays in the Library with a clear label and can be rendered again.

## Non-goals / anti-goals

- Never remove scripts (`script.v*.json`), notes, `chat.jsonl`, `input.md`, report/log files,
  the video's DB rows or version history.
- Never touch the sibling repos — in particular `make-video-free/final/` (published copies) and
  `output/` (CLAUDE.md rule 1).
- Never clean a video whose job is running or queued, or one in a busy status
  (rendering / generating script).
- A failure on one file must not stop the rest; report it, don't crash.

## What gets removed (per eligible video folder)

- `renders/*.mp4` — every render, including the latest
- `renders/preview.v*/` and `renders/slides/`
- `voice/*.wav` (keep `voice/*.txt` and `audio_manifest.json`)

**Permanent delete, not Trash** — moving to the Trash frees nothing until the Trash is emptied,
which defeats the purpose. Everything removed is regenerable by rendering again. The manual
action always shows a confirmation with the exact count and size first; the auto mode is opt-in.

## Eligibility

`videos.updated_at` older than N days, not busy, not queued, not already cleaned (or has new heavy
files since its last cleanup — e.g. it was re-rendered and then left alone again).

## Approaches considered

- **A. Manual button only** — simplest, owner always in control, but easy to forget.
- **B. Auto on app start only** — zero effort, but deletes without asking.
- **C. Both (chosen)** — button with preview + opt-in auto switch, off by default. The owner
  picked C.

## Decided shape

- New service methods: `CleanupPreview(days) → {videos, bytes}` and `Cleanup(days) → {videos,
  bytes, errors}`; one shared function walks eligible folders so preview and real run agree.
- Settings: `cleanup_days` (default 10), `cleanup_auto` (default false). When auto is on, run
  once at startup (after crash recovery, before the queue starts) and send a macOS notification
  "Đã dọn X GB" when anything was freed.
- DB: migration v3 adds `videos.cleaned_at TEXT NOT NULL DEFAULT ''`. Cleanup sets it **without**
  bumping `updated_at` (so the Library order doesn't change); a new successful render clears it.
- UI: Settings section "Dọn dẹp dung lượng" (days input, "Xem trước", "Dọn ngay" with confirm,
  auto switch). Library card and VideoView show "Đã dọn dung lượng · bấm Render để tạo lại"
  when `cleaned_at` is set; the player shows that message instead of a broken video.
- Thumbnails (`~/ClipPublisher/thumbs`, ~1 MB) are kept.
- User-facing text in Vietnamese; code/identifiers in English. No new dependencies.

## Left to the builder

- Exact file walk and size accounting; tests with a temp workspace (fake folders, old/new
  `updated_at`, busy and queued videos, a re-rendered video).
- Precise placement/styling of the Settings section, following existing Settings components.
