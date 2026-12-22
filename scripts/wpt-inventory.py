#!/usr/bin/env python3
"""wpt-inventory.py — the WPT work queue: every failing reftest with Chrome's result.

usage: wpt-inventory.py [--label L] <sweep-dir> <wptfyi-dir> <out.json> [<previous inventory.json>]

<sweep-dir> holds <section>-<label>-fails.txt (wpt-sweep.sh), css2 included, and may hold the
matching -out.txt files. The label defaults to "base", the one scratch/baseline-<sha>
directories use. <wptfyi-dir> is the wpt.fyi cache (see wptfyi.py).

Disposition: Chrome fails the test → skip-chrome-fails; otherwise todo. A previous
inventory's ticketed:<LOU-N> is carried over while the test fails, and its fixed:<PR> once the
test passes. A previously failing test that the sweep did not see pass (skipped, removed, or
run as an expected failure) is marked NOT-PASSING; it keeps its disposition, except that a todo
or skip-chrome-fails is judged again when wpt.fyi has a Chrome result. The work is done when no
test is todo or ticketed. The sweep must cover every section of the previous inventory.

Tests listed in pkg/visualtest/expected_failures.txt (XFAIL) are included, and the manifest is
audited: an entry is reported when Chrome now passes the test, when wpt.fyi has no
Chrome result for it, or when the sweep never ran it (which needs the -out.txt files).
"""
import argparse
import glob
import json
import os
import sys

import wptfyi
import wptsweep

AREA = {
    section: area
    for area, sections in {
        "box-tree": "css-display css-ruby css-pseudo",
        "css-values-cascade": "css-values css-variables css-cascade css-nesting css-color css-color-adjust selectors mediaqueries css-conditional css-env css-logical",
        "block-inline-frag": "css-multicol css-break css-inline css-text css-lists css-counter-styles css-hyphens css2",
        "sizing-flex-grid-tables": "css-sizing css-flexbox css-grid css-tables css-contain css-align css-box",
        "paint": "css-backgrounds css-ui css-text-decor filter-effects compositing css-masking css-images css-will-change",
        "position-scroll": "css-position css-overflow css-scrollbars css-transforms",
        "text-metrics-fonts": "css-fonts css-writing-modes",
        "animation": "css-animations css-transitions",
    }.items()
    for section in sections.split()
}

XFAIL_MANIFEST = os.path.join(
    os.path.dirname(os.path.abspath(__file__)), "..", "pkg", "visualtest", "expected_failures.txt")


# What is wrong with a manifest entry: a wptfyi.verdict() other than chrome-fails, or never-ran.
XFAIL_PROBLEMS = {
    "chrome-passes": "Chrome passes it: remove the entry and fix the test",
    "unknown": "no Chrome result on wpt.fyi: check that the test still exists upstream, or that "
               "wptfyi.MOVED_UPSTREAM covers its move to another section",
    "never-ran": "the sweep never ran it: no such reftest in the corpus",
}


def read_xfail(path):
    """The manifest's test paths (<section>/<test>), in file order."""
    if not os.path.exists(path):
        return []
    with open(path) as f:
        return wptsweep.parse_xfail(f.read())


def audit_xfail(xfail, fyi, sweep, label):
    """Return [(manifest entry, XFAIL_PROBLEMS key)] for the entries that need attention."""
    problems = []
    results = {}  # section → what the sweep ran, or None without the sweep's output
    for entry in xfail:
        sec, test = entry.split("/", 1)
        if sec not in results:
            results[sec] = wptsweep.read_results(sweep, sec, label)
        if results[sec] is not None and wptsweep.subtest(sec, test) not in results[sec]:
            problems.append((entry, "never-ran"))
        verdict = wptfyi.verdict(wptfyi.lookup(fyi, sec, test)[1])
        if verdict != "chrome-fails":
            problems.append((entry, verdict))
    return problems


def disposition(chrome):
    """The disposition of a test that does not pass and has no ticket, by Chrome's result."""
    return "skip-chrome-fails" if wptfyi.verdict(chrome) == "chrome-fails" else "todo"


def build(base, fyi, prev_inventory, xfail, label="base"):
    """Return the inventory for the sweep in `base`; `prev_inventory` may be None."""
    prev_inventory = prev_inventory or {"sections": {}, "tests": []}
    prev_sections = prev_inventory["sections"]
    prev = {(r["section"], r["test"]): r for r in prev_inventory["tests"]}

    tests, sections, ran_in = [], {}, {}
    suffix = os.path.basename(wptsweep.sweep_file(base, "", label, "fails"))
    for fails_file in sorted(glob.glob(os.path.join(base, "*" + suffix))):
        sec = os.path.basename(fails_file)[: -len(suffix)]
        fails = wptsweep.read_fails(base, sec, label)
        if fails is None:
            sys.exit(f"wpt-inventory: the sweep of {sec} failed to set up; {fails_file} is not a fail list")
        ran = ran_in[sec] = wptsweep.read_results(base, sec, label)
        npass = sum(status == "PASS" for status in (ran or {}).values())
        louis = {t: "FAIL" for t in fails}
        louis.update({x.split("/", 1)[1]: "XFAIL" for x in xfail if x.split("/", 1)[0] == sec})
        if ran is None and sec in prev_sections:
            # Derived baseline (fail lists only): section size is unchanged, so
            # pass = previous total - current fails (XFAIL included).
            npass = prev_sections[sec]["pass"] + prev_sections[sec]["fail"] - len(louis)
        todo = skip = 0
        for t in sorted(louis):
            path, chrome = wptfyi.lookup(fyi, sec, t)
            disp = disposition(chrome)
            p = prev.get((sec, t))
            if p and p["disposition"].startswith("ticketed") and disp == "todo":
                disp = p["disposition"]
            if disp == "skip-chrome-fails":
                skip += 1
            elif disp == "todo":
                todo += 1
            tests.append({"section": sec, "test": t, "louis14": louis[t], "wpt_path": path,
                          "chrome": chrome or "absent", "disposition": disp,
                          "campaign": sec, "area": AREA.get(sec, "?")})
        sections[sec] = {"pass": npass, "fail": len(louis), "todo": todo, "skip": skip,
                         "area": AREA.get(sec, "?")}

    uncovered = sorted(set(prev_sections) - set(sections))
    if uncovered:
        sys.exit(f"wpt-inventory: {base} has no {label} sweep of {' '.join(uncovered)}, which the "
                 "previous inventory covers; an inventory needs the full corpus (take a retired "
                 "section out of the previous inventory by hand)")

    # Carry forward tests that no longer fail: keep their fixed:<PR>, else mark fixed:unattributed.
    # A test the sweep did not see pass is not fixed. Rows of a section no longer swept are dropped.
    current = {(t["section"], t["test"]) for t in tests}
    for (sec, test), p in prev.items():
        if (sec, test) in current or sec not in sections:
            continue
        ran = ran_in[sec]
        if p["louis14"] == "PASS":
            not_passing = False
        elif ran is None:  # fail lists only: no news about a row that was not passing
            not_passing = p["louis14"] == "NOT-PASSING"
        else:
            not_passing = ran.get(wptsweep.subtest(sec, test)) != "PASS"
        if not_passing:
            p = dict(p, louis14="NOT-PASSING")
            path, chrome = wptfyi.lookup(fyi, sec, test)
            # Without a Chrome result (the test may be gone upstream) the old judgement stands.
            if chrome and p["disposition"] in ("todo", "skip-chrome-fails"):
                p.update(wpt_path=path, chrome=chrome, disposition=disposition(chrome))
        else:
            p = dict(p, louis14="PASS")
            if not p["disposition"].startswith(("fixed", "false-pass")):
                p["disposition"] = "fixed:unattributed"
        tests.append(p)

    order = sorted(sections, key=lambda s: (-sections[s]["todo"],
                   -(sections[s]["fail"] / max(1, sections[s]["fail"] + sections[s]["pass"]))))
    audit = [{"test": entry, "problem": kind} for entry, kind in audit_xfail(xfail, fyi, base, label)]
    return {"baseline": base, "wptfyi": fyi, "sections": sections, "priority": order, "tests": tests,
            "xfail_audit": audit}


def report(inventory):
    sections = inventory["sections"]
    tp = sum(s["pass"] for s in sections.values())
    tf = sum(s["fail"] for s in sections.values())
    ticketed = sum(t["louis14"] != "PASS" and t["disposition"].startswith("ticketed") for t in inventory["tests"])
    print(f"pass={tp} fail={tf} rate={100*tp/max(1,tp+tf):.1f}% "
          f"todo={sum(s['todo'] for s in sections.values())} ticketed={ticketed} "
          f"skip={sum(s['skip'] for s in sections.values())}")
    for s in inventory["priority"]:
        v = sections[s]
        if v["fail"]:
            print(f"{s:22} {v['area']:24} pass={v['pass']:4} fail={v['fail']:4} todo={v['todo']:4} skip={v['skip']:4}")
    not_passing = [t for t in inventory["tests"] if t["louis14"] == "NOT-PASSING"]
    if not_passing:
        print("not failing, but not seen passing either (skipped, removed, or an expected failure "
              f"when the sweep ran): {len(not_passing)}")
        for t in not_passing:
            print(f"  {t['section']}/{t['test']}: {t['disposition']}")
    if inventory["xfail_audit"]:
        print(f"expected_failures.txt: {len(inventory['xfail_audit'])} entries need attention")
        for p in inventory["xfail_audit"]:
            print(f"  {p['test']}: {XFAIL_PROBLEMS[p['problem']]}")


def main(argv):
    parser = argparse.ArgumentParser(usage=__doc__)
    parser.add_argument("--label", default="base")
    parser.add_argument("sweep_dir")
    parser.add_argument("wptfyi_dir")
    parser.add_argument("out")
    parser.add_argument("previous", nargs="?")
    args = parser.parse_args(argv)
    prev = None
    if args.previous:
        if not os.path.exists(args.previous):
            sys.exit(f"wpt-inventory: no previous inventory at {args.previous}")
        with open(args.previous) as f:
            prev = json.load(f)
    try:
        inventory = build(args.sweep_dir, args.wptfyi_dir, prev, read_xfail(XFAIL_MANIFEST), args.label)
    except wptfyi.CacheError as e:
        sys.exit(f"wpt-inventory: {e}")
    with open(args.out, "w") as f:
        json.dump(inventory, f, indent=1)
    report(inventory)


if __name__ == "__main__":
    main(sys.argv[1:])
