#!/usr/bin/env python3
"""Full-corpus merge check for the parity run (orchestrator only, not in the repo).

  merge_check.py prepare <pr-branch> <tree>   detached worktree at origin/master + merge of origin/<pr-branch>
  merge_check.py run <tree> <outdir>          sweep the whole corpus, judge it with wpt-gate.py's rules
  merge_check.py scope <outdir>               how many of the 505 pass in that sweep
  merge_check.py promote <tree> <outdir>      after the merge: make the sweep the new master's baseline
"""
import concurrent.futures, fcntl, glob, importlib.util, json, os, re, shutil, subprocess, sys, time
ROOT = os.path.expanduser("~/louis14")
SCOPE = ROOT + "/docs/plan-2026-12-22/scope.json"
sys.path.insert(0, ROOT + "/scripts")
import wptsweep
spec = importlib.util.spec_from_file_location("wpt_gate", ROOT + "/scripts/wpt-gate.py")
g = importlib.util.module_from_spec(spec); spec.loader.exec_module(g)
sh = lambda *a, **k: subprocess.run(a, check=True, **k)

def baseline(tree):
    return f"{ROOT}/scratch/baseline-{g.git(tree, 'merge-base', 'HEAD', 'origin/master')[:8]}"

def sections(d, label):
    suffix = f"-{label}-fails.txt"
    return sorted(os.path.basename(p)[:-len(suffix)] for p in glob.glob(f"{d}/*{suffix}"))

def prepare(branch, tree):
    sh("git", "-C", ROOT, "fetch", "-q", "origin")
    sh("git", "-C", ROOT, "worktree", "add", "--detach", tree, "origin/master")
    sh("git", "-C", tree, "merge", "--no-ff", "--no-edit", "origin/" + branch)
    sh("bash", tree + "/scripts/setup-worktree.sh", tree)

NOT_SECTIONS = {"fonts", "images", "media", "reference", "support", "resources", "common", "CSS2", "dom"}

def full_sweep(tree, out, base):
    """wpt-full-sweep.sh's sections, each with wpt-sweep.sh, JOBS (6) at once, longest first.
    A section is one single-threaded process. One full sweep at a time (lock); a section
    starts only while the 1-minute load is below 16. Lanes keep wpt-sweep-gate.sh's own slots."""
    os.makedirs(out, exist_ok=True)
    root = tree + "/pkg/visualtest/testdata/wpt-css3"
    wide = subprocess.run(["bash", tree + "/scripts/wpt-wide-sweep.sh", "--list"],
                          check=True, capture_output=True, text=True).stdout.split()
    secs = {d for d in os.listdir(root) if not d.startswith(".")} - NOT_SECTIONS | set(wide)
    def last_time(s):
        try:
            t = re.findall(r"visualtest\s+([0-9.]+)s", open(wptsweep.sweep_file(base, s, "base", "out"), errors="replace").read())
            return float(t[-1])
        except (OSError, IndexError):
            return 1e9
    def one(s):
        while os.getloadavg()[0] >= 16:
            time.sleep(5)
        r = subprocess.run(["bash", tree + "/scripts/wpt-sweep.sh", tree, s, "head", out], capture_output=True, text=True)
        lines = [l for l in r.stdout.splitlines() if "pass=" in l or "FAILED" in l]
        print("\n".join(lines) or f"{s} head: SWEEP FAILED: exit {r.returncode}", flush=True)
    with open(os.path.expanduser("~/lane-scratch/plan-2026-12-22/full-sweep.lock"), "w") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        with concurrent.futures.ThreadPoolExecutor(int(os.environ.get("JOBS", 6))) as pool:
            list(pool.map(one, sorted(secs, key=last_time, reverse=True)))

def run(tree, out):
    base = baseline(tree)
    secs = sections(base, "base")
    if not secs:
        sys.exit(f"no baseline at {base}")
    full_sweep(tree, out, base)
    if extra := set(sections(out, "head")) ^ set(secs):
        sys.exit(f"sections differ from the baseline: {sorted(extra)}")
    def sweep(t, section, label, outdir, only=""):
        if label != "head":
            return g.run_sweep(t, section, label, outdir, only)
        for kind in ("fails", "out"):
            shutil.copy(wptsweep.sweep_file(out, section, "head", kind), outdir)
    judged = out + "/judged"; os.makedirs(judged, exist_ok=True)
    rc = g.gate(tree, secs, out_dir=judged, sweep=sweep)
    scope(out)
    return rc

def scope(out):
    label = "head" if sections(out, "head") else "base"
    ok, res = 0, {}
    for t in json.load(open(SCOPE)):
        s = t["section"]
        if s not in res:
            res[s] = wptsweep.read_results(out, s, label) or {}
        ok += res[s].get(wptsweep.subtest(s, t["test"])) in ("PASS", "XPASS")
    print(f"SCOPE: {ok} of 505 pass")

def promote(tree, out):
    sh("git", "-C", ROOT, "fetch", "-q", "origin")
    if g.git(tree, "rev-parse", "HEAD^{tree}") != g.git(ROOT, "rev-parse", "origin/master^{tree}"):
        sys.exit("master is not the tree that was swept")
    d = f"{ROOT}/scratch/baseline-{g.git(ROOT, 'rev-parse', 'origin/master')[:8]}"
    os.makedirs(d)
    for s in sections(out, "head"):
        for kind in ("fails", "out"):
            shutil.copy(wptsweep.sweep_file(out, s, "head", kind), wptsweep.sweep_file(d, s, "base", kind))
    print(d)

if __name__ == "__main__":
    sys.exit({"prepare": prepare, "run": run, "scope": scope, "promote": promote}[sys.argv[1]](*sys.argv[2:]))
