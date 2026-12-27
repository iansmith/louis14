#!/bin/bash
# check_maz.sh <N> <branch|-> <mazzy dir>: like check_pr.sh, but the tree builds against another mazarin checkout.
# "-" as branch: origin/master alone. Prints vet/unit/run codes and the log's tail.
set -u
N=$1; B=$2; M=$3; D=~/lane-scratch/merge-$N; T=$D/louis14; L=~/lane-scratch/plan-2026-12-22; R=/home/ubuntu/louis14
[ -e $D ] && { echo "$D exists"; exit 2; }
[ -d $M/mazarin/textshape ] || { echo "no mazarin at $M"; exit 2; }
{ git -C $R fetch -q origin && git -C $R worktree add --detach $T origin/master &&
  { [ "$B" = - ] || git -C $T merge --no-ff --no-edit origin/$B; } &&
  bash $T/scripts/setup-worktree.sh $T && ln -sfn $M $D/mazzy; } > $L/prepare-$N.log 2>&1 || { tail -5 $L/prepare-$N.log; exit 2; }
cd $T || exit 2; git log --oneline -1 --parents; readlink $D/mazzy; git -C $D/mazzy log --oneline -1
export GOTOOLCHAIN=go1.26.2; G=/usr/local/go/bin/go
P="./pkg/css/... ./pkg/html/... ./pkg/images/... ./pkg/js/... ./pkg/layout/... ./pkg/render/... ./pkg/text/..."
$G build ./... || exit 2
$G vet $P > ../vet.log 2>&1 & V=$!
$G test $P > ../unit.log 2>&1 & U=$!
wait $V; echo vet $?; tail -5 ../vet.log
wait $U; echo unit $?; grep -E '^(FAIL|--- FAIL)' ../unit.log
MAX_SLOTS=2 python3 $L/merge_check.py run $T $R/scratch/merge-$N > $L/merge-$N.log 2>&1; echo run $?
grep -rlE 'SETUP/BUILD FAILED|\[setup failed\]' $R/scratch/merge-$N
sed -nE "/^(FIXED|NEW|RESULT)/,\$p" $L/merge-$N.log
