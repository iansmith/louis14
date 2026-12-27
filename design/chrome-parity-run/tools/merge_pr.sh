#!/bin/bash
# merge_pr.sh <PR> <head sha>: merge after check_pr.sh passed; promote the baseline; clean up.
set -eu
N=$1; H=$2; D=~/lane-scratch/merge-$N; T=$D/louis14; L=~/lane-scratch/plan-2026-12-22
cd ~/louis14
grep -q '^RESULT: PASS' $L/merge-$N.log
! grep -rlE 'SETUP/BUILD FAILED|\[setup failed\]' scratch/merge-$N
git fetch -q; [ "$(git status --porcelain -b)" = "## master...origin/master" ]
[ "$(git -C $T rev-parse HEAD^1)" = "$(git rev-parse origin/master)" ]
[ "$(git -C $T rev-parse HEAD^2)" = "$H" ]
gh pr merge $N --merge --match-head-commit $H
git fetch -q; python3 $L/merge_check.py promote $T $PWD/scratch/merge-$N
git pull -q --ff-only; git worktree remove --force $T; rm -f $D/{mazzy,unit.log,vet.log}; rmdir $D
git log -1 --oneline; git status -sb | head -2; date -u +%H:%M
