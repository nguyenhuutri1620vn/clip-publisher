# Plan A — make-video-free M13: image layer, living images, connected slides

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a `script.json` (schema `"2.5"`) put a local image file (an AI illustration or a real photo) in a slide's scene, move its depth planes on living slides, and connect slides with continued camera motion, two new transitions and new ambient particles.

**Architecture:** One new layer type `image` is parsed, resolved against the script folder, and expanded at parse time into one or three internal `ImagePlaneLayer`s with fixed planes. All existing machinery (still compose, living planes, matte, effective depths) then handles them unchanged. Captions are drawn by the chrome so they never move. The new motions and transitions are resolved per slide in `video.py`/`living/motion.py`/`ffmpeg.py`; anything a 2.0–2.4 script can express produces byte-identical commands.

**Tech Stack:** Python ≥ 3.10, pycairo, numpy, scipy, Pillow, FFmpeg 8.1 (xfade `zoomin` present). No new dependencies.

**Spec:** `clip-publisher/docs/superpowers/specs/2026-11-25-scene-images-living-design.md` §5.2 and §6 step 1 (repo: `~/Documents/Code/clip-publisher`, commit b9fc55f). Also read `make-video-free/CLAUDE.md` and `docs/raw_requirement.md` Appendix A.2–A.7.

**Where to work:** a new worktree of `~/Documents/Code/make-video-free` cut from `develop` (HEAD f1b0885 at planning time), branch `claude/m13-image-layer`. Commit on that branch, never push. Never touch the main checkout, `final/` or `output/`.

## Global Constraints

- Every new field and the `image` layer need `schema_version` `"2.5"` (new constant `IMAGE_SCHEMA_VERSION = "2.5"`, `IMAGE_LEVEL = 5`). Scripts 2.0–2.4 produce the same FFmpeg commands and snapshots as before (existing `tests/test_ffmpeg_commands.py`, snapshot tests stay green with no `--update-snapshots`).
- `history_shorts/` still imports no network module and no ML library (`tests/test_guards.py` stays green). The renderer only reads image files.
- No hardcoded style values in drawing code (C-07): label text, caption font size and colour, frame widths and feather width come from a new optional theme block `image` with the defaults below.
- Quality gates for every task: `ruff check . && ruff format --check . && mypy --strict history_shorts && pytest -q`.
- Error and warning messages are English (this repo's convention); clip-publisher translates nothing from them.

Theme block `image` (all optional), defaults:

```json
"image": {
  "label": "Ảnh minh hoạ",
  "caption_size": 22,
  "caption_color": "gold_lt",
  "caption_alpha": 0.85,
  "frame_margin": 60,
  "frame_width": 6,
  "frame_gap": 8,
  "frame_color": "gold",
  "feather_px": 28
}
```

## Builder calls made in this plan (deviations from the spec, report them to the owner)

1. **Photos get the theme's fine grain** like everything else. The spec said "no grain for `photo`". Grain is ≤ 2.5 % per-pixel brightness, so it does not change the photo's content, and exempting it would need a per-pixel mask in both the still and the living finish paths.
2. **`planes` is allowed only with `fit: fill`.** In `frame` mode the photo sits inside a gold frame, and moving planes would slide the photo out of its frame. A framed photo moves as one plane with the camera, plus particles. clip-publisher will therefore send real photos as `frame` without planes, or as `fill` with planes.
3. **`continue` and `push_in` need `living: true`.** This keeps the still clip path untouched.
4. **No committed example with images.** C-06 forbids bundled third-party images. Tests build synthetic images in `tmp_path`. The end-to-end example is produced by clip-publisher (plan C).

## Review Focus

1. **An image path with spaces, Vietnamese characters, or `../`.** It resolves against the script's folder. A missing file is an error that names the resolved path. → Task 1 test `test_image_file_resolves_relative_and_unicode`.
2. **A large photo (6000×4000) or a tiny one (300×200).** The large one renders without excess memory, because it is downscaled once on load. The tiny one gives a warning, not a crash. → Task 2 test `test_large_image_downscaled_once`, Task 1 test `test_small_image_warns`.
3. **A grayscale, palette or CMYK JPEG, or an RGBA PNG with transparency.** All of them load and convert to RGB or RGBA. → Task 2 test `test_image_modes_load`.
4. **`motion: "continue"` on slide 1, or after a `none` motion.** Both are validation errors with a clear message, not a render-time crash. → Task 5 test `test_continue_needs_moving_previous`.
5. **A living slide whose `fill` image has planes, under `zoom_out` and the maximum shake.** No pixel outside the plane is exposed at the visual region edges. → Task 4 test `test_image_planes_cover_region_under_motion`.

---

### Task 1: `image` layer contract, resolution and plane expansion

**Files:**
- Modify: `history_shorts/script_config.py` (version constants, `_check_version_keys`, slide post-pass)
- Modify: `history_shorts/scene_config.py` (dataclasses, `LAYER_TYPES`, `_LAYER_PARSERS`, `Layer` union)
- Create: `history_shorts/image_config.py` (resolution and expansion, keeps the two big files from growing)
- Test: `tests/test_image_config.py`

**Interfaces:**
- Produces:
  - `ImageLayer(file: str, kind: Literal["photo","illustration"], fit: Literal["fill","frame"], focus: tuple[float,float], planes: Mapping[Depth,str] | None, credit: str)`. This is the raw parsed form and never reaches drawing.
  - `ImagePlaneLayer(file: Path, kind, fit, focus, depth: Depth, first: bool, caption: str)` is the internal form.
    - `first` is true for the plane that draws the frame (in `frame` mode).
    - `caption` is the text the chrome prints: the credit for a photo, `theme.image.label` for an illustration. It is resolved in Task 3. Task 1 stores the credit, or `""` for an illustration.
  - `resolve_images(ctx: Ctx, slide_obj: Mapping[str, Any], scene: LayerScene, base: Path) -> LayerScene` lives in `image_config.py`. It returns a new `LayerScene` whose `ImageLayer`s are replaced by `ImagePlaneLayer`s, with `depths` extended in step.
  - `slide_images(slide: Slide) -> tuple[ImagePlaneLayer, ...]` returns the image plane layers of a slide (empty if none).

- [ ] **Step 1: Write the failing tests** in `tests/test_image_config.py`. Use a helper that writes RGB PNGs with Pillow into `tmp_path` and a minimal 2.5 script dict.
  - `test_image_requires_schema_25`: the layer `{"type":"image","file":"a.png","kind":"illustration"}` under `"2.4"` → error at `slides[0].scene.layers[0].type` containing `requires schema_version "2.5"`.
  - `test_image_without_planes_expands_to_one_mid_plane`: the parsed slide's scene has 1 layer, `isinstance(.., ImagePlaneLayer)`, `.depth == "mid"`, `.file == (tmp_path/"a.png").resolve()`, and `scene.depths == ("mid",)`.
  - `test_image_with_planes_expands_far_mid_near`: `planes` = 3 files of the same size → 3 layers with depths `("far","mid","near")`, each `file` pointing at its plane file, and `first` true only on the far one.
  - `test_image_file_resolves_relative_and_unicode`: `file: "../ảnh dữ liệu/trống đồng.png"` resolves; a missing file → error message containing the resolved absolute path.
  - `test_planes_size_mismatch_is_error`: a `near` plane 10 px narrower → error at `...planes.near`.
  - `test_planes_require_fill`: `fit: "frame"` with `planes` → error `planes need fit "fill"`.
  - `test_photo_requires_credit`: `kind: "photo"` without `credit` → error at `...credit`. A credit over 80 chars → error.
  - `test_illustration_with_claim_is_error`: a slide with `claim: true` and an illustration image → error at `slides[0].claim` with the message `an AI illustration cannot carry a claim`.
  - `test_small_image_warns`: a 300×200 image → warning `short side 200 px < 768 px` and no error.
  - `test_defaults`: illustration → `fit == "fill"`; photo → `fit == "frame"`; `focus == (0.5, 0.5)`. A focus outside 0–1 → error.
  - `test_overlay_layers_keep_explicit_plane`: `[image(planes), {"type":"birds", "plane":"near", ...}]` → `depths == ("far","mid","near","near")` and `depth_warnings(script) == []`.

- [ ] **Step 2: Run** `pytest tests/test_image_config.py -q`. Expected: all FAIL (unknown layer type `image`).

- [ ] **Step 3: Implement.**
  - In `script_config.py`, add `IMAGE_SCHEMA_VERSION = "2.5"` and `IMAGE_LEVEL = 5`, and append it to `SUPPORTED_SCHEMA_VERSIONS`.
  - Add `V25_LAYER_TYPES = ("image",)` and `_check_v25_keys`, modelled on `_check_v23_keys` (it also gates the new motions, transitions and particle values from Tasks 5–7, so define it to read those tuples from module constants).
  - In `_parse_slide`, after `parse_scene`, if the scene is a `LayerScene`, call `resolve_images(ctx.at("scene"), obj, scene, base)`, then check `claim` against `slide_images`.
  - The parser `_parse_image` in `scene_config.py` validates only the shape: field types, `kind` and `fit` enums, `focus` range, `planes` keys ⊆ `DEPTH_NAMES` and must be exactly the three keys, `credit` ≤ 80. Files are opened in `resolve_images` with `PIL.Image.open(...).size` (header only, no decode).

- [ ] **Step 4: Run** `pytest tests/test_image_config.py tests/test_config_script.py -q`. Expected: PASS.

- [ ] **Step 5: Commit** `feat(image): image layer contract for schema 2.5 (M13)`.

### Task 2: Draw image planes (still slides)

**Files:**
- Create: `history_shorts/scene/image.py` (drawer + `DRAWERS`)
- Create: `history_shorts/image_load.py` (load and cache)
- Modify: `history_shorts/scene/__init__.py` (merge `image.DRAWERS`), `history_shorts/living/depth.py` (`DEFAULT_DEPTH[ImagePlaneLayer] = "mid"`; the layer's own `depth` is already in `scene.depths`), `history_shorts/config.py` (`ImageSpec` theme block + `_parse_image_spec`)
- Test: `tests/test_image_layer.py`

**Interfaces:**
- Consumes: `ImagePlaneLayer`, `REGIONS["visual"] = Box(0, 290, 1080, 1150)` (x0, y0, x1, y1).
- Produces:
  - `load_image(path: Path, max_side: int = 2400) -> FloatRGBA` returns premultiplied float32 RGBA. It is `functools.lru_cache(maxsize=16)` keyed on `(path, mtime_ns, max_side)`.
  - `image_box(layer: ImagePlaneLayer, spec: ImageSpec) -> Box` is the drawn photo or illustration box.
  - `Theme.image: ImageSpec`.

- [ ] **Step 1: Write failing tests:**
  - `test_fill_covers_visual_region`: an illustration of a solid colour (200, 40, 40) → in the still render (`render --preview` path via `compose.render_slide`), the pixel at (540, 720) is within ΔRGB 12 of that colour (grain/sheen/tone tolerance). Pixel (540, 200), in the header, is not.
  - `test_fill_focus_moves_crop`: an image left half red, right half blue, wider than the region. With `focus [0,0.5]` the centre is red, with `[1,0.5]` it is blue.
  - `test_fill_feathers_top_and_bottom`: the alpha at y=290 is < 0.2, at y=290+`feather_px` it is ≥ 0.99.
  - `test_frame_contains_photo_inside_gold_frame`: with `fit frame`, the photo box lies inside the visual region inset by `frame_margin`, its aspect ratio is kept (±1 px), and a pixel on the frame line has the palette `gold` colour within ΔRGB 30.
  - `test_planes_composite_equals_flat`: three planes whose union is the original (near alpha 1 on the bottom third, mid on the middle third, far full) → still render equals the render of the single flat file within ΔRGB 2.
  - `test_image_modes_load`: L, P, CMYK JPEG, RGBA PNG → `load_image` returns shape (h, w, 4) float32 in 0–1.
  - `test_large_image_downscaled_once`: a 6000×4000 image → returned long side == 2400. Calling twice returns the same object (cache hit).

- [ ] **Step 2: Run** `pytest tests/test_image_layer.py -q`. Expected: FAIL.

- [ ] **Step 3: Implement.**
  - **Drawer** `draw_image(img: FloatImage, layer: ImagePlaneLayer, ctx: DrawContext, index: int) -> FloatImage`. It composites premultiplied RGBA over `img`.
  - **`fill`:** scale to cover the visual box (Pillow `LANCZOS` on the 8-bit source, before float conversion). Crop centred on `focus`, clamped inside the image. Multiply alpha by a vertical feather ramp of `feather_px` at the top and bottom edges.
  - **`frame`:** scale to contain within the visual box inset by `frame_margin`, centred. When `layer.first`, draw a double gold line around the box with Cairo (outer `frame_width`, inner 1/3 of it, `frame_gap` apart, colour `frame_color`).
  - No randomness, so `index` is unused except for the signature.

- [ ] **Step 4: Run** the task's tests plus `pytest tests/test_compose.py tests/test_compose_snapshot.py -q`. Expected: PASS, snapshots unchanged.

- [ ] **Step 5: Commit** `feat(image): draw image planes in fill and frame modes`.

### Task 3: Caption and illustration label in the chrome

**Files:**
- Modify: `history_shorts/chrome.py` (new `draw_image_caption`), `history_shorts/compose.py` (chrome step calls it), `history_shorts/living/planes.py` (`_chrome_plane` calls it)
- Test: `tests/test_image_caption.py`

**Interfaces:**
- Produces: `caption_text(slide: Slide, theme: Theme) -> str`. It returns `""` when the slide has no image, else the first image plane layer's credit (photo) or `theme.image.label` (illustration). An illustration with a credit gives `label + " · " + credit`.
- Produces: `draw_image_caption(im: Image.Image, text: str, box: Box, theme: Theme) -> None`. It prints italic subtitle-font text at `caption_size`, colour `caption_color` at `caption_alpha`, right-aligned, 12 px inside the bottom-right corner of `box`. For `frame`, `box` is the photo box; for `fill`, it is the visual region.

- [ ] **Step 1: Write failing tests:**
  - `test_illustration_always_labelled`: rendering a slide with an illustration → the caption region (bottom-right 400×60 of the visual region) differs from the same slide rendered with the caption text forced to `""` (monkeypatch `caption_text`). The label comes from `theme.image.label`.
  - `test_photo_caption_is_credit`: `caption_text` returns the credit string exactly.
  - `test_caption_static_on_living`: in a living build, the caption pixels are in the chrome plane (`build_stack(...).top.chrome` alpha > 0 there) and not in any scene plane.
  - `test_no_image_no_caption`: a 2.4 script's chrome plane is byte-identical to before (compare against a render with the function patched out).

- [ ] **Step 2: Run** `pytest tests/test_image_caption.py -q`. Expected: FAIL.
- [ ] **Step 3: Implement** as specified. Call `draw_image_caption` only when `caption_text` is non-empty, so older slides are untouched.
- [ ] **Step 4: Run** the task tests plus `pytest tests/test_chrome.py tests/test_living_planes.py -q`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(image): caption and AI-illustration label in the chrome`.

### Task 4: Image planes on living slides

**Files:**
- Modify: `history_shorts/living/planes.py` (only if a test fails: image plane layers must group per depth like other still layers)
- Test: `tests/test_living_image.py`

**Interfaces:**
- Consumes: `ImagePlaneLayer` with depths from Task 1, the drawer from Task 2, and the existing `build_stack`, `recompose`, `plane_groups` and `group_graph`.

- [ ] **Step 1: Write failing tests** (follow `tests/test_living_planes.py` and `tests/test_e2e_living.py` patterns; the e2e test is marked as they mark theirs):
  - `test_image_planes_one_scene_plane_per_depth`: a living slide with an image that has 3 planes → `build_stack` has `ScenePlane`s with depths far (opaque, including the ground), mid, and near, each with the image's layer index.
  - `test_first_frame_matches_preview`: `recompose(stack)` vs the still preview → mean ΔE ≤ 2 over the visual region (AC-28 style).
  - `test_near_moves_more_than_far`: a 2 s render with `motion: pan_right` → the mean horizontal optical shift (phase correlation via numpy FFT on luminance) of a near-only region is larger than that of a far-only region.
  - `test_image_planes_cover_region_under_motion`: `zoom_out` + a `gong` cue with `shake: true` → no frame has a pixel in the visual region equal to the padding colour of an empty plane (check alpha coverage of the composited planes == 1 inside the region).

- [ ] **Step 2: Run** the tests. Expected: the coverage and grouping tests pass or fail depending on the existing code; fix only what fails.
- [ ] **Step 3: Implement** the minimal fix in `planes.py` if needed. Do not change behaviour for non-image layers.
- [ ] **Step 4: Run** `pytest tests/test_living_image.py tests/test_living_planes.py tests/test_e2e_living.py -q`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(image): living slides move image depth planes`.

### Task 5: Motions `continue` and `push_in`

**Files:**
- Modify: `history_shorts/script_config.py` (`MOTION_NAMES` gains them at level 5; validation), `history_shorts/living/motion.py` (`camera`, `eased` variants), `history_shorts/ffmpeg.py` (`MOTIONS`, `living_clip_cmd`/`_living_graph` take an easing), `history_shorts/video.py` (resolve per slide)
- Test: `tests/test_motion_continue.py`

**Interfaces:**
- Produces:
  - `resolve_motions(slides: Sequence[Slide]) -> list[tuple[str, Easing]]` in `living/motion.py`, with `Easing = Literal["both", "in", "out", "none"]`.
    - `continue` resolves to the previous slide's resolved motion, with easing `out` (or `none` when the next slide also continues).
    - A slide followed by a `continue` slide gets easing `in` (or `none` if it is itself `continue`).
    - `push_in` is `zoom_in` with `dzoom = 2 * ZOOM_STEP * factor`, centred on the first image's `focus`, or the canvas centre when the slide has no image.
  - `eased(frames: int, easing: Easing = "both") -> str`:
    - `both` = existing `(1-cos(PI*t))/2` (string unchanged);
    - `in` = `1-cos(PI*t/2)`;
    - `out` = `sin(PI*t/2)`;
    - `none` = `t`;
    - where `t = min(on/frames,1)`.

- [ ] **Step 1: Write failing tests:**
  - `test_continue_needs_moving_previous`: `continue` on the first slide → error `continue needs a previous slide`. After `motion: none` → error `continue needs a moving previous slide`. Without `living: true` → error `continue and push_in need living: true`. Under schema 2.4 → error `requires schema_version "2.5"`.
  - `test_resolve_chain`: motions `[pan_left, continue, continue, zoom_in]` → `[(pan_left,"in"), (pan_left,"none"), (pan_left,"out"), (zoom_in,"both")]`.
  - `test_eased_strings`: `eased(30)` is exactly the pre-M13 string. `eased(30,"in")` contains `cos(PI*min(on/30,1)/2)`.
  - `test_push_in_zooms_to_focus`: the zoompan `x`/`y` expressions for a slide with focus `[0.25, 0.5]` evaluate (substitute `on=frames`, `zoom=` final) to a window centred left of the canvas centre.
  - `test_old_scripts_commands_unchanged`: `tests/test_ffmpeg_commands.py` passes untouched (run it).

- [ ] **Step 2: Run** the tests. Expected: FAIL.
- [ ] **Step 3: Implement.** Thread `Easing` through `RenderOptions` (new field `easings: tuple[str, ...] = ()`, empty meaning all `"both"`) → `_clip_cmds` → `living_clip_cmd(..., easing="both")` → `group_graph(..., easing="both")`. Defaults keep old commands byte-identical.
- [ ] **Step 4: Run** `pytest tests/test_motion_continue.py tests/test_ffmpeg_commands.py tests/test_living_motion.py -q`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(motion): continue and push_in camera motions (M13)`.

### Task 6: Transitions `zoomthrough` and `depthfade`

**Files:**
- Modify: `history_shorts/script_config.py` (`TRANSITION_NAMES` at level 5), `history_shorts/ffmpeg.py` (`XFADE_NAMES` mapping in `xfade_cmd`; `_living_graph` stagger), `history_shorts/cues.py` (auto whoosh for `zoomthrough`), `history_shorts/video.py` (pass the stagger)
- Test: `tests/test_transitions_m13.py`

**Interfaces:**
- Produces:
  - `XFADE_NAMES: Mapping[str, str] = {"zoomthrough": "zoomin", "depthfade": "dissolve"}`. Other names pass through unchanged.
  - `living_clip_cmd(..., stagger: float = 0.0)`: when > 0, the plane groups with depth `mid` get `fade=t=in:st=0:d={0.6*stagger}:alpha=1`, and those with depth `near` get `fade=t=in:st={0.4*stagger}:d={0.6*stagger}:alpha=1`, before they are overlaid. `stagger` = the incoming overlap of a `depthfade` slide.

- [ ] **Step 1: Write failing tests:**
  - `test_xfade_maps_names`: `xfade_cmd` with transitions `["cut","zoomthrough","depthfade"]` → the filter contains `xfade=transition=zoomin` and `xfade=transition=dissolve`.
  - `test_depthfade_staggers_planes`: `living_clip_cmd(..., stagger=0.5)` graph contains `fade=t=in:st=0:d=0.3:alpha=1` and `fade=t=in:st=0.2:d=0.3:alpha=1`. With `stagger=0` the command equals the pre-M13 command.
  - `test_zoomthrough_auto_whoosh`: a `zoomthrough` slide with `auto_sfx` default → one whoosh cue at its start, centred pan (0, 0).
  - `test_depthfade_on_still_slide_warns`: `depthfade` without `living` → warning `depthfade needs living: true to stagger planes; plain dissolve used`.
  - `test_duration_unchanged`: e2e render of 3 slides `[cut, zoomthrough, depthfade]` → video duration == Σ slides ± 0.1 s (AC-22 style).

- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement** as specified.
- [ ] **Step 4: Run** `pytest tests/test_transitions_m13.py tests/test_ffmpeg_commands.py tests/test_cues.py -q`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(transition): zoomthrough and depthfade (M13)`.

### Task 7: Particles `mist`, `smoke`, `rain`, `light_rays`, and particle pairs

**Files:**
- Modify: `history_shorts/script_config.py` (`particles` accepts a string or an array of ≤ 2 distinct names; `Slide.particles: tuple[str, ...]`, `()` = none), `history_shorts/living/particles.py` (4 kinds), `history_shorts/living/planes.py:358-363` (one sprite per kind, RNG key `PARTICLE_KEY + n`), `history_shorts/config.py` (`PARTICLE_KINDS` + `particle_colors` defaults: mist `cream`, smoke `gray_lt` → fall back via `PALETTE_FALLBACKS` if missing, rain `cream`, light_rays `gold_lt`)
- Test: `tests/test_particles_m13.py`

**Interfaces:**
- Consumes: `particle_sprite(kind, spec, palette, rng, frames, region) -> SpritePlane` (unchanged signature).
- Every new kind is periodic over its loop (frame at p=0 equals p=1) and deterministic for a given rng, like the existing kinds.
- The look, all procedural with numpy and no new deps:
  - `mist`: 3–5 wide soft horizontal bands (Gaussian alpha ≤ 0.25) drifting sideways one full period per loop.
  - `smoke`: 6–10 soft blobs rising and widening, fading out at the top.
  - `rain`: 60–90 thin slanted streaks falling, alpha ≤ 0.35.
  - `light_rays`: 2–3 diagonal soft bands (alpha ≤ 0.18) sweeping slowly across.

- [ ] **Step 1: Write failing tests:**
  - `test_particles_accept_pair`: `["mist","embers"]` parses to `("mist","embers")`.
    - `"dust"` → `("dust",)`; `"none"` → `()`.
    - Three names → error. Duplicates → error.
    - New names or an array under 2.4 → `requires schema_version "2.5"`.
  - `test_old_particle_values_same_plane`: a 2.2 slide with `particles: "dust"` builds a sprite byte-identical to before (same RNG key 998 for the first kind).
  - `test_new_kinds_loop_and_deterministic` (parametrised over the 4 kinds): `render(0)` equals `render(1)`, the same seed gives the same array, and the alpha max is ≤ the stated ceiling.
  - `test_two_kinds_two_sprites`: a pair gives two `SpritePlane`s with different RNG keys.

- [ ] **Step 2: Run.** Expected: FAIL.
- [ ] **Step 3: Implement.** Update every read of `slide.particles` (`grep -rn "\.particles" history_shorts`; at planning time only `living/planes.py:358`).
- [ ] **Step 4: Run** `pytest tests/test_particles_m13.py tests/test_living_planes.py -q`. Expected: PASS.
- [ ] **Step 5: Commit** `feat(living): mist, smoke, rain and light-ray particles; particle pairs`.

### Task 8: Spec, rules, changelog, full gates

**Files:**
- Modify: `docs/raw_requirement.md`:
  - add Appendix **A.8**: script fields table (layer `image`, `fit`, `focus`, `planes`, `credit`, label rule, claim rule), theme `image` block, the new motions, transitions and particles, and acceptance AC-40…AC-45 mirroring Tasks 1–7;
  - reword C-01, C-02 and C-06 as in the clip-publisher spec §3;
  - add `image` to the §6.3 layer table.
- Modify: `CLAUDE.md` rules 1 and 6. Rule 1: the renderer runs no model; image files produced elsewhere may be rendered. Rule 6: no *bundled* third-party images; script-referenced image files are the user's.
- Modify: `CHANGELOG.md` (an M13 entry).
- Modify: `README.md` (a short "Images" section).

- [ ] **Step 1:** Write the doc changes. Keep the A.2/A.4 table style.
- [ ] **Step 2: Run** the full gates: `ruff check . && ruff format --check . && mypy --strict history_shorts && pytest -q`. Expected: all green, no snapshot updates.
- [ ] **Step 3: Run** `python -m history_shorts validate --script examples/hai_ba_trung/script.json` and `... render --script examples/hai_ba_trung/script.json --preview`. Expected: same output as on `develop` (diff the preview PNG hashes against a `develop` run in a temp dir).
- [ ] **Step 4: Commit** `docs: M13 image layer and connected slides (spec A.8)`.
- [ ] **Step 5:** Report to the owner: the branch name, and builder calls 1–4 above. Do **not** merge into `develop` or switch the main checkout. That is plan C's last task, after the owner has seen a video.
