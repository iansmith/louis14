#!/usr/bin/env python3
"""Unit tests for wptfyi.py, wpt-inventory.py and wpt-gate.py. Run: python3 scripts/test_wpt_sweep_tools.py"""

import contextlib
import importlib.util
import io
import json
import os
import subprocess
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
sys.dont_write_bytecode = True

import wptfyi  # noqa: E402
import wptsweep  # noqa: E402


def load_script(name):
    spec = importlib.util.spec_from_file_location(name.replace("-", "_"), os.path.join(HERE, name + ".py"))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


inventory = load_script("wpt-inventory")
gate = load_script("wpt-gate")

FYI_PASS, FYI_FAIL = "P", "F"  # wpt.fyi status codes


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write(text)


def write_lines(path, lines):
    write(path, "".join(line + "\n" for line in lines))


def write_fyi(fyi_dir, section, results):
    """results: {test path inside the section: (chrome status, edge status)}."""
    rows = [{"test": wptfyi.wpt_path(section, test),
             "legacy_status": [{"passes": 0, "total": 0, "status": s} for s in statuses]}
            for test, statuses in results.items()]
    write(os.path.join(fyi_dir, wptfyi.cache_name(section) + ".json"), json.dumps({"results": rows}))


class WptFyi(unittest.TestCase):
    def test_css2_fail_list_entry_maps_to_its_upstream_path(self):
        # A CSS2 fail-list line is the full subtest name; wpt.fyi knows the test by its path.
        self.assertEqual(wptfyi.wpt_path("css2", "TestWPTReftests/floats/float-root.html"),
                         "/css/CSS2/floats/float-root.html")
        self.assertEqual(wptfyi.wpt_path("css-grid", "alignment/a.html"), "/css/css-grid/alignment/a.html")

    def test_verdict(self):
        self.assertEqual(wptfyi.verdict(["PASS", "PASS"]), "chrome-passes")
        self.assertEqual(wptfyi.verdict(["PASS", None]), "chrome-passes")
        self.assertEqual(wptfyi.verdict(["FAIL:F", "PASS"]), "chrome-fails")
        self.assertEqual(wptfyi.verdict(["PASS", "FAIL:F"]), "chrome-fails")
        self.assertEqual(wptfyi.verdict([None, None]), "unknown")
        self.assertEqual(wptfyi.verdict(None), "unknown")


class XfailAudit(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.sweep = os.path.join(self.tmp.name, "sweep")
        self.fyi = os.path.join(self.tmp.name, "fyi")
        write_fyi(self.fyi, "css-ruby", {
            "blink-fails.html": (FYI_FAIL, FYI_FAIL),
            "blink-passes.html": (FYI_PASS, FYI_PASS),
            "not-a-reftest.html": (FYI_FAIL, FYI_FAIL),
        })
        write(os.path.join(self.sweep, "css-ruby-base-fails.txt"), "")
        # An expected failure the sweep ran is reported as a passing subtest.
        write_lines(os.path.join(self.sweep, "css-ruby-base-out.txt"),
                    [f"    --- PASS: TestWPTCSS3Reftests/css-ruby/{t} (0.01s)"
                     for t in ("blink-fails.html", "blink-passes.html", "gone-upstream.html")])

    def audit(self, entries):
        return dict(inventory.audit_xfail(entries, self.fyi, self.sweep, "base"))

    def test_entry_blink_still_fails_is_clean(self):
        self.assertEqual(self.audit(["css-ruby/blink-fails.html"]), {})

    def test_entry_blink_now_passes_is_stale(self):
        self.assertEqual(self.audit(["css-ruby/blink-passes.html"]),
                         {"css-ruby/blink-passes.html": "chrome-passes"})

    def test_entry_without_a_wptfyi_result(self):
        self.assertEqual(self.audit(["css-ruby/gone-upstream.html"]),
                         {"css-ruby/gone-upstream.html": "unknown"})

    def test_entry_the_sweep_never_ran(self):
        # The file is not a reftest (or does not exist), so the runner never looks the entry up.
        self.assertEqual(self.audit(["css-ruby/not-a-reftest.html"]),
                         {"css-ruby/not-a-reftest.html": "never-ran"})

    def test_every_problem_kind_has_a_message(self):
        for kind in ("chrome-passes", "unknown", "never-ran"):
            self.assertTrue(inventory.XFAIL_PROBLEMS[kind])

    def test_never_ran_needs_the_sweep_output(self):
        # A baseline of fail lists only cannot tell whether an entry ran.
        os.remove(os.path.join(self.sweep, "css-ruby-base-out.txt"))
        self.assertEqual(self.audit(["css-ruby/not-a-reftest.html"]), {})

    def test_inventory_refuses_a_sweep_that_failed_to_set_up(self):
        write_lines(os.path.join(self.sweep, "css-ruby-base-fails.txt"), [wptsweep.SETUP_FAILED])
        with self.assertRaises(SystemExit):
            inventory.build(self.sweep, self.fyi, None, [], "base")

    def previous(self, tests, sections=("css-ruby",)):
        return {"sections": {s: {"pass": 1, "fail": 1, "todo": 0, "skip": 0, "area": "box-tree"} for s in sections},
                "tests": [{"section": "css-ruby", "test": t, "louis14": louis14, "disposition": d}
                          for t, (louis14, d) in tests.items()]}

    def test_a_fixed_test_that_fails_again_returns_to_the_queue(self):
        write_lines(os.path.join(self.sweep, "css-ruby-base-fails.txt"), ["again.html", "ticketed.html"])
        prev = self.previous({"again.html": ("PASS", "fixed:#12"), "ticketed.html": ("FAIL", "ticketed:LOU-1")})
        inv = inventory.build(self.sweep, self.fyi, prev, [], "base")
        self.assertEqual({t["test"]: t["disposition"] for t in inv["tests"]},
                         {"again.html": "todo", "ticketed.html": "ticketed:LOU-1"})
        self.assertEqual(inv["sections"]["css-ruby"]["todo"], 1)

    def test_inventory_refuses_a_sweep_that_lacks_a_section_of_the_previous_inventory(self):
        # wpt-gate.py leaves baselines that hold a few sections; an inventory of one would
        # drop every other section's tickets.
        prev = self.previous({}, sections=("css-ruby", "css-grid"))
        with self.assertRaises(SystemExit):
            inventory.build(self.sweep, self.fyi, prev, [], "base")

    def test_inventory_reads_a_sweep_by_label_and_carries_the_audit(self):
        write(os.path.join(self.sweep, "css-ruby-full1-fails.txt"), "red.html\n")
        write_lines(os.path.join(self.sweep, "css-ruby-full1-out.txt"),
                    ["    --- PASS: TestWPTCSS3Reftests/css-ruby/blink-passes.html (0.01s)",
                     "    --- FAIL: TestWPTCSS3Reftests/css-ruby/red.html (0.01s)"])
        inv = inventory.build(self.sweep, self.fyi, None, ["css-ruby/blink-passes.html"], "full1")
        self.assertEqual(inv["sections"]["css-ruby"]["pass"], 1)
        self.assertEqual([t["test"] for t in inv["tests"]], ["blink-passes.html", "red.html"])
        self.assertEqual(inv["xfail_audit"], [{"test": "css-ruby/blink-passes.html", "problem": "chrome-passes"}])


class Gate(unittest.TestCase):
    """wpt-gate.py against a throwaway repository, with the sweep replaced by a stub."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = os.path.realpath(os.path.join(self.tmp.name, "repo"))
        os.makedirs(self.root)
        self.git("init", "-q", "-b", "master")
        self.git("commit", "-q", "--allow-empty", "-m", "base")
        self.base = self.git("rev-parse", "HEAD")
        self.git("update-ref", "refs/remotes/origin/master", self.base)
        self.git("checkout", "-q", "-b", "fix/thing")
        self.git("commit", "-q", "--allow-empty", "-m", "change")
        self.fyi = os.path.join(self.root, "scratch", "wptfyi-2026-01-01")
        write_fyi(self.fyi, "css-ruby", {
            "a.html": (FYI_PASS, FYI_PASS), "b.html": (FYI_PASS, FYI_PASS), "sub/c.html": (FYI_PASS, FYI_PASS),
            "blink-fails.html": (FYI_FAIL, FYI_FAIL),
        })
        self.baseline = os.path.join(self.root, "scratch", "baseline-" + self.base[:8])
        self.out = os.path.join(self.root, "scratch", "gate-out")
        self.tests = ["a.html", "b.html", "sub/c.html", "blink-fails.html", "local-only.html"]
        self.base_fails = ["a.html"]  # what a sweep of the merge-base tree finds
        self.head_fails = ["a.html"]  # what a sweep of the branch finds
        self.head_skips = []
        self.fails_alone = set()
        self.sweeps = []

    def git(self, *args, tree=None):
        env = dict(os.environ, GIT_AUTHOR_NAME="t", GIT_AUTHOR_EMAIL="t@example.invalid",
                   GIT_COMMITTER_NAME="t", GIT_COMMITTER_EMAIL="t@example.invalid")
        return subprocess.run(["git", "-C", tree or self.root, *args], check=True, env=env,
                              capture_output=True, text=True).stdout.strip()

    def base_list(self, section, tests):
        """Leave a base sweep of the section in the baseline directory."""
        self.base_fails = tests
        self.write_sweep(self.baseline, section, "base", tests, [])

    def write_sweep(self, outdir, section, label, failed, skipped, ran=None):
        """The two files wpt-sweep.sh writes."""
        ran = self.tests if ran is None else ran
        write_lines(wptsweep.sweep_file(outdir, section, label, "fails"), sorted(failed))
        if wptsweep.SETUP_FAILED in failed:
            return
        status = {t: "FAIL" if t in failed else "SKIP" if t in skipped else "PASS" for t in ran}
        write_lines(wptsweep.sweep_file(outdir, section, label, "out"),
                    [f"    --- {st}: {wptsweep.subtest(section, t)} (0.01s)" for t, st in status.items()])

    def sweep(self, tree, section, label, outdir, only=""):
        """Stands in for wpt-sweep.sh: same arguments, same two output files."""
        self.sweeps.append((tree, section, only))
        if label == "base":
            self.write_sweep(outdir, section, label, self.base_fails, [])
        elif only:
            ran = [t for t in self.tests if gate.run_only(section, t) == only]
            self.write_sweep(outdir, section, label, [t for t in ran if t in self.fails_alone], [], ran)
        else:
            self.write_sweep(outdir, section, label, self.head_fails, self.head_skips)

    def run_gate(self, sections=("css-ruby",), base_tree=None):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf), contextlib.redirect_stderr(io.StringIO()):
            code = gate.gate(self.root, list(sections), fyi_dir=self.fyi, out_dir=self.out,
                             base_tree=base_tree, sweep=self.sweep)
        return code, buf.getvalue()

    def test_no_change_passes(self):
        self.base_list("css-ruby", ["a.html"])
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)
        self.assertEqual(self.sweeps, [(self.root, "css-ruby", "")])

    def test_fixed_tests_are_listed(self):
        self.base_list("css-ruby", ["a.html", "b.html"])
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)
        self.assertIn("css-ruby/b.html", report)

    def test_a_passing_test_that_stops_running_is_a_regression(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_skips = ["b.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 1, report)
        self.assertIn("css-ruby/b.html", report)

    def test_a_failing_test_that_stops_running_is_not_fixed(self):
        self.base_list("css-ruby", ["a.html", "b.html"])
        self.head_skips = ["b.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)
        self.assertNotIn("FIXED", report)
        self.assertIn("css-ruby/b.html", report)

    def test_results_left_by_an_earlier_run_are_not_reused(self):
        self.base_list("css-ruby", ["a.html"])
        self.write_sweep(self.out, "css-ruby", "head", ["a.html"], [])
        self.sweep = lambda *args: None  # the sweep never starts
        code, _ = self.run_gate()
        self.assertEqual(code, 2)

    def test_new_failure_chrome_passes_confirmed_alone_fails_the_gate(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_fails = ["a.html", "sub/c.html"]
        self.fails_alone = {"sub/c.html"}
        code, report = self.run_gate()
        self.assertEqual(code, 1, report)
        self.assertIn("css-ruby/sub/c.html", report)
        self.assertIn((self.root, "css-ruby", gate.run_only("css-ruby", "sub/c.html")), self.sweeps)

    def test_a_burst_of_new_failures_is_not_rerun(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_fails = ["a.html", "b.html", "sub/c.html"]
        limit, gate.MAX_RERUNS = gate.MAX_RERUNS, 1
        self.addCleanup(setattr, gate, "MAX_RERUNS", limit)
        code, report = self.run_gate()
        self.assertEqual(code, 1, report)
        self.assertEqual(len(self.sweeps), 2, "the section sweep and one rerun")

    def test_new_failure_that_passes_alone_is_reported_as_flaky(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_fails = ["a.html", "b.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 3, report)
        self.assertIn("css-ruby/b.html", report)

    def test_new_failure_blink_also_fails_does_not_fail_the_gate(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_fails = ["a.html", "blink-fails.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)
        self.assertIn("css-ruby/blink-fails.html", report)
        self.assertEqual(len(self.sweeps), 1, "a test Blink fails is not rerun")

    def test_new_failure_unknown_to_wptfyi_fails_the_gate(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_fails = ["a.html", "local-only.html"]
        self.fails_alone = {"local-only.html"}
        code, report = self.run_gate()
        self.assertEqual(code, 1, report)

    def test_missing_base_list_needs_a_base_tree(self):
        code, report = self.run_gate()
        self.assertEqual(code, 2, report)
        self.assertIn("css-ruby", report)
        self.assertIn(self.base, report)
        self.assertEqual(self.sweeps, [])

    def test_invalid_base_list_counts_as_missing(self):
        self.base_list("css-ruby", [wptsweep.SETUP_FAILED])
        code, _ = self.run_gate()
        self.assertEqual(code, 2)

    def test_base_tree_must_be_at_the_merge_base(self):
        other = os.path.join(self.tmp.name, "other")
        self.git("worktree", "add", "-q", "--detach", other, "HEAD")
        code, report = self.run_gate(base_tree=other)
        self.assertEqual(code, 2, report)
        self.assertEqual(self.sweeps, [])

    def test_base_tree_at_the_merge_base_is_swept_into_the_baseline(self):
        base_tree = os.path.realpath(os.path.join(self.tmp.name, "base"))
        self.git("worktree", "add", "-q", "--detach", base_tree, self.base)
        code, report = self.run_gate(base_tree=base_tree)
        self.assertEqual(code, 0, report)
        self.assertEqual(self.sweeps[0], (base_tree, "css-ruby", ""))
        self.assertEqual(wptsweep.read_fails(self.baseline, "css-ruby", "base"), {"a.html"})

    def test_head_sweep_that_failed_to_set_up_is_an_error(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_fails = [wptsweep.SETUP_FAILED]
        code, _ = self.run_gate()
        self.assertEqual(code, 2)


class GateHelpers(unittest.TestCase):
    def test_a_rerun_that_selects_nothing_does_not_count_as_passing(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        results = os.path.join(tmp.name, "out")
        def sweep(tree, section, label, outdir, only):
            write_lines(wptsweep.sweep_file(outdir, section, label, "fails"), [])
            write_lines(wptsweep.sweep_file(outdir, section, label, "out"), ["testing: warning: no tests to run"])

        self.assertFalse(gate.passes_alone("tree", "css-ruby", "a.html", "alone1", results, sweep))

    def test_run_only_anchors_each_path_element(self):
        self.assertEqual(gate.run_only("css-grid", "alignment/a-1.html"), r"^alignment$/^a\-1\.html$")
        self.assertEqual(gate.run_only("css2", "TestWPTReftests/floats/f.html"), r"^floats$/^f\.html$")


if __name__ == "__main__":
    unittest.main()
