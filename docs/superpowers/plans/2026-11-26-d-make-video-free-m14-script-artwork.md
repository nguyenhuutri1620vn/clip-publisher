# make-video-free M14: script-folder artwork — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Let a script use artwork files that sit in an `artwork/` folder next to the script, so clip-publisher can give each video its own Claude-drawn artwork without writing into make-video-free.

**Architecture:** One lookup object replaces the bare theme library wherever a script's artwork is resolved: script folder first, then the theme library, with a validation error when a local name shadows a theme name. The CLI `artwork check/preview` gain `--dir`. `tools/publish_final.py` copies the script's `artwork/` into `final/<name>/`.

**Tech Stack:** Python 3 (history_shorts), pytest, ruff, mypy.

**Spec:** `clip-publisher/docs/superpowers/specs/2026-11-26-claude-drawn-artwork-design.md` §5.1 (read that section; the rest is clip-publisher's).

**Repo / worktree:** `~/Documents/Code/make-video-free`, new worktree `.claude/worktrees/m14-script-artwork` on new branch `claude/m14-script-artwork` from `develop` (8f451b0, already contains M13). Commit, never push. Merging into `develop` waits for the owner (plan E, last task).

## Global Constraints

- A script with no `artwork/` folder next to it renders exactly as before: FFmpeg commands and snapshots byte-identical (the repo's existing command/snapshot tests stay green unchanged).
- Lookup order: `<script folder>/artwork/<name>.json`, then `themes/<theme>/artwork/<name>.json`.
- Shadowing is an error, reported by `validate` at the layer: `artwork "<name>" in the script folder shadows the theme artwork`.
- No schema bump. Applies to every script that can use `artwork` (≥ 2.3).
- Names still match `[a-z0-9_]{1,40}`; file errors keep the existing form `artwork/<name>.json › <path>`.
- Unknown-name messages suggest close names from both libraries.
- `artwork check` and `artwork preview` take `--dir D`: that directory replaces the theme library; the palette still comes from `--theme`.
- `publish_final.py` copies the `artwork/` folder next to `--script` (only `*.json` whose stem matches the name rule) to `final/<name>/artwork/`; no `artwork/` → nothing extra, output unchanged.
- No new dependency; no network; renderer stays deterministic.
- Run tests from the worktree root with `.venv/bin/python -m pytest` (the venv is the main checkout's: use `~/Documents/Code/make-video-free/.venv/bin/python`); a bare `pytest` imports the main checkout.
- Repo gates before each commit: `ruff check`, `ruff format --check`, `mypy` as configured in `pyproject.toml`.
- Commit messages in English, ending with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`. No `git stash`.

## Review Focus

- A script rendered from a different cwd (clip-publisher runs with cwd = make-video-free and passes an absolute script path): local artwork must resolve from the script's folder, never from cwd. Test in Task 1.
- The same local file edited between two validates (mtime/size cache): the second validate sees the new content. Test in Task 1.
- Two scripts in different folders using the same local name with different content in one process (gallery/tests reuse the module cache): each gets its own file. Test in Task 1.
- `artwork/` exists but holds a non-JSON or badly named file (`Foo.json`, `.tmp/`): ignored, not an error. Test in Task 1.
- `publish_final` when `final/<name>/` already exists with an older `artwork/`: replaced as a whole like the rest of the final (no stale files left). Test in Task 3.

---

### Task 1: Script-folder artwork lookup

**Files:**
- Modify: `history_shorts/artwork/load.py` (new lookup), `history_shorts/checks.py` (`_check_artwork`, `unknown_artwork_message`), `history_shorts/compose.py` (`DrawContext`), `history_shorts/scene/artwork.py`, `history_shorts/scene/__init__.py` (`redraws`), `history_shorts/living/depth.py` (`artwork_planes`), `history_shorts/living/planes.py`, and whatever builds `DrawContext` from a script.
- Test: `tests/test_artwork_script_dir.py` (new)

**Interfaces:**
- Produces: `artwork_library(theme: Theme, script_dir: Path | None) -> ArtworkLookup` in `history_shorts/artwork/load.py`. `ArtworkLookup` exposes `names() -> list[str]` (union, sorted), `get(name, palette) -> Artwork`, `path(name) -> Path` (the file that wins), `shadowed() -> list[str]` (local names also in the theme), `directories -> tuple[Path, ...]` (local first). With `script_dir=None` or no `script_dir/artwork` folder it behaves exactly like `library_for(theme)`.
- Produces: `DrawContext.script_dir: Path | None = None` (last field, default keeps every existing constructor call valid).
- `library_for(theme)` stays as is for theme-only callers (gallery, CLI without `--dir`).

- [ ] **Step 1: Write the failing tests** in `tests/test_artwork_script_dir.py`, building scripts in `tmp_path` with a copy of a library artwork renamed (e.g. `dagger.json` → `local_dagger.json`):
  - `test_local_artwork_validates_and_renders`: script in `tmp_path/v/script.json` with layer `{"type":"artwork","name":"local_dagger",…}` and `tmp_path/v/artwork/local_dagger.json` → `validate` has no errors; a preview render of that slide equals (pixel-identical) the same slide using `dagger` from the theme.
  - `test_local_artwork_resolves_from_script_folder_not_cwd`: `monkeypatch.chdir` to another tmp dir, same result.
  - `test_unknown_local_name_suggests_from_both`: name `local_dager` → error message contains `local_dagger`; name `dagge` → contains `dagger`.
  - `test_local_shadowing_theme_is_error`: `tmp_path/v/artwork/dagger.json` + layer `dagger` → error at `slides[0].scene.layers[0].name` with text `artwork "dagger" in the script folder shadows the theme artwork`.
  - `test_local_file_change_is_seen`: validate, rewrite the local file with a bad part, validate again → error at `artwork/local_dagger.json › …`.
  - `test_same_name_two_folders`: two folders, same local name, different `title` → each script's `get` returns its own.
  - `test_junk_in_artwork_folder_ignored`: `Foo.json`, `notes.txt`, `.tmp/x.json` present → no errors, `names()` excludes them.
  - `test_no_artwork_folder_is_unchanged`: `artwork_library(theme, dir_without_artwork).names() == library_for(theme).names()`.

- [ ] **Step 2: Run** `.venv/bin/python -m pytest tests/test_artwork_script_dir.py -q` → FAIL (`artwork_library` missing).

- [ ] **Step 3: Implement** `artwork_library` and thread `script_dir` (the script file's parent, resolved) through validation, still drawing, living planes and `redraws`/`artwork_planes`. Cache one `ArtworkLibrary` per resolved directory as `library_for` does (the existing mtime/size cache gives the "file change is seen" behaviour). Shadowing is checked in `_check_artwork` only (drawing just uses the local file).

- [ ] **Step 4: Run** the new tests, then the full suite `.venv/bin/python -m pytest -q` → all pass, including existing command/snapshot tests unchanged.

- [ ] **Step 5: Gates and commit** `feat(artwork): resolve artwork from the script folder before the theme library`.

### Task 2: `--dir` for `artwork check` and `artwork preview`

**Files:**
- Modify: `history_shorts/cli.py` (`_cmd_artwork_check`, `_cmd_artwork_preview`, `_add_artwork_parser`), `history_shorts/gallery.py` (`artwork_preview` takes the library to read from)
- Test: `tests/test_artwork_cli.py` (extend)

**Interfaces:**
- Consumes: `ArtworkLibrary(directory)` from `history_shorts/artwork/load.py`.
- Produces (clip-publisher calls these exact forms): `python -m history_shorts artwork check --dir D --name N` prints `N: ok` and exits 0, or prints `ERROR artwork/N.json › …` lines and exits non-zero; `python -m history_shorts artwork preview --dir D --name N --out P --phases 1` writes `P` and prints `Wrote preview to P`. Unknown `N` in `D` → `ERROR unknown artwork 'N'…` naming `D`.

- [ ] **Step 1: Tests** in `tests/test_artwork_cli.py`: `test_check_dir_ok`, `test_check_dir_reports_file_errors` (bad colour key → `artwork/x.json ›` in output, exit non-zero), `test_check_dir_unknown_name`, `test_preview_dir_writes_png` (PNG exists, size > 0), `test_check_without_dir_unchanged` (existing behaviour, theme library).
- [ ] **Step 2: Run** → FAIL (`--dir` unrecognised).
- [ ] **Step 3: Implement** `--dir` (type `Path`) on both subcommands; when given, use `ArtworkLibrary(args.dir.resolve())` instead of `library_for(theme)`.
- [ ] **Step 4: Run** tests + full suite → pass.
- [ ] **Step 5: Gates and commit** `feat(cli): artwork check/preview --dir for a script's own artwork folder`.

### Task 3: Publish copies `artwork/`; spec and docs

**Files:**
- Modify: `tools/publish_final.py` (`publish`), `docs/raw_requirement.md` (A.6 paragraph, AC table), `docs/artwork-guide.md` (a "Per-script artwork" section), `CHANGELOG.md`, `README.md` (one line under artwork)
- Test: `tests/test_publish_final_tool.py` (extend)

**Interfaces:**
- `publish(video, script, name, final_dir) -> Path` unchanged signature; additionally copies `script.parent / "artwork"/*.json` (valid names only) into the staging folder's `artwork/` before the swap.

- [ ] **Step 1: Tests**: `test_publish_copies_artwork_folder` (two valid files + `Bad.json` + `.tmp/` → only the two appear in `final/<name>/artwork/`), `test_publish_without_artwork_unchanged` (no `artwork/` folder in the final), `test_republish_replaces_old_artwork` (first publish has `a.json`, second has only `b.json` → final has only `b.json`).
- [ ] **Step 2: Run** → FAIL.
- [ ] **Step 3: Implement** in `publish` using the existing staging-then-swap flow.
- [ ] **Step 4: Spec**: in `docs/raw_requirement.md` A.6 add a paragraph "**Per-script artwork (M14, 2026-11-26)**" stating the lookup order, the shadowing error, `--dir`, publish copying, no schema change; add AC rows:
  - `AC-57` script-folder lookup, cwd independence, shadowing error, suggestions from both → `tests/test_artwork_script_dir.py`
  - `AC-58` `artwork check/preview --dir` → `tests/test_artwork_cli.py`
  - `AC-59` publish copies `artwork/` → `tests/test_publish_final_tool.py`
  Add the guide section, CHANGELOG entry (M14), README line.
- [ ] **Step 5: Full suite + gates, commit** `feat(publish): copy the script's artwork folder into final; spec A.6 per-script artwork`.
