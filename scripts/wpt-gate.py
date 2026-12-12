#!/usr/bin/env python3
"""wpt-gate.py — gate a branch on WPT sections.

Sweeps the sections on the branch, compares each with the same section at the branch's
merge-base with origin/master, and reruns every new failure alone.

usage: wpt-gate.py [--base-tree DIR] [--wptfyi DIR] [--out DIR] <tree> <section>...

  <tree>       checkout of the branch (prepared with .claude/setup-worktree.sh)
  <section>    a directory under pkg/visualtest/testdata/wpt-css3, or css2
  --base-tree  a prepared checkout whose HEAD is the merge-base. Needed only when
               scratch/baseline-<merge-base>/ has no fail list for a section; the base sweep
               is written there, so a section is swept once per master commit.
  --wptfyi     the wpt.fyi cache (default: the newest scratch/wptfyi-* in the main tree)
  --out        where the branch's sweep goes (default: scratch/gate-<branch>-<head>)

Exit status:
  0  no new failure, or only on tests Chrome or Edge fails (listed: say why in the PR)
  1  a new failure on a test Chrome passes or wpt.fyi does not list, which also fails alone;
     or a test that passed at the merge-base and did not run on the branch
  3  a new failure that passes alone: load or flakiness, so the sweep cannot be trusted
  2  usage or setup error
"""
import argparse
import collections
import contextlib
import glob
import os
import re
import subprocess
import sys

import wptfyi
import wptsweep

HERE = os.path.dirname(os.path.abspath(__file__))
# A burst of new failures is a broken sweep or a broad regression; rerunning each alone
# would take longer than the sweep. Past this many they count as regressions unconfirmed.
MAX_RERUNS = 20
VERDICT_TEXT = {  # by wptfyi.verdict()
    "chrome-fails": "Chrome or Edge fails it",
    "chrome-passes": "Chrome passes it",
    "unknown": "not on wpt.fyi",
}


class GateError(Exception):
    pass


def git(tree, *args):
    try:
        return subprocess.run(["git", "-C", tree, *args], check=True, capture_output=True, text=True).stdout.strip()
    except subprocess.CalledProcessError as e:
        raise GateError(f"git {' '.join(args)} failed in {tree}: {e.stderr.strip()}") from e


def run_sweep(tree, section, label, outdir, only=""):
    """Run wpt-sweep.sh; a whole section goes through the machine-wide sweep gate."""
    cmd = ["bash", os.path.join(HERE, "wpt-sweep.sh"), tree, section, label, outdir]
    if only:
        cmd.append(only)
    else:
        cmd.insert(0, os.path.join(HERE, "wpt-sweep-gate.sh"))
    subprocess.run(cmd, stdout=subprocess.DEVNULL)


def sweep_fresh(sweep, tree, section, label, outdir, only=""):
    """Sweep, first removing what an earlier run left under the label: a sweep that never
    starts must not pass for a result."""
    for kind in ("fails", "out"):
        with contextlib.suppress(FileNotFoundError):
            os.remove(wptsweep.sweep_file(outdir, section, label, kind))
    sweep(tree, section, label, outdir, only)


def run_only(section, fail_line):
    """The `go test -run` suffix that selects one fail-list entry (wpt-sweep.sh <only>)."""
    return "/".join(f"^{re.escape(part)}$" for part in wptsweep.test_path(section, fail_line).split("/"))


def display(section, fail_line):
    return wptfyi.wpt_path(section, fail_line).removeprefix("/css/")


def sweep_base(base_tree, base, baseline, missing, sweep):
    """Sweep the sections the baseline lacks, in a checkout of the merge-base."""
    if not base_tree:
        raise GateError(
            f"no baseline for {' '.join(missing)} at the merge-base {base}.\n"
            f"  Check it out once (git worktree add --detach <dir> {base}; .claude/setup-worktree.sh <dir>)\n"
            f"  and pass --base-tree <dir>; the base sweep is kept in {baseline}.")
    at = git(base_tree, "rev-parse", "HEAD")
    if at != base:
        raise GateError(f"--base-tree {base_tree} is at {at}, not the merge-base {base}")
    if git(base_tree, "status", "--porcelain", "--untracked-files=no"):
        raise GateError(f"--base-tree {base_tree} has uncommitted changes")
    if not os.path.isdir(baseline):
        os.makedirs(baseline)
        with open(os.path.join(baseline, "README"), "w") as f:
            f.write(f"Section sweeps at {base}, made on demand by wpt-gate.py. Not a full corpus.\n")
    for section in missing:
        print(f"wpt-gate: sweeping {section} at the merge-base", file=sys.stderr)
        sweep_fresh(sweep, base_tree, section, "base", baseline)
        if wptsweep.read_fails(baseline, section, "base") is None:
            out = wptsweep.sweep_file(baseline, section, "base", "out")
            raise GateError(f"the base sweep of {section} failed; see {out}")


# What changed between the merge-base and the branch, as (section, fail-list entry) pairs.
Diff = collections.namedtuple("Diff", [
    "new",            # failing now, not failing before
    "fixed",          # failing before, passing now
    "unrun_passing",  # passing before, not run now (skipped or removed): a regression
    "unrun_failing",  # failing before, not run now
])


def compare(tree, sections, baseline, out_dir, sweep):
    """Sweep each section on the branch and compare it with the baseline."""
    diff = Diff([], [], [], [])
    for section in sections:
        print(f"wpt-gate: sweeping {section}", file=sys.stderr)
        sweep_fresh(sweep, tree, section, "head", out_dir)
        was = wptsweep.read_fails(baseline, section, "base")
        now = wptsweep.read_fails(out_dir, section, "head")
        ran = wptsweep.read_results(out_dir, section, "head")
        if now is None or ran is None:
            out = wptsweep.sweep_file(out_dir, section, "head", "out")
            raise GateError(f"the sweep of {section} failed; see {out}")
        print(f"{section}: failing {len(was)} at the merge-base, {len(now)} on the branch")
        for t in sorted(was - now):
            passes = ran.get(wptsweep.subtest(section, t)) == "PASS"
            (diff.fixed if passes else diff.unrun_failing).append((section, t))
        diff.new.extend((section, t) for t in sorted(now - was))
        ran_at_base = wptsweep.read_results(baseline, section, "base")
        if ran_at_base is None:
            print(f"  note: no test output for {section} in the baseline, so a test that "
                  "stopped running goes unnoticed")
            continue
        diff.unrun_passing.extend((section, wptsweep.fail_line(section, name))
                         for name, status in sorted(ran_at_base.items())
                         if status == "PASS" and ran.get(name) not in ("PASS", "FAIL"))
    return diff


def passes_alone(tree, section, fail_line, label, out_dir, sweep):
    sweep_fresh(sweep, tree, section, label, out_dir, run_only(section, fail_line))
    results = wptsweep.read_results(out_dir, section, label) or {}
    return results.get(wptsweep.subtest(section, fail_line)) == "PASS"


def judge(tree, new, fyi_dir, out_dir, sweep):
    """Report each new failure; return how many are regressions and how many are flaky."""
    regressions = flaky = reruns = 0
    for section, t in new:
        verdict = wptfyi.verdict(wptfyi.load(fyi_dir, section).get(wptfyi.wpt_path(section, t)))
        if verdict == "chrome-fails":
            kind, why = "allowed", "say why in the PR"
        elif reruns >= MAX_RERUNS:
            kind, why = "REGRESSION", f"not rerun alone (over {MAX_RERUNS} new failures)"
        else:
            reruns += 1
            if passes_alone(tree, section, t, f"alone{reruns}", out_dir, sweep):
                kind, why = "FLAKY", "passes when run alone"
            else:
                kind, why = "REGRESSION", "fails when run alone"
        regressions += kind == "REGRESSION"
        flaky += kind == "FLAKY"
        print(f"  {kind:11} {display(section, t)}: {VERDICT_TEXT[verdict]}; {why}")
    return regressions, flaky


def gate(tree, sections, fyi_dir=None, out_dir=None, base_tree=None, sweep=run_sweep):
    """Print the gate report and return the exit status (see the module docstring)."""
    try:
        return _gate(os.path.realpath(tree), sections, fyi_dir, out_dir,
                     base_tree and os.path.realpath(base_tree), sweep)
    except GateError as e:
        print(f"wpt-gate: {e}")
        return 2


def _gate(tree, sections, fyi_dir, out_dir, base_tree, sweep):
    root = os.path.dirname(git(tree, "rev-parse", "--path-format=absolute", "--git-common-dir"))
    scratch = os.path.join(root, "scratch")
    base = git(tree, "merge-base", "HEAD", "origin/master")
    head = git(tree, "rev-parse", "HEAD")
    branch = git(tree, "rev-parse", "--abbrev-ref", "HEAD")
    baseline = os.path.join(scratch, "baseline-" + base[:8])
    if not fyi_dir:
        caches = sorted(glob.glob(os.path.join(scratch, "wptfyi-*")))
        if not caches:
            raise GateError(f"no wpt.fyi cache in {scratch}; pass --wptfyi")
        fyi_dir = caches[-1]
    out_dir = out_dir or os.path.join(scratch, f"gate-{branch.replace('/', '-')}-{head[:8]}")
    dirty = " + uncommitted changes" if git(tree, "status", "--porcelain", "--untracked-files=no") else ""
    print(f"wpt-gate: {branch} @ {head[:8]}{dirty}, merge-base {base[:8]}")
    print(f"  baseline {baseline}\n  sweep    {out_dir}\n  wpt.fyi  {fyi_dir}")

    missing = [s for s in sections if wptsweep.read_fails(baseline, s, "base") is None]
    if missing:
        sweep_base(base_tree, base, baseline, missing, sweep)
    diff = compare(tree, sections, baseline, out_dir, sweep)
    for title, tests in (("FIXED (FAIL->PASS)", diff.fixed),
                         ("NO LONGER RUN, was failing", diff.unrun_failing),
                         ("REGRESSION, NO LONGER RUN (was passing; skipped or removed)", diff.unrun_passing)):
        if tests:
            print(f"{title}: {len(tests)}")
            for section, t in tests:
                print(f"  {display(section, t)}")
    if diff.new:
        print(f"NEW FAILURES (PASS->FAIL): {len(diff.new)}")
    regressions, flaky = judge(tree, diff.new, fyi_dir, out_dir, sweep)
    regressions += len(diff.unrun_passing)
    if regressions:
        print(f"RESULT: FAIL, {regressions} regression(s)" + (f" and {flaky} flaky" if flaky else ""))
        return 1
    if flaky:
        print(f"RESULT: UNSTABLE, {flaky} new failure(s) pass alone; check the load and sweep again")
        return 3
    print("RESULT: PASS")
    return 0


def main(argv):
    parser = argparse.ArgumentParser(usage=__doc__)
    parser.add_argument("--base-tree")
    parser.add_argument("--wptfyi")
    parser.add_argument("--out")
    parser.add_argument("tree")
    parser.add_argument("sections", nargs="+")
    args = parser.parse_args(argv)
    sys.stdout.reconfigure(line_buffering=True)  # keep the report in step with the progress on stderr
    return gate(args.tree, args.sections, args.wptfyi, args.out, args.base_tree)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
