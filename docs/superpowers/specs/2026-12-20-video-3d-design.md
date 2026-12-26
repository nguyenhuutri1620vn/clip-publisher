# Video 3D — design

> Owner: Tri Nguyen · 2026-12-20 · Status: approved by delegation (the owner asked Claude to
> decide every open question itself and apply its own recommendation; each such call is marked
> **[Claude]** so it can be reviewed later).

## 1. Intent

The owner wants to make history shorts in **3D** while reusing what already works: the
clip-publisher app (library, Claude script writing, render queue, review queue, posting pack) and
make-voice-free (narration). The current 2D lacquer pipeline (make-video-free, script schema 2.x,
"API v2") stays exactly as it is and is not used by 3D videos.

Success: from New video the owner can pick **3D**, paste the same kind of free text, get a
`script.json` written by Claude, preview it, render it with voice and music, and then review and
post it like any other video, without opening a terminal.

## 2. Goals / non-goals / anti-goals

Goals
- G1. A real perspective camera moving through a 3D scene: orbit, dolly, crane, fly-through,
  with foreshortening, horizon, fog and depth sorting (not only 2.5D plane parallax).
- G2. The series look carries over: lacquer palette (black/red lacquer, gold leaf, eggshell),
  gold frame, "SỬ VIỆT" seal, serif titles.
- G3. Reuse: clip-publisher's queue, versions, voice, music, library, review, posting work for 3D
  videos with no change to the database.
- G4. Offline, deterministic, no new heavy tools: Python + numpy + Pillow + ffmpeg (already on the
  machine). Renders in minutes on the M1 Pro.

Non-goals (this phase)
- Character animation, rigged people, lip sync. Figures appear as flat painted cards at most.
- Importing 3D models (glTF/OBJ), Blender, GPU rendering, physically based lighting.
- Converting existing 2D scripts to 3D.

Anti-goals (a failure even if it runs)
- Any change to make-video-free or make-voice-free files (CLAUDE.md rule 1, C2).
- A 2D video whose behaviour changes because 3D was added.
- AI images presented as historical evidence; `[CẦN KIỂM TRA]` / `claim` lost on the way.

## 3. Constraints

- C2/C4 of the PRD: talk to tools only through CLI + files, `exec` without a shell.
- Same limits as 2D where the app relies on them: voice 0.3–14 s per slide, slide ≤ 15 s, slide
  `id` matches `^[a-z0-9][a-z0-9_-]{0,31}$`, narration ≤ 600 characters.
- One render at a time (C6) — the 3D renderer may use several processes inside its one job.

## 4. Approaches considered

| Approach | Trade-off | Verdict |
|---|---|---|
| **A. New sibling renderer `make-video-3d` (Python, numpy/Pillow software 3D), same CLI contract as history-shorts** | No new system tools; deterministic; full control of the lacquer look; integrates by swapping the command the app already runs. Software rendering limits scene complexity (cards + low-poly meshes, no lighting effects beyond flat shading and fog). | **Chosen [Claude]** |
| B. Blender (bpy) headless | Best 3D quality, real meshes and lights. Blender is not installed (≈1 GB), renders are slow without tuning, look must be rebuilt from scratch, and the owner would have to install and maintain it. | Rejected for now; the CLI contract of A lets a Blender backend replace it later. |
| C. Three.js in headless Chromium | GPU-fast, rich ecosystem. Needs npm packages + a headless browser (new dependencies, rule 7), frame capture is fragile and harder to make deterministic. | Rejected |
| D. Extend make-video-free's 2.5D (more planes, more camera) | Smallest change, but it is not 3D and it edits the sibling repo (forbidden). | Rejected |

## 5. Design

### 5.1 Where things live

```
~/Documents/Code/make-video-3d/        NEW sibling repo (owned by this work)
  scene3d/                              package: python -m scene3d …
    cli.py  config.py  validate.py      script loading + validation (errors as "ERROR path: msg")
    camera.py  geometry.py              camera keys/presets, projection, homographies
    world.py                            sky + ground (per-pixel ray casting) + fog
    objects.py  textures.py  meshes.py  object catalog: procedural lacquer cards + low-poly meshes
    chrome.py                           2D overlay: frame, seal, title/subtitle, claim tag
    render.py  audio.py  report.py      frames → ffmpeg segments → concat + audio; report.json
  tools/make_video.py                   one command: validate → narration → voice → manifest → render
  fonts/                                Liberation Serif (copied from make-video-free, OFL)
  docs/contract.md                      the script contract Claude is given (source of truth)
  examples/co_loa_3d/script.json        pilot video
  tests/                                pytest
```

clip-publisher changes are small and keyed on the script's `schema_version`:
- `config.Settings`: `video3d_repo` (default `~/Documents/Code/make-video-3d`), `video3d_python`
  (default `<repo>/.venv/bin/python`).
- `internal/pipeline`: `Engine(scriptPath)` reads `schema_version`; `"3d-…"` → 3D. `ValidateCmd`,
  `PreviewCmd`, `RenderCmd`, `RemixCmd` use the 3D repo, python and module for 3D scripts;
  `Progress.Feed` also recognises `scene3d validate` / `scene3d render`.
- `internal/scriptgen`: `LoadContract3D` / `LoadExamples3D` read `docs/contract.md` and
  `examples/*/script.json` from the 3D repo.
- `service.CreateFromText` gets an `engine` argument ("2d" | "3d"); the 3D path skips the 2D-only
  image/artwork steps.
- NewVideo screen: a 2D / 3D switch. Everything after creation (versions, render, review, posting)
  is unchanged.

No database migration: the engine is a property of the script version, so an old 2D video can
never be rendered by the 3D renderer by mistake.

### 5.2 Script contract `3d-1.0` (full text in make-video-3d `docs/contract.md`)

```json
{
  "schema_version": "3d-1.0",
  "title": "Thành Cổ Loa",
  "sources": ["…"],
  "world": { "sky": "dusk", "ground": "water", "fog": 0.5 },
  "slides": [
    {
      "id": "mo-dau", "title": "…", "subtitle": "…", "narration": "…", "claim": false,
      "duration": 5,
      "world": { "sky": "night" },
      "camera": { "move": "orbit", "target": [0, 1, 0], "distance": 9, "height": 2.5,
                  "from": -25, "to": 25 },
      "objects": [
        { "type": "citadel", "pos": [0, 0, 0], "scale": 1.2 },
        { "type": "mountain", "pos": [-6, 0, -14], "scale": 3 }
      ]
    }
  ]
}
```

- Units: metres, y up, the camera's default looks toward −z. `pos` is the base centre of an object.
- `camera.move` presets: `static`, `orbit`, `dolly_in`, `dolly_out`, `crane_up`, `crane_down`,
  `fly_through`, `pan` — or `keys: [{t, pos, look}]` with `t` in 0–1 of the slide. Ease in/out.
- Catalog **[Claude]** (procedural, palette-only, original art): cards `mountain`, `cloud`, `sun`,
  `moon`, `tree`, `bamboo`, `boat`, `flag`, `bird`; meshes `pillar`, `wall`, `gate`, `citadel`,
  `drum`, `stele`, `house`, `tower`, `box`; and `image` (a PNG next to the script, a framed card;
  `credit` required for photos). Each object: `pos`, `scale`, `rot` (yaw degrees), optional
  `color` from the palette names.
- `sky`: `day`, `dusk`, `night`, `dawn`. `ground`: `water` (gold wave strokes), `earth`, `field`,
  `none`. `fog` 0–1.
- Slide length: with narration = voice length + 0.8 s (min 2.5 s), else `duration` (default 4 s);
  never above 15 s. 0.25 s dip to black at each slide boundary **[Claude]**.

### 5.3 Rendering

Per frame, at 1080×1920, 30 fps **[Claude]**:
1. Sky and ground by per-pixel ray casting at half resolution, upscaled (soft lacquer look);
   ground patterns are analytic in world x/z with distance-based anti-aliasing; fog to the horizon
   colour by distance.
2. Drawables (card quads and mesh faces) are view-transformed, back faces culled, near-plane
   clipped, sorted far→near (painter's algorithm). Mesh faces get flat shading from one fixed
   light. Cards are warped with an analytic plane→screen homography (valid even when a corner is
   behind the camera), masked by the clipped polygon; meshes are drawn 2× supersampled in their
   bounding box.
3. The slide's static chrome (frame, seal, title fade-in, claim tag) is drawn once and composited.

Slides render in parallel processes (one ffmpeg per slide segment), then are concatenated and
muxed with the audio mix (voices at slide starts + 0.3 s, music looped at `--music-volume`, faded
out at the end).

### 5.4 CLI contract (mirrors history-shorts so the app needs no new flow)

| Command | Behaviour |
|---|---|
| `python -m scene3d validate --script S` | `ERROR <path>: <msg>` / `WARN <msg>` lines; exit 3 on errors |
| `python -m scene3d render --script S --out X.mp4 --preview` | `<dir of X>/slides/NN.png`, one middle frame per slide, no voice |
| `python -m scene3d render --script S --out X.mp4 [--audio M] [--music F --music-volume V]` | MP4 + `X.report.json` (`script_sha256`, `total_duration`, `slides[{index,duration,png}]`) |
| `python -m scene3d remix --script S --video X.mp4 --out Y.mp4 [--audio M] [--music F …]` | new audio on an existing picture |
| `python -m scene3d export-narration` / `audio-manifest` | same files as history-shorts (`manifest.json`, `<id>.txt`, `audio_manifest.json`) |
| `tools/make_video.py --script S --work W --out X.mp4 --music F --music-volume V --voice-cmd T` | same flags, same `$ …` progress lines |

### 5.5 Error handling

Validation errors name the JSON path; the app already shows them and feeds them back to Claude
(up to 3 repair rounds). A voice outside 0.3–14 s fails the render with a Vietnamese-readable
message in the log tail. Unknown object types list the catalog.

### 5.6 Testing

make-video-3d: pytest for validation, camera presets, projection/homography maths, a tiny render
(64×114) checksum for determinism, audio timing, CLI output lines. clip-publisher: Go tests for
`Engine`, the 3D command builders and `Progress.Feed` with fake output; no real render in tests.

## 6. Phases

1. **This change**: make-video-3d renderer (validate, preview, render, remix, make_video.py) +
   clip-publisher engine routing, Claude contract for 3D, NewVideo 2D/3D switch, pilot example.
2. Later: more catalog objects, Claude-drawn 3D props (like M14 artwork), animated objects
   (moving boats, flags), optional Blender backend behind the same CLI.

## 7. Left to the builder

Exact procedural drawings of catalog items, texture resolution, worker count, x264 settings,
prompt wording for 3D scripts.
