#!/bin/sh
# Fake "python" for service tests. Routes:
#   -m history_shorts validate --script S      → prints $FAKE_VALIDATE_OUT, exits $FAKE_VALIDATE_EXIT
#        (FAKE_VALIDATE_FAIL_ONCE=<file>: fails once, while <file> does not exist)
#   -m history_shorts render ... --out O --preview → writes <dir O>/slides/01.png
#   -m history_shorts artwork check --help   → prints usage with --dir
#   -m history_shorts artwork check --dir D --name N → "N: ok", or ERROR lines when D/N.json is
#        missing or contains "BAD"
#   -m history_shorts artwork preview --dir D --name N --out O → writes a 1-byte O
#   tools/make_video.py --script S --work W --out O ... → prints make_video-like "$ " lines,
#        writes O and O's report; $FAKE_MV_SLEEP sleeps before the render step; exits $FAKE_MV_EXIT
out=""; work=""; preview=0; dir=""; name=""
for a in "$@"; do
  case "$prev" in --out) out="$a";; --work) work="$a";; --dir) dir="$a";; --name) name="$a";; esac
  [ "$a" = "--preview" ] && preview=1
  prev="$a"
done
if [ "$1" = "-m" ] && [ "$3" = "validate" ]; then
  # FAKE_VALIDATE_FAIL_ONCE=<file>: the first validate (while <file> is missing) fails.
  if [ -n "$FAKE_VALIDATE_FAIL_ONCE" ] && [ ! -f "$FAKE_VALIDATE_FAIL_ONCE" ]; then
    touch "$FAKE_VALIDATE_FAIL_ONCE"
    echo "ERROR script.json › slides[0].title: too long"; exit 3
  fi
  [ -n "$FAKE_VALIDATE_OUT" ] && printf '%s\n' "$FAKE_VALIDATE_OUT"
  echo "0 errors, 0 warnings"
  exit ${FAKE_VALIDATE_EXIT:-0}
fi
if [ "$1" = "-m" ] && [ "$3" = "render" ] && [ $preview = 1 ]; then
  d=$(dirname "$out"); mkdir -p "$d/slides"; echo png > "$d/slides/01.png"; echo png > "$d/slides/02.png"
  echo "Slides: 2"
  exit 0
fi
if [ "$1" = "-m" ] && [ "$3" = "artwork" ]; then
  if [ "$5" = "--help" ]; then echo "usage: history-shorts artwork check [--name NAME] [--dir DIR]"; exit 0; fi
  if [ ! -f "$dir/$name.json" ]; then echo "ERROR unknown artwork '$name' (in $dir)"; exit 1; fi
  if grep -q BAD "$dir/$name.json"; then
    echo "ERROR artwork/$name.json › parts[0].fill.color: unknown palette key 'BAD'"; exit 3
  fi
  if [ "$4" = "preview" ]; then printf 'P' > "$out"; echo "Wrote preview to $out"; exit 0; fi
  echo "$name: ok"; exit 0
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
  echo "\$ python -m history_shorts render --script x --out $out"
  if [ "${FAKE_MV_EXIT:-0}" != 0 ]; then echo "ERROR ffmpeg failed: boom"; exit $FAKE_MV_EXIT; fi
  mkdir -p "$(dirname "$out")"
  echo mp4 > "$out"
  echo '{"script_sha256":"x","total_duration":8.0,"slides":[{"index":1,"duration":4.0,"png":"slides/01.png"},{"index":2,"duration":4.0,"png":"slides/02.png"}]}' > "${out%.mp4}.report.json"
  echo "Slides: 2"
  exit 0
fi
echo "fake_python: unknown args $*" >&2
exit 9
