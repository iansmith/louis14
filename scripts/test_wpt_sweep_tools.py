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


def load_script(name):
    spec = importlib.util.spec_from_file_location(name.replace("-", "_"), os.path.join(HERE, name + ".py"))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


inventory = load_script("wpt-inventory")
gate = None  # loaded by the Gate tests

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
        write(os.path.join(self.sweep, "css-ruby-base-out.txt"),
              "    reftest_runner_test.go:298: XFAIL: css-ruby/blink-fails.html — reason\n"
              "    reftest_runner_test.go:298: XFAIL: css-ruby/blink-passes.html — reason\n"
              "    reftest_runner_test.go:298: XFAIL: css-ruby/gone-upstream.html — reason\n")

    def audit(self, entries):
        return dict(inventory.audit_xfail(entries, self.fyi, self.sweep, "base"))

    def test_entry_blink_still_fails_is_clean(self):
        self.assertEqual(self.audit(["css-ruby/blink-fails.html"]), {})

    def test_entry_blink_now_passes_is_stale(self):
        self.assertEqual(self.audit(["css-ruby/blink-passes.html"]),
                         {"css-ruby/blink-passes.html": "blink-passes"})

    def test_entry_without_a_wptfyi_result(self):
        self.assertEqual(self.audit(["css-ruby/gone-upstream.html"]),
                         {"css-ruby/gone-upstream.html": "no-wptfyi-result"})

    def test_entry_the_sweep_never_ran(self):
        # The file is not a reftest (or does not exist), so the runner never looks the entry up.
        self.assertEqual(self.audit(["css-ruby/not-a-reftest.html"]),
                         {"css-ruby/not-a-reftest.html": "never-ran"})

    def test_every_problem_kind_has_a_message(self):
        for kind in ("blink-passes", "no-wptfyi-result", "never-ran"):
            self.assertTrue(inventory.XFAIL_PROBLEMS[kind])

    def test_never_ran_needs_the_sweep_output(self):
        # A baseline of fail lists only cannot tell whether an entry ran.
        os.remove(os.path.join(self.sweep, "css-ruby-base-out.txt"))
        self.assertEqual(self.audit(["css-ruby/not-a-reftest.html"]), {})

    def test_inventory_reads_a_sweep_by_label_and_carries_the_audit(self):
        write(os.path.join(self.sweep, "css-ruby-full1-fails.txt"), "red.html\n")
        write(os.path.join(self.sweep, "css-ruby-full1-out.txt"),
              "    --- PASS: a\n    --- FAIL: b\n    x.go:1: XFAIL: css-ruby/blink-passes.html — reason\n")
        inv = inventory.build(self.sweep, self.fyi, None, ["css-ruby/blink-passes.html"], "full1")
        self.assertEqual(inv["sections"]["css-ruby"]["pass"], 1)
        self.assertEqual([t["test"] for t in inv["tests"]], ["blink-passes.html", "red.html"])
        self.assertEqual(inv["xfail_audit"], [{"test": "css-ruby/blink-passes.html", "problem": "blink-passes"}])


class Gate(unittest.TestCase):
    """wpt-gate.py against a throwaway repository, with the sweep replaced by a stub."""

    @classmethod
    def setUpClass(cls):
        global gate
        gate = load_script("wpt-gate")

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
        self.base_fails = ["a.html"]  # what a sweep of the merge-base tree finds
        self.head_fails = ["a.html"]  # what a sweep of the branch finds
        self.fails_alone = set()
        self.sweeps = []

    def git(self, *args, tree=None):
        env = dict(os.environ, GIT_AUTHOR_NAME="t", GIT_AUTHOR_EMAIL="t@example.invalid",
                   GIT_COMMITTER_NAME="t", GIT_COMMITTER_EMAIL="t@example.invalid")
        return subprocess.run(["git", "-C", tree or self.root, *args], check=True, env=env,
                              capture_output=True, text=True).stdout.strip()

    def base_list(self, section, tests):
        write_lines(os.path.join(self.baseline, f"{section}-base-fails.txt"), tests)

    def sweep(self, tree, section, label, outdir, only=""):
        """Stands in for wpt-sweep.sh: same arguments, same two output files."""
        self.sweeps.append((tree, section, only))
        if label == "base":
            failed = self.base_fails
        else:
            # wpt-sweep.sh compares any other label with the base list in the same directory.
            self.assertTrue(os.path.exists(os.path.join(outdir, f"{section}-base-fails.txt")))
            failed = self.head_fails
            if only:
                failed = [t for t in self.fails_alone if gate.run_only(section, t) == only]
        write_lines(os.path.join(outdir, f"{section}-{label}-fails.txt"), sorted(failed))
        write_lines(os.path.join(outdir, f"{section}-{label}-out.txt"),
                    [f"    --- FAIL: {t}" for t in failed] or ["    --- PASS: x"])

    def run_gate(self, sections=("css-ruby",), base_tree=None):
        buf = io.StringIO()
        with contextlib.redirect_stdout(buf):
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

    def test_new_failure_chrome_passes_confirmed_alone_fails_the_gate(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_fails = ["a.html", "sub/c.html"]
        self.fails_alone = {"sub/c.html"}
        code, report = self.run_gate()
        self.assertEqual(code, 1, report)
        self.assertIn("css-ruby/sub/c.html", report)
        self.assertIn((self.root, "css-ruby", gate.run_only("css-ruby", "sub/c.html")), self.sweeps)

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
        self.base_list("css-ruby", ["SETUP-FAILED"])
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
        self.assertTrue(os.path.exists(os.path.join(self.baseline, "css-ruby-base-fails.txt")))

    def test_head_sweep_that_failed_to_set_up_is_an_error(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_fails = ["SETUP-FAILED"]
        code, _ = self.run_gate()
        self.assertEqual(code, 2)


class GateHelpers(unittest.TestCase):
    setUpClass = Gate.setUpClass

    def test_run_only_anchors_each_path_element(self):
        self.assertEqual(gate.run_only("css-grid", "alignment/a-1.html"), r"^alignment$/^a\-1\.html$")
        self.assertEqual(gate.run_only("css2", "TestWPTReftests/floats/f.html"), r"^floats$/^f\.html$")


if __name__ == "__main__":
    unittest.main()
