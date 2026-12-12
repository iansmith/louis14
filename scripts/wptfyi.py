"""Chrome and Edge results from a cached wpt.fyi run, for wpt-inventory.py and wpt-gate.py.

The cache is a directory with one <section>.json per section (CSS2.json for css2), each the
response of
  https://wpt.fyi/api/search?run_ids=<chrome-stable>,<edge-stable>&q=/css/<section>/
"""
import functools
import json
import os

import wptsweep


def cache_name(section):
    return "CSS2" if section == "css2" else section


def wpt_path(section, fail_line):
    """The wpt.fyi path of a fail-list entry (see wpt-sweep.sh)."""
    return f"/css/{cache_name(section)}/{wptsweep.test_path(section, fail_line)}"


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
    path = os.path.join(fyi_dir, cache_name(section) + ".json")
    if not os.path.exists(path):
        return {}
    with open(path) as f:
        return {r["test"]: [_status(x) for x in r["legacy_status"]] for r in json.load(f)["results"]}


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
