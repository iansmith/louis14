"""The files wpt-sweep.sh writes, for wpt-inventory.py and wpt-gate.py.

A sweep of <section> under <label> leaves two files in its output directory:
  <section>-<label>-fails.txt  one failing test per line, or SETUP-FAILED when nothing ran
  <section>-<label>-out.txt    the `go test -v` output
A fail-list line is the test's path inside the section, except in css2, where it is the full
Go subtest name.
"""
import os
import re

CSS2_SUITE = "TestWPTReftests/"
CSS3_SUITE = "TestWPTCSS3Reftests/"
SETUP_FAILED = "SETUP-FAILED"  # the whole fail list of a sweep that ran nothing (wpt-sweep.sh)


def test_path(section, fail_line):
    """A fail-list entry's path inside its section."""
    return fail_line.removeprefix(CSS2_SUITE) if section == "css2" else fail_line


def subtest(section, fail_line):
    """A fail-list entry's Go subtest name, as `go test -v` prints it."""
    return fail_line if section == "css2" else f"{CSS3_SUITE}{section}/{fail_line}"


def fail_line(section, subtest_name):
    """The fail-list entry of a Go subtest name; the inverse of subtest()."""
    return subtest_name if section == "css2" else subtest_name.removeprefix(f"{CSS3_SUITE}{section}/")


def parse_xfail(text):
    """The test paths (<section>/<test>) of an expected_failures.txt, in file order."""
    return [line.split()[0] for line in text.splitlines() if line.strip() and not line.lstrip().startswith("#")]


def sweep_file(directory, section, label, kind):
    return os.path.join(directory, f"{section}-{label}-{kind}.txt")


def read_fails(directory, section, label):
    """The sweep's fail list, or None when there is none or the sweep failed to set up."""
    path = sweep_file(directory, section, label, "fails")
    if not os.path.exists(path):
        return None
    with open(path) as f:
        fails = {line.strip() for line in f if line.strip()}
    return None if SETUP_FAILED in fails else fails


def read_results(directory, section, label):
    """{Go subtest name: "PASS" | "FAIL" | "SKIP" | "XFAIL" | "XPASS"} for every test the sweep
    ran, or None when the directory holds no usable output for the section: none at all (a
    baseline of fail lists only), or output that disagrees with the fail list (a derived
    baseline, whose fail list was edited by hand and is the truth).

    A test listed in expected_failures.txt is XFAIL when it failed as expected (the runner
    prints PASS for it and logs `XFAIL: <path>`) and XPASS when it passed (the runner prints
    FAIL, logs `UNEXPECTED PASS: "<path>"`, and the test is in the fail list).
    """
    path = sweep_file(directory, section, label, "out")
    if not os.path.exists(path):
        return None
    with open(path) as f:
        text = f.read()
    results = {name: status for status, name in re.findall(r"^    --- (PASS|FAIL|SKIP): (\S+)", text, re.M)}
    # Only the CSS3 suite reads the manifest.
    for path in re.findall(r"XFAIL(?: \(timeout\))?: (\S+) — ", text):
        if results.get(CSS3_SUITE + path) == "PASS":
            results[CSS3_SUITE + path] = "XFAIL"
    for path in re.findall(r'UNEXPECTED PASS: "([^"]+)"', text):
        if results.get(CSS3_SUITE + path) == "FAIL":
            results[CSS3_SUITE + path] = "XPASS"
    fails = read_fails(directory, section, label)
    failed = {fail_line(section, name) for name, status in results.items() if status in ("FAIL", "XPASS")}
    return None if fails is not None and fails != failed else results
