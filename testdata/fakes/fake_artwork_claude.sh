#!/bin/sh
# Fake Claude CLI for artwork drawing tests (internal/artgen).
# FAKE_ART_MODE: ok (default) | bad_then_ok | always_bad | review_fix | review_bad
#   drawing calls reply with an artwork object; "BAD" in its title makes the fake checker fail.
#   review calls (argv has "Read") reply {"ok": true}, or a revised ("REVISED") / bad object.
# FAKE_ART_STATE: directory for call counters. FAKE_ART_ARGV: file; each call appends its argv
# joined by "|" with its kind. FAKE_ART_LOG: directory; stdin of call n saved to <dir>/<kind>.<n>.
# FAKE_ART_SLEEP: seconds to sleep. FAKE_ART_RUNNING: directory; the number of calls running at
# once is appended to <dir>/counts.
kind=draw
for a in "$@"; do [ "$a" = "Read" ] && kind=review; done
n=1
if [ -n "$FAKE_ART_STATE" ]; then
  mkdir -p "$FAKE_ART_STATE"
  f="$FAKE_ART_STATE/$kind"
  if [ -f "$f" ]; then n=$(( $(cat "$f") + 1 )); fi
  echo "$n" > "$f"
fi
if [ -n "$FAKE_ART_ARGV" ]; then
  line="$kind"; for a in "$@"; do line="$line|$a"; done
  echo "$line" >> "$FAKE_ART_ARGV"
fi
if [ -n "$FAKE_ART_LOG" ]; then mkdir -p "$FAKE_ART_LOG"; cat > "$FAKE_ART_LOG/$kind.$n"; else cat > /dev/null; fi
if [ -n "$FAKE_ART_RUNNING" ]; then
  mkdir -p "$FAKE_ART_RUNNING"; touch "$FAKE_ART_RUNNING/run.$$"
  ls "$FAKE_ART_RUNNING" | grep -c '^run\.' >> "$FAKE_ART_RUNNING/counts"
fi
[ -n "$FAKE_ART_SLEEP" ] && sleep "$FAKE_ART_SLEEP"
[ -n "$FAKE_ART_RUNNING" ] && rm -f "$FAKE_ART_RUNNING/run.$$"

art() { # $1 = title
  printf '{\\"artwork\\":\\"1\\",\\"title\\":\\"%s\\",\\"plane\\":\\"mid\\",\\"parts\\":[{\\"id\\":\\"a\\",\\"rect\\":[0,-100,80,100],\\"fill\\":{\\"color\\":\\"gold\\"}}]}' "$1"
}
mode=${FAKE_ART_MODE:-ok}
if [ $kind = draw ]; then
  title="Ngai vang"
  case "$mode" in
    always_bad) title="BAD";;
    bad_then_ok) [ "$n" = 1 ] && title="BAD";;
  esac
  body="Here it is:\\n$(art "$title")"
else
  case "$mode" in
    review_fix) body=$(art "REVISED");;
    review_bad) body=$(art "BAD");;
    *) body='{\"ok\": true}';;
  esac
fi
printf '{"type":"result","is_error":false,"result":"%s"}\n' "$body"
