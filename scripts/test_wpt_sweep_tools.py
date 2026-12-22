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

FYI_PASS, FYI_FAIL, FYI_NONE = "P", "F", ""  # wpt.fyi status codes


def write(path, text):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, "w") as f:
        f.write(text)


def write_lines(path, lines):
    write(path, "".join(line + "\n" for line in lines))


def result_line(section, test, status):
    """One test's result as `go test -v` prints it."""
    return f"    --- {status}: {wptsweep.subtest(section, test)} (0.01s)"


def xfail_line(section, test):
    """The runner's log line for an expected failure, which it then reports as PASS."""
    return f"    x_test.go:1: XFAIL: {section}/{test} — reason"


def unexpected_pass_line(section, test):
    """The runner's error for a listed test that passes; it then reports the test as FAIL."""
    return f'    x_test.go:1: UNEXPECTED PASS: "{section}/{test}" is listed in expected_failures.txt but now passes'


def write_fyi(fyi_dir, section, results, browsers=("chrome", "edge")):
    """results: {test path inside the section: a status for each of the browsers}."""
    rows = [{"test": wptfyi.wpt_path(section, test),
             "legacy_status": [{"passes": 0, "total": 0, "status": s} for s in statuses]}
            for test, statuses in results.items()]
    write(os.path.join(fyi_dir, wptfyi.cache_name(section) + ".json"), json.dumps(
        {"runs": [{"browser_name": b} for b in browsers], "results": rows}))


class WptFyi(unittest.TestCase):
    def test_css2_fail_list_entry_maps_to_its_upstream_path(self):
        # A CSS2 fail-list line is the full subtest name; wpt.fyi knows the test by its path.
        self.assertEqual(wptfyi.wpt_path("css2", "TestWPTReftests/floats/float-root.html"),
                         "/css/CSS2/floats/float-root.html")
        self.assertEqual(wptfyi.wpt_path("css-grid", "alignment/a.html"), "/css/css-grid/alignment/a.html")

    def test_verdict(self):
        self.assertEqual(wptfyi.verdict("PASS"), "chrome-passes")
        self.assertEqual(wptfyi.verdict("FAIL:F"), "chrome-fails")
        self.assertEqual(wptfyi.verdict(None), "unknown")

    def test_only_chromes_result_is_read(self):
        with tempfile.TemporaryDirectory() as fyi:
            write_fyi(fyi, "css-grid", {"edge-fails.html": (FYI_PASS, FYI_FAIL),
                                        "edge-passes.html": (FYI_FAIL, FYI_PASS),
                                        "no-chrome.html": (FYI_NONE, FYI_PASS)})
            want = {"edge-fails.html": "PASS", "edge-passes.html": "FAIL:F", "no-chrome.html": None}
            self.assertEqual({t: wptfyi.lookup(fyi, "css-grid", t)[1] for t in want}, want)

    def test_chromes_column_is_found_by_its_run(self):
        with tempfile.TemporaryDirectory() as fyi:
            write_fyi(fyi, "css-grid", {"edge-fails.html": (FYI_FAIL, FYI_PASS)}, browsers=("edge", "chrome"))
            self.assertEqual(wptfyi.lookup(fyi, "css-grid", "edge-fails.html")[1], "PASS")

    def test_a_cache_without_a_chrome_run_is_an_error(self):
        with tempfile.TemporaryDirectory() as fyi:
            write_fyi(fyi, "css-grid", {"a.html": (FYI_FAIL,)}, browsers=("edge",))
            with self.assertRaises(wptfyi.CacheError):
                wptfyi.check(fyi, ["css-grid"])

    def test_a_test_upstream_moved_is_found_in_its_new_section(self):
        # Upstream moved the text-overflow tests from css-ui to css-overflow; the corpus keeps
        # them in css-ui, and wpt.fyi has their results under css-overflow only.
        with tempfile.TemporaryDirectory() as fyi:
            write_fyi(fyi, "css-ui", {"text-overflow-stayed.html": (FYI_PASS, FYI_PASS),
                                      "text-overflow-no-chrome.html": (FYI_NONE, FYI_PASS)})
            write_fyi(fyi, "css-overflow", {"text-overflow-moved.html": (FYI_PASS, FYI_FAIL),
                                            "text-overflow-no-chrome.html": (FYI_FAIL, FYI_PASS),
                                            "text-overflow-stayed.html": (FYI_FAIL, FYI_FAIL),
                                            "clip-001.html": (FYI_FAIL, FYI_FAIL)})
            self.assertEqual(wptfyi.lookup(fyi, "css-ui", "text-overflow-moved.html"),
                             ("/css/css-overflow/text-overflow-moved.html", "PASS"))
            # So is one whose old row has no Chrome result.
            self.assertEqual(wptfyi.lookup(fyi, "css-ui", "text-overflow-no-chrome.html"),
                             ("/css/css-overflow/text-overflow-no-chrome.html", "FAIL:F"))
            # A result in the test's own section wins over a same-named test elsewhere.
            self.assertEqual(wptfyi.lookup(fyi, "css-ui", "text-overflow-stayed.html"),
                             ("/css/css-ui/text-overflow-stayed.html", "PASS"))
            self.assertEqual(wptfyi.lookup(fyi, "css-ui", "text-overflow-local.html"),
                             ("/css/css-ui/text-overflow-local.html", None))
            # Only the tests upstream moved are followed: a test of our own that shares its
            # name with an unrelated css-overflow test has no Chrome result.
            self.assertEqual(wptfyi.lookup(fyi, "css-ui", "clip-001.html"), ("/css/css-ui/clip-001.html", None))
            # Only the listed moves are followed.
            self.assertEqual(wptfyi.lookup(fyi, "css-overflow", "text-overflow-stayed.html")[0],
                             "/css/css-overflow/text-overflow-stayed.html")
            self.assertEqual(wptfyi.lookup(fyi, "css-grid", "text-overflow-moved.html"),
                             ("/css/css-grid/text-overflow-moved.html", None))

    def test_a_cache_without_the_section_tests_moved_to_is_an_error(self):
        # Without css-overflow.json every moved test would read as having no Chrome result.
        with tempfile.TemporaryDirectory() as fyi:
            write_fyi(fyi, "css-ui", {"text-overflow-stayed.html": (FYI_PASS, FYI_PASS)})
            with self.assertRaises(wptfyi.CacheError):
                wptfyi.check(fyi, ["css-grid", "css-ui"])
            with self.assertRaises(wptfyi.CacheError):
                wptfyi.lookup(fyi, "css-ui", "text-overflow-moved.html")
            wptfyi.check(fyi, ["css-grid"])
            write_fyi(fyi, "css-overflow", {})
            wptfyi.check(fyi, ["css-grid", "css-ui"])


class XfailAudit(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.sweep = os.path.join(self.tmp.name, "sweep")
        self.fyi = os.path.join(self.tmp.name, "fyi")
        write_fyi(self.fyi, "css-ruby", {
            "chrome-fails.html": (FYI_FAIL, FYI_FAIL),
            "chrome-passes.html": (FYI_PASS, FYI_PASS),
            "edge-fails.html": (FYI_PASS, FYI_FAIL),
            "not-a-reftest.html": (FYI_FAIL, FYI_FAIL),
        })
        write(os.path.join(self.sweep, "css-ruby-base-fails.txt"), "")
        # An expected failure the sweep ran is reported as a passing subtest.
        write_lines(os.path.join(self.sweep, "css-ruby-base-out.txt"),
                    [result_line("css-ruby", t, "PASS")
                     for t in ("chrome-fails.html", "chrome-passes.html", "gone-upstream.html")])

    def audit(self, entries):
        return dict(inventory.audit_xfail(entries, self.fyi, self.sweep, "base"))

    def test_entry_chrome_still_fails_is_clean(self):
        self.assertEqual(self.audit(["css-ruby/chrome-fails.html"]), {})

    def test_entry_chrome_now_passes_is_stale(self):
        self.assertEqual(self.audit(["css-ruby/chrome-passes.html"]),
                         {"css-ruby/chrome-passes.html": "chrome-passes"})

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

    def test_a_test_upstream_moved_takes_the_result_of_its_new_section(self):
        write_fyi(self.fyi, "css-ui", {})
        write_fyi(self.fyi, "css-overflow", {"text-overflow-fails.html": (FYI_FAIL, FYI_FAIL),
                                             "text-overflow-passes.html": (FYI_PASS, FYI_PASS)})
        write_lines(os.path.join(self.sweep, "css-ui-base-fails.txt"),
                    ["text-overflow-fails.html", "text-overflow-passes.html"])
        inv = inventory.build(self.sweep, self.fyi, None, [], "base")
        self.assertEqual({t["test"]: (t["wpt_path"], t["chrome"], t["disposition"])
                          for t in inv["tests"] if t["section"] == "css-ui"},
                         {"text-overflow-fails.html":
                              ("/css/css-overflow/text-overflow-fails.html", "FAIL:F", "skip-chrome-fails"),
                          "text-overflow-passes.html":
                              ("/css/css-overflow/text-overflow-passes.html", "PASS", "todo")})
        self.assertEqual(self.audit(["css-ui/text-overflow-fails.html"]), {})

    def test_inventory_refuses_a_cache_without_the_section_tests_moved_to(self):
        write_fyi(self.fyi, "css-ui", {})
        write_lines(os.path.join(self.sweep, "css-ui-base-fails.txt"), ["text-overflow-fails.html"])
        with self.assertRaises(SystemExit) as exit_:
            inventory.main([self.sweep, self.fyi, os.path.join(self.tmp.name, "out.json")])
        self.assertIn("css-overflow.json", str(exit_.exception.code))

    def test_inventory_refuses_a_sweep_that_failed_to_set_up(self):
        write_lines(os.path.join(self.sweep, "css-ruby-base-fails.txt"), [wptsweep.SETUP_FAILED])
        with self.assertRaises(SystemExit):
            inventory.build(self.sweep, self.fyi, None, [], "base")

    def test_a_test_only_edge_fails_is_in_the_queue(self):
        write_lines(os.path.join(self.sweep, "css-ruby-base-fails.txt"), ["edge-fails.html"])
        inv = inventory.build(self.sweep, self.fyi, None, [], "base")
        self.assertEqual([(t["chrome"], t["disposition"]) for t in inv["tests"]], [("PASS", "todo")])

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

    def test_a_ticketed_test_that_stops_running_keeps_its_ticket(self):
        write_lines(os.path.join(self.sweep, "css-ruby-base-out.txt"),
                    [result_line("css-ruby", "skipped.html", "SKIP"), result_line("css-ruby", "passes.html", "PASS")])
        prev = self.previous({"skipped.html": ("FAIL", "ticketed:LOU-7"), "passes.html": ("FAIL", "ticketed:LOU-8")})
        inv = inventory.build(self.sweep, self.fyi, prev, [], "base")
        self.assertEqual({t["test"]: (t["louis14"], t["disposition"]) for t in inv["tests"]},
                         {"skipped.html": ("NOT-PASSING", "ticketed:LOU-7"), "passes.html": ("PASS", "fixed:unattributed")})

    def test_a_not_passing_row_survives_a_sweep_of_fail_lists_only(self):
        os.remove(os.path.join(self.sweep, "css-ruby-base-out.txt"))
        prev = self.previous({"skipped.html": ("NOT-PASSING", "ticketed:LOU-7")})
        inv = inventory.build(self.sweep, self.fyi, prev, [], "base")
        self.assertEqual([(t["louis14"], t["disposition"]) for t in inv["tests"]], [("NOT-PASSING", "ticketed:LOU-7")])

    def test_a_not_passing_row_without_a_ticket_is_judged_again(self):
        prev = self.previous({"edge-fails.html": ("FAIL", "skip-chrome-fails"), "chrome-fails.html": ("FAIL", "todo"),
                              "gone-upstream.html": ("NOT-PASSING", "skip-chrome-fails")})
        write_lines(os.path.join(self.sweep, "css-ruby-base-out.txt"), [])
        inv = inventory.build(self.sweep, self.fyi, prev, [], "base")
        self.assertEqual({t["test"]: (t["louis14"], t["disposition"]) for t in inv["tests"]},
                         {"edge-fails.html": ("NOT-PASSING", "todo"),
                          "chrome-fails.html": ("NOT-PASSING", "skip-chrome-fails"),
                          "gone-upstream.html": ("NOT-PASSING", "skip-chrome-fails")})

    def test_rows_of_a_section_no_longer_swept_are_dropped(self):
        prev = self.previous({})
        prev["tests"].append({"section": "css-retired", "test": "r.html", "louis14": "FAIL", "disposition": "todo"})
        self.assertEqual(inventory.build(self.sweep, self.fyi, prev, [], "base")["tests"], [])

    def test_a_missing_previous_inventory_is_an_error(self):
        with self.assertRaises(SystemExit) as exit_:
            inventory.main([self.sweep, self.fyi, os.path.join(self.tmp.name, "out.json"),
                            os.path.join(self.tmp.name, "no-such-previous.json")])
        self.assertIn("no-such-previous.json", str(exit_.exception.code))

    def test_inventory_reads_a_sweep_by_label_and_carries_the_audit(self):
        write(os.path.join(self.sweep, "css-ruby-full1-fails.txt"), "red.html\n")
        # An expected failure is a failure, not a pass, though the runner prints PASS for it.
        write_lines(os.path.join(self.sweep, "css-ruby-full1-out.txt"),
                    [xfail_line("css-ruby", "chrome-passes.html"),
                     result_line("css-ruby", "chrome-passes.html", "PASS"),
                     result_line("css-ruby", "green.html", "PASS"),
                     result_line("css-ruby", "red.html", "FAIL")])
        inv = inventory.build(self.sweep, self.fyi, None, ["css-ruby/chrome-passes.html"], "full1")
        self.assertEqual(inv["sections"]["css-ruby"]["pass"], 1)
        self.assertEqual([t["test"] for t in inv["tests"]], ["chrome-passes.html", "red.html"])
        self.assertEqual(inv["xfail_audit"], [{"test": "css-ruby/chrome-passes.html", "problem": "chrome-passes"}])


class Gate(unittest.TestCase):
    """wpt-gate.py against a throwaway repository, with the sweep replaced by a stub."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = os.path.realpath(os.path.join(self.tmp.name, "repo"))
        os.makedirs(self.root)
        self.git("init", "-q", "-b", "master")
        write(os.path.join(self.root, "pkg", "visualtest", "expected_failures.txt"),
              "# comment\ncss-ruby/listed.html\treason\n")
        self.git("add", ".")
        self.git("commit", "-q", "-m", "base")
        self.base = self.git("rev-parse", "HEAD")
        self.git("update-ref", "refs/remotes/origin/master", self.base)
        self.git("checkout", "-q", "-b", "fix/thing")
        self.git("commit", "-q", "--allow-empty", "-m", "change")
        self.fyi = os.path.join(self.root, "scratch", "wptfyi-2026-01-01")
        write_fyi(self.fyi, "css-ruby", {
            "a.html": (FYI_PASS, FYI_PASS), "b.html": (FYI_PASS, FYI_PASS), "sub/c.html": (FYI_PASS, FYI_PASS),
            "chrome-fails.html": (FYI_FAIL, FYI_FAIL), "edge-fails.html": (FYI_PASS, FYI_FAIL),
        })
        self.baseline = os.path.join(self.root, "scratch", "baseline-" + self.base[:8])
        self.out = os.path.join(self.root, "scratch", "gate-out")
        self.tests = ["a.html", "b.html", "sub/c.html", "chrome-fails.html", "edge-fails.html", "local-only.html",
                      "listed.html"]
        self.base_xfails = ["listed.html"]  # the merge-base's expected_failures.txt
        self.base_fails = ["a.html"]  # what a sweep of the merge-base tree finds
        self.head_fails = ["a.html"]  # what a sweep of the branch finds
        self.head_skips = []
        self.head_xfails = ["listed.html"]  # tests the branch lists in expected_failures.txt
        self.head_unexpected_passes = []  # listed tests that pass: the runner fails them
        self.head_added = []  # tests the branch adds to the corpus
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
        self.write_sweep(self.baseline, section, "base", self.tests, tests, xfailed=self.base_xfails)

    def write_sweep(self, outdir, section, label, ran, failed, skipped=(), xfailed=(), unexpected=()):
        """The two files wpt-sweep.sh writes."""
        failed = list(failed) + [t for t in unexpected if t in ran]
        write_lines(wptsweep.sweep_file(outdir, section, label, "fails"), sorted(failed))
        if wptsweep.SETUP_FAILED in failed:
            return
        status = {t: "FAIL" if t in failed else "SKIP" if t in skipped else "PASS" for t in ran}
        write_lines(wptsweep.sweep_file(outdir, section, label, "out"),
                    [xfail_line(section, t) for t in ran if t in xfailed and t not in failed]
                    + [unexpected_pass_line(section, t) for t in ran if t in unexpected]
                    + [result_line(section, t, st) for t, st in status.items()])

    def sweep(self, tree, section, label, outdir, only=""):
        """Stands in for wpt-sweep.sh: same arguments, same two output files."""
        self.sweeps.append((tree, section, only))
        head_tests = self.tests + self.head_added
        if label == "base":
            self.write_sweep(outdir, section, label, self.tests, self.base_fails, xfailed=self.base_xfails)
        elif only:
            ran = [t for t in head_tests if gate.run_only(section, t) == only]
            self.write_sweep(outdir, section, label, ran, [t for t in ran if t in self.fails_alone],
                             xfailed=self.head_xfails)
        else:
            self.write_sweep(outdir, section, label, head_tests, self.head_fails, self.head_skips,
                             self.head_xfails, self.head_unexpected_passes)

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

    def test_a_failing_test_the_branch_adds_is_not_a_regression(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_added = ["added.html"]
        self.head_fails = ["a.html", "added.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)
        self.assertIn("css-ruby/added.html", report)
        self.assertEqual(len(self.sweeps), 1, "a test with no result at the merge-base is not rerun")

    def test_a_passing_test_moved_to_the_expected_failures_is_a_regression(self):
        # The runner reports an expected failure as PASS and leaves it out of the fail list.
        self.base_list("css-ruby", ["a.html"])
        self.head_xfails.append("b.html")
        code, report = self.run_gate()
        self.assertEqual(code, 1, report)
        self.assertIn("css-ruby/b.html", report)

    def test_an_expected_failure_chrome_also_fails_is_allowed(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_xfails.append("chrome-fails.html")
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)
        self.assertIn("css-ruby/chrome-fails.html", report)

    def test_a_failing_test_moved_to_the_expected_failures_is_not_fixed(self):
        self.base_list("css-ruby", ["a.html", "b.html"])
        self.head_xfails.append("b.html")
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)
        self.assertNotIn("FIXED", report)
        self.assertIn("css-ruby/b.html", report)

    def test_a_baseline_of_fail_lists_only_still_gates(self):
        write_lines(wptsweep.sweep_file(self.baseline, "css-ruby", "base", "fails"), ["a.html", "b.html"])
        self.head_fails = ["sub/c.html"]
        self.fails_alone = {"sub/c.html"}
        code, report = self.run_gate()
        self.assertEqual(code, 1, report)
        self.assertIn("css-ruby/sub/c.html", report)
        self.assertIn("FIXED (FAIL->PASS): 2", report)

    def test_a_listed_test_that_now_passes_fails_the_gate(self):
        # go test is red until the entry is removed from expected_failures.txt.
        self.base_list("css-ruby", ["a.html"])
        self.head_unexpected_passes = ["listed.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 1, report)
        self.assertIn("css-ruby/listed.html", report)
        self.assertEqual(len(self.sweeps), 1, "nothing to rerun")

    def test_an_entry_removed_from_the_expected_failures_is_not_a_regression(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_xfails = []
        self.head_fails = ["a.html", "listed.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)
        self.assertIn("css-ruby/listed.html", report)

    def test_the_same_against_a_baseline_of_fail_lists_only(self):
        # The merge-base's manifest says the test was an expected failure there.
        write_lines(wptsweep.sweep_file(self.baseline, "css-ruby", "base", "fails"), ["a.html"])
        self.head_xfails = []
        self.head_fails = ["a.html", "listed.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)

    def test_a_baseline_whose_fail_list_was_edited_is_judged_by_the_fail_list(self):
        # A derived baseline: the output is an older sweep's, the fail list is the truth.
        self.base_list("css-ruby", ["a.html"])
        write_lines(wptsweep.sweep_file(self.baseline, "css-ruby", "base", "fails"), ["a.html", "b.html"])
        self.head_fails = ["a.html", "b.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)

    def test_results_left_by_an_earlier_run_are_not_reused(self):
        self.base_list("css-ruby", ["a.html"])
        self.write_sweep(self.out, "css-ruby", "head", self.tests, ["a.html"])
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

    def test_new_failure_chrome_also_fails_does_not_fail_the_gate(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_fails = ["a.html", "chrome-fails.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)
        self.assertIn("css-ruby/chrome-fails.html", report)
        self.assertEqual(len(self.sweeps), 1, "a test Chrome fails is not rerun")

    def test_new_failure_only_edge_also_fails_fails_the_gate(self):
        self.base_list("css-ruby", ["a.html"])
        self.head_fails = ["a.html", "edge-fails.html"]
        self.fails_alone = {"edge-fails.html"}
        code, report = self.run_gate()
        self.assertEqual(code, 1, report)
        self.assertIn("css-ruby/edge-fails.html: Chrome passes it", report)

    def moved_upstream(self, moves):
        moved, wptfyi.MOVED_UPSTREAM = wptfyi.MOVED_UPSTREAM, moves
        self.addCleanup(setattr, wptfyi, "MOVED_UPSTREAM", moved)

    def test_new_failure_chrome_fails_in_the_section_upstream_moved_it_to(self):
        self.moved_upstream({"css-ruby": ("css-overflow", "local")})
        write_fyi(self.fyi, "css-overflow", {"local-only.html": (FYI_FAIL, FYI_FAIL)})
        self.base_list("css-ruby", ["a.html"])
        self.head_fails = ["a.html", "local-only.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 0, report)
        self.assertEqual(len(self.sweeps), 1, "a test Chrome fails is not rerun")

    def test_a_cache_without_the_section_tests_moved_to_is_a_setup_error(self):
        # Found before any sweep runs, and not reported as a regression.
        self.moved_upstream({"css-ruby": ("css-overflow", "local")})
        self.head_fails = ["a.html", "local-only.html"]
        code, report = self.run_gate()
        self.assertEqual(code, 2, report)
        self.assertIn("css-overflow.json", report)
        self.assertEqual(self.sweeps, [])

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


class SweepScript(unittest.TestCase):
    """wpt-sweep.sh with `go` replaced by a stub that prints canned `go test -v` output."""

    SUITE = "--- FAIL: TestWPTCSS3Reftests (1.00s)"
    A_PASS = result_line("css-ruby", "a.html", "PASS")
    B_FAIL = result_line("css-ruby", "sub/b.html", "FAIL")

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.tree = os.path.join(self.tmp.name, "tree")
        for i in range(150):
            write(os.path.join(self.tree, "fonts", f"f{i}.ttf"), "")
        corpus = os.path.join(self.tree, "pkg", "visualtest", "testdata", "wpt-css3")
        write(os.path.join(corpus, "css-ruby", "a.html"), "")
        write(os.path.join(corpus, "css-empty", "support", "common.js"), "")
        self.go = os.path.join(self.tmp.name, "go")
        write(self.go, '#!/bin/bash\ncat "$STUB_OUTPUT"\n')
        os.chmod(self.go, 0o755)
        self.out = os.path.join(self.tmp.name, "out")

    def sweep(self, section, lines, only=None, tree=None, outdir=None, cwd=None):
        """Return (exit status, fail list or None when the script wrote none)."""
        output = os.path.join(self.tmp.name, "go-output.txt")
        write_lines(output, lines)
        cmd = ["bash", os.path.join(HERE, "wpt-sweep.sh"), tree or self.tree, section, "base", outdir or self.out]
        done = subprocess.run(cmd + ([only] if only else []), capture_output=True, text=True, cwd=cwd,
                              env=dict(os.environ, WPT_SWEEP_GO=self.go, STUB_OUTPUT=output))
        fails = wptsweep.sweep_file(os.path.join(cwd or "", outdir or self.out), section, "base", "fails")
        if not os.path.exists(fails):
            return done.returncode, None
        with open(fails) as f:
            return done.returncode, f.read().split()

    def test_a_finished_run_lists_its_failures(self):
        self.assertEqual(self.sweep("css-ruby", [self.SUITE, self.A_PASS, self.B_FAIL]), (0, ["sub/b.html"]))

    def test_a_run_that_did_not_finish_is_invalid(self):
        # A timeout or a crash ends the test binary before it prints any result line.
        self.assertEqual(self.sweep("css-ruby", ["panic: test timed out after 30m0s"]), (4, [wptsweep.SETUP_FAILED]))

    def test_a_build_failure_is_invalid(self):
        self.assertEqual(self.sweep("css-ruby", ["FAIL\tlouis14/pkg/visualtest [build failed]"]),
                         (4, [wptsweep.SETUP_FAILED]))

    def test_a_section_without_reftests_is_a_valid_empty_sweep(self):
        self.assertEqual(self.sweep("css-empty", ["--- PASS: TestWPTCSS3Reftests (0.01s)"]), (0, []))

    def test_a_suite_that_failed_before_any_test_is_invalid(self):
        self.assertEqual(self.sweep("css-empty", ["--- FAIL: TestWPTCSS3Reftests (0.01s)"]),
                         (4, [wptsweep.SETUP_FAILED]))

    def test_a_section_that_does_not_exist_is_invalid(self):
        self.assertEqual(self.sweep("css-typo", ["--- PASS: TestWPTCSS3Reftests (0.01s)"]),
                         (4, [wptsweep.SETUP_FAILED]))

    def test_a_selector_that_runs_nothing_is_invalid(self):
        self.assertEqual(self.sweep("css-ruby", ["--- PASS: TestWPTCSS3Reftests (0.01s)"], only="^gone$"),
                         (4, [wptsweep.SETUP_FAILED]))

    def test_a_tree_without_its_fonts_is_invalid(self):
        os.remove(os.path.join(self.tree, "fonts", "f0.ttf"))
        self.assertEqual(self.sweep("css-ruby", [self.SUITE, self.A_PASS]), (4, [wptsweep.SETUP_FAILED]))

    def test_a_sweep_that_cannot_start_overwrites_an_earlier_fail_list(self):
        self.sweep("css-ruby", [self.SUITE, self.A_PASS, self.B_FAIL])
        code, fails = self.sweep("css-ruby", [], tree=os.path.join(self.tmp.name, "no-such-tree"))
        self.assertNotEqual(code, 0)
        self.assertEqual(fails, [wptsweep.SETUP_FAILED])

    def test_a_relative_outdir_is_taken_from_the_callers_directory(self):
        code, fails = self.sweep("css-ruby", [self.SUITE, self.B_FAIL], outdir="rel", cwd=self.tmp.name)
        self.assertEqual((code, fails), (0, ["sub/b.html"]))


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
