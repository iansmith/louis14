#!/usr/bin/env bash
# setup-worktree.sh — prepare a git worktree for louis14 reftests.
#
# A fresh worktree has no fonts (all ~180 are gitignored), and go.mod's `replace mazarin/textshape => ../mazzy/...` needs a ../mazzy link.
# Without both, reftests false-fail ~50% of text-bearing tests (writing-modes,
# multicol, flexbox) — a silent symlink failure looks exactly like a code
# regression. This script links both and VERIFIES, exiting non-zero on failure
# so an agent can't proceed on a broken setup.
#
# Usage (from inside the worktree, or pass the path):
#   scripts/setup-worktree.sh [worktree_root]
# The main tree is the worktree's git common dir's parent; mazzy is its sibling.
set -u
# Resolve to the worktree root, so running from a subdirectory cannot slip past
# the main-tree guard below.
WT="$(git -C "${1:-.}" rev-parse --show-toplevel 2>/dev/null)" || {
  echo "SETUP FAIL: ${1:-$(pwd)} is not in a git worktree." >&2; exit 1; }
COMMON="$(git -C "$WT" rev-parse --path-format=absolute --git-common-dir)"
MAIN="$(dirname "$COMMON")"

if [ "$(cd "$WT" && pwd -P)" = "$(cd "$MAIN" && pwd -P)" ]; then
  echo "SETUP FAIL: $WT is the main tree; refusing to link it to itself." >&2
  exit 1
fi
# A worktree whose fonts/ is itself a link to the main tree's fonts/ already
# sees every font; linking into it would replace each main-tree font with a
# link to itself (2026-11-01: 185 fonts destroyed this way).
if [ -L "$WT/fonts" ]; then
  if [ "$(cd "$WT/fonts" && pwd -P)" != "$(cd "$MAIN/fonts" && pwd -P)" ]; then
    echo "SETUP FAIL: $WT/fonts is a symlink that does not point at $MAIN/fonts." >&2
    exit 1
  fi
else
  mkdir -p "$WT/fonts"
  for f in "$MAIN"/fonts/*; do
    [ -e "$f" ] || continue   # never relink a broken or self link
    ln -sfn "$f" "$WT/fonts/${f##*/}"
  done
fi
# Count fonts that resolve to real files (a broken or self link does not).
FONTS=$(find -L "$WT/fonts" -maxdepth 1 -type f 2>/dev/null | wc -l | tr -d ' ')
if [ "$FONTS" -lt 150 ]; then
  echo "SETUP FAIL: only $FONTS fonts in $WT/fonts (expected >=150). Aborting — results would be false." >&2
  exit 1
fi

# A worktree cut beside the main tree already sees the real mazzy; linking
# there would write mazzy/mazzy into it. Any other real mazzy is a stranger.
MAZZY="$(dirname "$MAIN")/mazzy"
if [ -d "$WT/../mazzy" ] && [ ! -L "$WT/../mazzy" ]; then
  if [ "$(cd "$WT/../mazzy" && pwd -P)" != "$(cd "$MAZZY" && pwd -P)" ]; then
    echo "SETUP FAIL: $WT/../mazzy is a different checkout than $MAZZY." >&2
    exit 1
  fi
else
  ln -sfn "$MAZZY" "$WT/../mazzy"
fi
if [ ! -d "$WT/../mazzy/mazarin/textshape" ]; then
  echo "SETUP FAIL: $WT/../mazzy/mazarin/textshape missing (mazzy symlink broken). Aborting." >&2
  exit 1
fi


# Gitignored test support files (WPT fonts, images) the reftests load from
# testdata. Link every ignored entry under the testdata trees that the
# worktree lacks, so a fresh checkout sees exactly what the main tree sees.
# Add new downloaded support files to the main tree (gitignored) and they
# are picked up here automatically.
SUPPORT=0
EXCL="$COMMON/info/exclude"
while IFS= read -r rel; do
  rel="${rel%/}"
  [ -e "$WT/$rel" ] && continue
  mkdir -p "$(dirname "$WT/$rel")"
  ln -s "$MAIN/$rel" "$WT/$rel" && SUPPORT=$((SUPPORT+1))
  # A dir-only .gitignore pattern ("x/") does not match a symlink, so the
  # link would show as untracked; exclude it explicitly (shared by all worktrees).
  grep -qxF "$rel" "$EXCL" 2>/dev/null || echo "$rel" >> "$EXCL"
done < <(cd "$MAIN" && git status --ignored --porcelain -- testdata pkg/visualtest/testdata 2>/dev/null \
          | sed -n 's/^!! //p' | grep -v -e '\.DS_Store$' -e 'test-output\.txt$' -e '/output/')

echo "worktree setup OK: $FONTS fonts linked, $SUPPORT testdata support paths linked, mazzy resolved ($WT)"
