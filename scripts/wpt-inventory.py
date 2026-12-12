#!/usr/bin/env python3
"""wpt-inventory.py — the WPT work queue: every failing reftest with Chrome's and Edge's result.

usage: wpt-inventory.py <baseline-dir> <wptfyi-dir> <out.json> [<previous inventory.json>]

<baseline-dir> holds <section>-base-fails.txt (wpt-sweep.sh), css2 included, and may hold the
matching -out.txt files. <wptfyi-dir> is the wpt.fyi cache (see wptfyi.py). Tests listed in
pkg/visualtest/expected_failures.txt (XFAIL) are included and re-checked.

Disposition: Chrome or Edge fails the test → skip-chrome-fails; otherwise todo. A previous
inventory's ticketed:<LOU-N> and fixed:<PR> dispositions are carried over. The work is done
when no test is todo.
"""
import glob
import json
import os
import sys

import wptfyi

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


def read_xfail(path):
    """The manifest's test paths (<section>/<test>), in file order."""
    if not os.path.exists(path):
        return []
    with open(path) as f:
        return [line.split()[0] for line in f if line.strip() and not line.lstrip().startswith("#")]


def read_lines(path):
    with open(path) as f:
        return [line.strip() for line in f if line.strip()]


def build(base, fyi, prev_inventory, xfail):
    """Return the inventory for the sweep in `base`; `prev_inventory` may be None."""
    prev_inventory = prev_inventory or {"sections": {}, "tests": []}
    prev_sections = prev_inventory["sections"]
    prev = {(r["section"], r["test"]): r for r in prev_inventory["tests"]}

    tests, sections = [], {}
    for fails_file in sorted(glob.glob(os.path.join(base, "*-base-fails.txt"))):
        sec = os.path.basename(fails_file)[: -len("-base-fails.txt")]
        out_file = fails_file.replace("-fails.txt", "-out.txt")
        out_txt = open(out_file).read() if os.path.exists(out_file) else ""
        npass = out_txt.count("    --- PASS")
        louis = {t: "FAIL" for t in read_lines(fails_file)}
        louis.update({x.split("/", 1)[1]: "XFAIL" for x in xfail if x.split("/", 1)[0] == sec})
        if not out_txt and sec in prev_sections:
            # Derived baseline (fail lists only): section size is unchanged, so
            # pass = previous total - current fails (XFAIL included).
            npass = prev_sections[sec]["pass"] + prev_sections[sec]["fail"] - len(louis)
        results = wptfyi.load(fyi, sec)
        todo = skip = 0
        for t in sorted(louis):
            path = wptfyi.wpt_path(sec, t)
            result = results.get(path)
            chrome, edge = result or (None, None)
            disp = "skip-chrome-fails" if wptfyi.blink_fails(result) else "todo"
            p = prev.get((sec, t))
            if p and p["disposition"].split(":")[0] in ("ticketed", "fixed") and disp == "todo":
                disp = p["disposition"]
            if disp == "skip-chrome-fails":
                skip += 1
            elif disp == "todo":
                todo += 1
            tests.append({"section": sec, "test": t, "louis14": louis[t], "wpt_path": path,
                          "chrome": chrome or "absent", "edge": edge or "absent",
                          "disposition": disp, "campaign": sec, "area": AREA.get(sec, "?")})
        sections[sec] = {"pass": npass, "fail": len(louis), "todo": todo, "skip": skip,
                         "area": AREA.get(sec, "?")}

    # Carry forward tests that no longer fail: keep their fixed:<PR>, else mark fixed:unattributed.
    current = {(t["section"], t["test"]) for t in tests}
    for key, p in prev.items():
        if key not in current and key[0] in sections:
            p = dict(p, louis14="PASS")
            if not p["disposition"].startswith(("fixed", "false-pass")):
                p["disposition"] = "fixed:unattributed"
            tests.append(p)

    order = sorted(sections, key=lambda s: (-sections[s]["todo"],
                   -(sections[s]["fail"] / max(1, sections[s]["fail"] + sections[s]["pass"]))))
    return {"baseline": base, "wptfyi": fyi, "sections": sections, "priority": order, "tests": tests}


def report(inventory):
    sections = inventory["sections"]
    tp = sum(s["pass"] for s in sections.values())
    tf = sum(s["fail"] for s in sections.values())
    print(f"pass={tp} fail={tf} rate={100*tp/max(1,tp+tf):.1f}% "
          f"todo={sum(s['todo'] for s in sections.values())} skip={sum(s['skip'] for s in sections.values())}")
    for s in inventory["priority"]:
        v = sections[s]
        if v["fail"]:
            print(f"{s:22} {v['area']:24} pass={v['pass']:4} fail={v['fail']:4} todo={v['todo']:4} skip={v['skip']:4}")


def main(argv):
    if len(argv) not in (3, 4):
        sys.exit(__doc__)
    base, fyi, out = argv[:3]
    prev = None
    if len(argv) == 4 and os.path.exists(argv[3]):
        with open(argv[3]) as f:
            prev = json.load(f)
    inventory = build(base, fyi, prev, read_xfail(XFAIL_MANIFEST))
    with open(out, "w") as f:
        json.dump(inventory, f, indent=1)
    report(inventory)


if __name__ == "__main__":
    main(sys.argv[1:])
