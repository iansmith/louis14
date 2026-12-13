"""Chrome and Edge results from a cached wpt.fyi run, for wpt-inventory.py and wpt-gate.py.

The cache is a directory with one <section>.json per section (CSS2.json for css2), each the
response of
  https://wpt.fyi/api/search?run_ids=<chrome-stable>,<edge-stable>&q=/css/<section>/
It also needs a file for every section MOVED_UPSTREAM names, which the corpus may not have;
lookup() exits without one.
"""
import functools
import json
import os
import sys

import wptsweep


def cache_name(section):
    return "CSS2" if section == "css2" else section


def _cache_file(fyi_dir, section):
    return os.path.join(fyi_dir, cache_name(section) + ".json")


def wpt_path(section, fail_line):
    """The wpt.fyi path of a fail-list entry (see wpt-sweep.sh)."""
    return f"/css/{cache_name(section)}/{wptsweep.test_path(section, fail_line)}"


# Sections upstream moved tests out of after the corpus was imported, and the section they
# went to; a moved test keeps its path inside the section. wpt.fyi knows it by the new path.
MOVED_UPSTREAM = {
    "css-ui": "css-overflow",  # the text-overflow tests: wpt d90036ed5d, 2026-08-28
    "css-backgrounds": "css-borders",  # the border tests: wpt ba2d44ace3, 2026-11-14
}


def _status(legacy):
    st = legacy.get("status", "")
    if st == "":
        return None
    if st == "P" or (st == "O" and legacy.get("passes") == legacy.get("total")):
        return "PASS"
    return "FAIL:" + st


@functools.lru_cache(maxsize=None)
def load(fyi_dir, section):
    """Return {wpt path: [chrome, edge]} for a section; empty when the cache has no file for it.

    Each result is "PASS", "FAIL:<wpt.fyi status>", or None when that browser has no result.
    """
    path = _cache_file(fyi_dir, section)
    if not os.path.exists(path):
        return {}
    with open(path) as f:
        return {r["test"]: [_status(x) for x in r["legacy_status"]] for r in json.load(f)["results"]}


def lookup(fyi_dir, section, fail_line):
    """Return (wpt.fyi path, load() value) for a fail-list entry; the value is None without a row.

    A test with no row in its own section is looked up in the section upstream moved it to.
    """
    path = wpt_path(section, fail_line)
    result = load(fyi_dir, section).get(path)
    moved_to = MOVED_UPSTREAM.get(section)
    if result is None and moved_to:
        if not os.path.exists(_cache_file(fyi_dir, moved_to)):
            sys.exit(f"wptfyi: {fyi_dir} has no {cache_name(moved_to)}.json, the section upstream "
                     f"moved tests of {section} to; fetch it like the other sections")
        moved_path = wpt_path(moved_to, fail_line)
        moved = load(fyi_dir, moved_to).get(moved_path)
        if moved is not None:
            return moved_path, moved
    return path, result


def blink_fails(result):
    """True when Chrome or Edge has a non-passing result; `result` is a load() value or None."""
    return any(r and r != "PASS" for r in result or ())


def verdict(result):
    """Classify a load() value (None when wpt.fyi has no row for the test).

    "chrome-fails": Chrome or Edge fails it, so Blink does and it is not ours to fix.
    "unknown": neither browser has a result.
    "chrome-passes": neither fails it and at least one has a result.
    """
    if blink_fails(result):
        return "chrome-fails"
    return "chrome-passes" if result and any(result) else "unknown"
