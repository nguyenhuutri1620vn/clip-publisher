#!/bin/sh
# Fake "python" for service tests. Routes:
#   -m history_shorts validate --script S      → prints $FAKE_VALIDATE_OUT ({script} → base name of S),
#        exits $FAKE_VALIDATE_EXIT (FAKE_VALIDATE_FAIL_ONCE=<file>: fails once, while <file> does not exist)
#   -m history_shorts render ... --out O --preview → writes <dir O>/slides/01.png and 02.png, or,
#        when $FAKE_PREVIEW_SHOTS lists shot ids (2.6 scripts), <dir O>/shots/<id>.png for each
#        $FAKE_SHOTCHECK_OUT is printed first ({script} as above) and then it exits 1, like render
#        stopping on timeline errors; $FAKE_SHOTCHECK_HANG=1 makes the preview's work folder in
#        $TMPDIR and then hangs, like a preview whose checks passed and that is still drawing
#   -c <code>                                  → prints a small effect catalog (pipeline.CatalogCmd)
#   -m history_shorts artwork check --help   → prints usage with --dir (without it when
#        $FAKE_NO_ARTWORK_DIR is set)
#   -m history_shorts artwork check --dir D --name N → "N: ok", or ERROR lines when D/N.json is
#        missing or contains "BAD"
#   -m history_shorts artwork preview --dir D --name N --out O → writes a 1-byte O
#   -m history_shorts remix [--help] ... --out O → writes O and its report ($FAKE_REMIX_EXIT fails it,
#        $FAKE_NO_REMIX: no such command, $FAKE_REMIX_ARGV records the arguments)
#   tools/make_video.py --script S --work W --out O ... → prints make_video-like "$ " lines,
#        writes O and O's report; $FAKE_MV_SLEEP sleeps before the render step; exits $FAKE_MV_EXIT
#        $FAKE_MV_ERR ({script} as above) is printed by the render step, which then exits 3
#        (FAKE_MV_ERR_ONCE=<file>: only once, while <file> does not exist)
out=""; work=""; music=""; preview=0; dir=""; name=""; script=""
for a in "$@"; do
  case "$prev" in --script) script="$a";; --out) out="$a";; --work) work="$a";; --music) music="$a";; --dir) dir="$a";; --name) name="$a";; esac
  [ "$a" = "--preview" ] && preview=1
  prev="$a"
done
if [ "$1" = "-c" ]; then
  echo '{"MOTION_NAMES": ["none", "zoom_in", "push_in"], "V25_MOTIONS": ["push_in"], "TRANSITION_NAMES": ["cut", "fade"], "V25_TRANSITIONS": [], "TONE_NAMES": ["none", "warm"], "TEXT_IN_NAMES": ["none", "fade"], "PARTICLE_NAMES": ["none", "dust"], "V25_PARTICLE_NAMES": [], "SOUND_NAMES": ["gong", "wind"], "BED_SOUNDS": ["wind"], "HIT_SOUNDS": ["gong"], "MAX_SFX": 4, "MAX_PARTICLE_KINDS": 2, "SFX_GAIN_DB": [-24.0, 12.0], "BED_SECONDS": [0.5, 14.0], "IMAGE_SCHEMA_VERSION": "2.5"}'
  exit 0
fi
if [ "$1" = "-m" ] && [ "$3" = "validate" ]; then
  # FAKE_VALIDATE_FAIL_ONCE=<file>: the first validate (while <file> is missing) fails.
  if [ -n "$FAKE_VALIDATE_FAIL_ONCE" ] && [ ! -f "$FAKE_VALIDATE_FAIL_ONCE" ]; then
    touch "$FAKE_VALIDATE_FAIL_ONCE"
    echo "ERROR script.json › slides[0].title: too long"; exit 3
  fi
  [ -n "$FAKE_VALIDATE_OUT" ] && printf '%s\n' "$FAKE_VALIDATE_OUT" | sed "s|{script}|$(basename "$5")|g"
  echo "0 errors, 0 warnings"
  exit ${FAKE_VALIDATE_EXIT:-0}
fi
if [ "$1" = "-m" ] && [ "$3" = "render" ] && [ $preview = 1 ]; then
  if [ -n "$FAKE_SHOTCHECK_OUT" ]; then
    echo "0 errors, 0 warnings"
    printf '%s\n' "$FAKE_SHOTCHECK_OUT" | sed "s|{script}|$(basename "$5")|g"
    echo "1 errors, 0 warnings"
    exit 1
  fi
  if [ -n "$FAKE_SHOTCHECK_HANG" ]; then
    mkdir -p "$TMPDIR/history-shorts-preview-x"
    sleep 30
  fi
  d=$(dirname "$out")
  if [ -n "$FAKE_PREVIEW_SHOTS" ]; then
    mkdir -p "$d/shots"
    for s in $FAKE_PREVIEW_SHOTS; do echo png > "$d/shots/$s.png"; done
  else
    mkdir -p "$d/slides"; echo png > "$d/slides/01.png"; echo png > "$d/slides/02.png"
  fi
  echo "Slides: 2"
  exit 0
fi
if [ "$1" = "-m" ] && [ "$3" = "artwork" ]; then
  if [ "$5" = "--help" ]; then
    # FAKE_NO_ARTWORK_DIR=1: a make-video-free without per-video artwork (before M14)
    if [ -n "$FAKE_NO_ARTWORK_DIR" ]; then echo "usage: history-shorts artwork check [--name NAME] [--theme THEME]"; exit 0; fi
    echo "usage: history-shorts artwork check [--name NAME] [--dir DIR]"; exit 0
  fi
  if [ ! -f "$dir/$name.json" ]; then echo "ERROR unknown artwork '$name' (in $dir)"; exit 1; fi
  if grep -q BAD "$dir/$name.json"; then
    echo "ERROR artwork/$name.json › parts[0].fill.color: unknown palette key 'BAD'"; exit 3
  fi
  if [ "$4" = "preview" ]; then printf 'P' > "$out"; echo "Wrote preview to $out"; exit 0; fi
  echo "$name: ok"; exit 0
fi
if [ "$1" = "-m" ] && [ "$3" = "remix" ]; then
  if [ "$4" = "--help" ]; then
    [ -n "$FAKE_NO_REMIX" ] && { echo "error: invalid choice: 'remix'"; exit 2; }
    echo "usage: history-shorts remix --script S --video V --out O"; exit 0
  fi
  [ -n "$FAKE_REMIX_ARGV" ] && echo "$*" >> "$FAKE_REMIX_ARGV"
  if [ -n "$FAKE_REMIX_EXIT" ]; then
    echo "ERROR cannot remix v.mp4: the script changed since it was rendered; render it again"; exit "$FAKE_REMIX_EXIT"
  fi
  mkdir -p "$(dirname "$out")"; echo remixed > "$out"; echo '{"total_duration": 8.0}' > "${out%.mp4}.report.json"
  echo "Remixed into $out in 0.1 s (picture copied, audio mixed again)"
  exit 0
fi
if [ "$1" = "tools/make_video.py" ]; then
  echo "\$ python -m history_shorts validate --script x"
  echo "0 errors, 0 warnings"
  echo "\$ python -m history_shorts export-narration --script x --out $work"
  mkdir -p "$work"
  for id in a b; do
    echo "\$ make-voice-free voice $work/$id.txt $work/$id.wav --voice p.json --allow-noncommercial"
    echo "$work/$id.wav: 4.0 s"
  done
  [ -n "$FAKE_MV_SLEEP" ] && sleep "$FAKE_MV_SLEEP"
  echo "\$ python -m history_shorts audio-manifest --narration $work"
  echo "\$ python -m history_shorts render --script x --out $out --music $music"
  if [ -n "$FAKE_MV_ERR" ] && [ ! -f "${FAKE_MV_ERR_ONCE:-/nonexistent}" ]; then
    [ -n "$FAKE_MV_ERR_ONCE" ] && touch "$FAKE_MV_ERR_ONCE"
    printf '%s\n' "$FAKE_MV_ERR" | sed "s|{script}|$(basename "$script")|g"
    echo "1 errors, 0 warnings"; exit 3
  fi
  if [ "${FAKE_MV_EXIT:-0}" != 0 ]; then echo "ERROR ffmpeg failed: boom"; exit $FAKE_MV_EXIT; fi
  mkdir -p "$(dirname "$out")"
  echo mp4 > "$out"
  echo '{"script_sha256":"x","total_duration":8.0,"slides":[{"index":1,"duration":4.0,"png":"slides/01.png"},{"index":2,"duration":4.0,"png":"slides/02.png"}]}' > "${out%.mp4}.report.json"
  echo "Slides: 2"
  exit 0
fi
echo "fake_python: unknown args $*" >&2
exit 9
