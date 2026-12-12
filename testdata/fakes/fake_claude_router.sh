#!/bin/sh
# Fake Claude CLI for service tests that write a script and draw artwork: prompts for a drawing
# (or a self-review, argv has "Read") go to fake_artwork_claude.sh, all others to fake_claude.sh.
here=$(dirname "$0")
tmp=$(mktemp)
cat > "$tmp"
target="$here/fake_claude.sh"
for a in "$@"; do [ "$a" = "Read" ] && target="$here/fake_artwork_claude.sh"; done
grep -q "You draw one scene object" "$tmp" && target="$here/fake_artwork_claude.sh"
"$target" "$@" < "$tmp"
code=$?
rm -f "$tmp"
exit $code
