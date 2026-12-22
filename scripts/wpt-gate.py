#!/usr/bin/env python3
"""wpt-gate.py — gate a branch on WPT sections.

Sweeps the sections on the branch, compares each with the same section at the branch's
merge-base with origin/master, and reruns every new failure alone.

usage: wpt-gate.py [--base-tree DIR] [--wptfyi DIR] [--out DIR] <tree> <section>...

  <tree>       checkout of the branch (prepared with scripts/setup-worktree.sh)
  <section>    a directory under pkg/visualtest/testdata/wpt-css3, or css2
  --base-tree  a prepared checkout whose HEAD is the merge-base. Needed only when
               scratch/baseline-<merge-base>/ has no fail list for a section; the base sweep
               is written there, so a section is swept once per master commit.
  --wptfyi     the wpt.fyi cache (default: the newest scratch/wptfyi-* in the main tree)
  --out        where the branch's sweep goes (default: scratch/gate-<branch>-<head>)

Exit status:
  0  no new failure, or only on tests Chrome fails (listed: say why in the PR)
  1  a new failure on a test Chrome passes or has no wpt.fyi result for, which also fails alone;
     or a test that passed at the merge-base and did not run on the branch
     A test that passed and is now listed in expected_failures.txt is a new failure. A failing
     test with no pass at the merge-base (added by the branch, or skipped before) is listed
     and does not fail the gate.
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
    "chrome-fails": "Chrome fails it",
    "chrome-passes": "Chrome passes it",
    "unknown": "no Chrome result on wpt.fyi",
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


def sweep_failed(directory, section, label):
    """The error for a sweep that gave no result, with the reason wpt-sweep.sh left in its output."""
    out = wptsweep.sweep_file(directory, section, label, "out")
    reason = ""
    if os.path.exists(out):
        with open(out) as f:
            reason = "".join(line for line in f if "SWEEP FAILED" in line).strip()
    return GateError(f"the {label} sweep of {section} gave no result; see {out}" + (f"\n  {reason}" if reason else ""))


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
            f"  Check it out once (git worktree add --detach <dir> {base}; {os.path.join(HERE, 'setup-worktree.sh')} <dir>)\n"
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
            raise sweep_failed(baseline, section, "base")


# How a test's result changed between the merge-base and the branch. A result is PASS, FAIL,
# SKIP, XFAIL (failed, and listed in expected_failures.txt), None (did not run), or UNKNOWN: a
# baseline of fail lists only says nothing about a test it does not list. XPASS on the branch
# (listed, but passes) is "unlist" whatever the merge-base had.
UNKNOWN = "unknown"
CHANGES = {  # (merge-base, branch): what it is
    ("PASS", "FAIL"): "new",
    (UNKNOWN, "FAIL"): "new",
    ("PASS", "XFAIL"): "new_expected",
    ("PASS", "SKIP"): "unrun_passing",
    ("PASS", None): "unrun_passing",
    ("FAIL", "PASS"): "fixed",
    ("XFAIL", "PASS"): "fixed",
    ("FAIL", "XFAIL"): "expected",
    ("XFAIL", "FAIL"): "unlisted",
    ("SKIP", "FAIL"): "added",
    (None, "FAIL"): "added",
    ("FAIL", "SKIP"): "unrun_failing",
    ("FAIL", None): "unrun_failing",
}
# The changes that are listed without failing the gate, in report order. The others can fail
# it: "new" and "new_expected" are judged against Chrome, "unrun_passing" is a regression, and
# "unlist" leaves go test red until the entry is removed.
NOTES = {
    "fixed": "FIXED (FAIL->PASS)",
    "expected": "NOW AN EXPECTED FAILURE (was failing)",
    "unlisted": "NO LONGER AN EXPECTED FAILURE (still failing)",
    "added": "FAILING, WITH NO PASS AT THE MERGE-BASE (added, or was skipped)",
    "unrun_failing": "NO LONGER RUN (was failing)",
}


def base_results(tree, base_sha, baseline, section):
    """The merge-base's results for the section, from the baseline, and the result of a test
    they do not mention: None (it did not run), or UNKNOWN when only the fail list is usable."""
    results = wptsweep.read_results(baseline, section, "base")
    if results is not None:
        return results, None
    print("  note: the baseline has no usable test output for this section, so it is judged by its "
          "fail list alone: a test that stopped running or became an expected failure goes unnoticed")
    was = {wptsweep.subtest(section, t) for t in wptsweep.read_fails(baseline, section, "base")}
    try:
        manifest = git(tree, "show", f"{base_sha}:pkg/visualtest/expected_failures.txt")
    except GateError:
        manifest = ""
    listed = {wptsweep.CSS3_SUITE + path for path in wptsweep.parse_xfail(manifest)
              if path.startswith(section + "/")}
    return {**{name: "XFAIL" for name in listed}, **{name: "FAIL" for name in was}}, UNKNOWN


def compare(tree, sections, base_sha, baseline, out_dir, sweep):
    """Sweep each section on the branch; return {change: [(section, fail-list entry)]}."""
    changes = collections.defaultdict(list)
    for section in sections:
        print(f"wpt-gate: sweeping {section}", file=sys.stderr)
        sweep_fresh(sweep, tree, section, "head", out_dir)
        now = wptsweep.read_fails(out_dir, section, "head")
        head = wptsweep.read_results(out_dir, section, "head")
        if now is None or head is None:
            raise sweep_failed(out_dir, section, "head")
        was = wptsweep.read_fails(baseline, section, "base")
        print(f"{section}: failing {len(was)} at the merge-base, {len(now)} on the branch")
        base, unmentioned = base_results(tree, base_sha, baseline, section)
        for name in sorted(set(base) | set(head)):
            at_head = head.get(name)
            change = "unlist" if at_head == "XPASS" else CHANGES.get((base.get(name, unmentioned), at_head))
            if change:
                changes[change].append((section, wptsweep.fail_line(section, name)))
    return changes


def passes_alone(tree, section, fail_line, label, out_dir, sweep):
    sweep_fresh(sweep, tree, section, label, out_dir, run_only(section, fail_line))
    results = wptsweep.read_results(out_dir, section, label) or {}
    return results.get(wptsweep.subtest(section, fail_line)) == "PASS"


def judge(tree, changes, fyi_dir, out_dir, sweep):
    """Report each new failure; return how many are regressions and how many are flaky."""
    regressions = flaky = reruns = 0
    new = [(s, t, False) for s, t in changes["new"]] + [(s, t, True) for s, t in changes["new_expected"]]
    for section, t, expected in new:
        verdict = wptfyi.verdict(wptfyi.lookup(fyi_dir, section, t)[1])
        if verdict == "chrome-fails":
            kind, why = "allowed", "say why in the PR"
        elif expected:  # rerun alone it would be an expected failure again
            kind, why = "REGRESSION", "passed at the merge-base, now listed in expected_failures.txt"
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
    for change, kind, why in (
            ("unrun_passing", "REGRESSION", "passed at the merge-base, did not run on the branch (skipped or removed)"),
            ("unlist", "UNLIST", "passes, but is listed in expected_failures.txt: remove the entry")):
        for section, t in changes[change]:
            regressions += 1
            print(f"  {kind:11} {display(section, t)}: {why}")
    return regressions, flaky


def gate(tree, sections, fyi_dir=None, out_dir=None, base_tree=None, sweep=run_sweep):
    """Print the gate report and return the exit status (see the module docstring)."""
    try:
        return _gate(os.path.realpath(tree), sections, fyi_dir, out_dir,
                     base_tree and os.path.realpath(base_tree), sweep)
    except (GateError, wptfyi.CacheError) as e:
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
    wptfyi.check(fyi_dir, sections)

    missing = [s for s in sections if wptsweep.read_fails(baseline, s, "base") is None]
    if missing:
        sweep_base(base_tree, base, baseline, missing, sweep)
    changes = compare(tree, sections, base, baseline, out_dir, sweep)
    for change, title in NOTES.items():
        if changes[change]:
            print(f"{title}: {len(changes[change])}")
            for section, t in changes[change]:
                print(f"  {display(section, t)}")
    judged = sum(len(changes[c]) for c in ("new", "new_expected", "unrun_passing", "unlist"))
    if judged:
        print(f"TO RESOLVE BEFORE MERGING, UNLESS ALLOWED: {judged}")
    blocking, flaky = judge(tree, changes, fyi_dir, out_dir, sweep)
    if blocking:
        print(f"RESULT: FAIL, {blocking} to resolve" + (f" and {flaky} flaky" if flaky else ""))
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
