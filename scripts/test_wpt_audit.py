#!/usr/bin/env python3
"""Unit tests for scripts/wpt-audit.py (LOU-694). Run: python3 scripts/test_wpt_audit.py"""

import contextlib
import http.client
import importlib.util
import io
import os
import subprocess
import tempfile
import unittest

_spec = importlib.util.spec_from_file_location(
    "wpt_audit", os.path.join(os.path.dirname(os.path.abspath(__file__)), "wpt-audit.py"))
wa = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(wa)

C2 = "pkg/visualtest/testdata/wpt-css2"
C3 = "pkg/visualtest/testdata/wpt-css3"


class PathMapping(unittest.TestCase):
    CASES = [
        (C2 + "/floats/float-root.html", "css/CSS2/floats/float-root.html"),
        (C2 + "/reference/ref-filled-green-100px-square.xht", "css/CSS2/reference/ref-filled-green-100px-square.xht"),
        (C2 + "/fonts/ahem.css", "fonts/ahem.css"),
        (C3 + "/css-grid/grid-model/display-inline-grid.html", "css/css-grid/grid-model/display-inline-grid.html"),
        (C3 + "/reference/blank.html", "css/reference/blank.html"),
        (C3 + "/support/parsing-testcommon.js", "css/support/parsing-testcommon.js"),
        (C3 + "/CSS2/reference/ref-filled-green-100px-square.xht", "css/CSS2/reference/ref-filled-green-100px-square.xht"),
        (C3 + "/fonts/ahem.css", "fonts/ahem.css"),
        (C3 + "/resources/testharness.js", "resources/testharness.js"),
    ]

    def test_upstream_path(self):
        for local, up in self.CASES:
            self.assertEqual(wa.upstream_path(local), up, local)

    def test_local_path_inverts_upstream_path(self):
        for local, up in self.CASES:
            self.assertEqual(wa.local_path(up, wa.suite_root(local)), local, up)
            self.assertEqual(wa.upstream_path(wa.local_path(up, wa.suite_root(local))), up, up)

    def test_unrepresentable(self):
        # wpt-css2 serves /fonts/ and /media/ at its root, so css/CSS2/fonts/
        # and css/CSS2/media/ have no place in that suite; css/<section>/
        # outside CSS2 has none either.
        self.assertIsNone(wa.local_path("css/CSS2/fonts/font-001.xht", C2))
        self.assertIsNone(wa.local_path("css/css-grid/x.html", C2))
        self.assertIsNone(wa.local_path("css/fonts/x.css", C3))
        self.assertIsNone(wa.local_path("tools/x.py", C3))


class HarnessResolve(unittest.TestCase):
    """Mirrors wptResourceResolver.filesystemPath and wptMountPoints
    (pkg/visualtest/wpt_filesystem_path.go)."""

    def test_relative(self):
        self.assertEqual(wa.harness_resolve(C3 + "/css-grid/grid-model/t.html", "../reference/r.html"),
                         C3 + "/css-grid/reference/r.html")

    def test_root_relative_css_mount(self):
        self.assertEqual(wa.harness_resolve(C3 + "/css-values/t.html", "/css/CSS2/reference/r.xht"),
                         C3 + "/CSS2/reference/r.xht")
        self.assertEqual(wa.harness_resolve(C3 + "/css-values/t.html", "/css/support/a.js"),
                         C3 + "/support/a.js")

    def test_root_relative_root_mount(self):
        self.assertEqual(wa.harness_resolve(C3 + "/css-fonts/t.html", "/fonts/ahem.css"), C3 + "/fonts/ahem.css")
        self.assertEqual(wa.harness_resolve(C2 + "/margin-padding-clear/t.xht", "/fonts/ahem.css"),
                         C2 + "/fonts/ahem.css")

    def test_query_fragment_dot_segments(self):
        self.assertEqual(wa.harness_resolve(C3 + "/a/t.html", "/css/../fonts/x.css?v=1#f"), C3 + "/fonts/x.css")
        self.assertEqual(wa.harness_resolve(C3 + "/a/t.html", "r.html#x"), C3 + "/a/r.html")

    def test_wpt_hosts_reduce_to_paths(self):
        # stripWPTHost (pkg/visualtest/wpt_sub.go) with DefaultWPTServerConfig.
        self.assertEqual(wa.harness_resolve(C3 + "/a/t.html", "http://web-platform.test:8000/css/support/x.png"),
                         C3 + "/support/x.png")
        self.assertEqual(wa.harness_resolve(C3 + "/a/t.html", "//www.not-web-platform.test/fonts/ahem.css"),
                         C3 + "/fonts/ahem.css")
        self.assertIsNone(wa.harness_resolve(C3 + "/a/t.html", "http://example.test/css/x.png"))

    def test_absolute_urls_are_not_files(self):
        for ref in ("http://example.com/x", "data:text/plain,x", "//host/x", "mailto:a@b", "#top", ""):
            self.assertIsNone(wa.harness_resolve(C3 + "/a/t.html", ref), ref)


class Loads(unittest.TestCase):
    def test_every_load_kind(self):
        data = b"""<link rel="match" href="r.html"><link rel=stylesheet href='s.css'>
<img src="i.png"><script src="/resources/testharness.js"></script>
<style>@import "imp.css"; @import url(imp2.css); div { background: url('bg.png') }</style>"""
        self.assertEqual(set(wa.loads(data)),
                         {"r.html", "s.css", "i.png", "/resources/testharness.js", "imp.css", "imp2.css", "bg.png"})


    def test_unquoted_attributes(self):
        data = b"""<link rel=match href=r.html><img src=i.png><link rel=stylesheet href=s.css>"""
        self.assertEqual(set(wa.loads(data)), {"r.html", "i.png", "s.css"})

    def test_not_loads(self):
        data = b"""<a href="other.html">x</a><img data-src="lazy.png"><div data-href="d.html"></div>
<p>href="text.html"</p>"""
        self.assertEqual(wa.loads(data), [])

    def test_svg_and_inline_style(self):
        data = b"""<svg><use href="sprite.svg#a"/><image xlink:href="pic.png"/></svg>
<div style="background: url(inline.png)"></div><object data="obj.svg"></object>"""
        self.assertEqual(set(wa.loads(data)), {"sprite.svg#a", "pic.png", "inline.png", "obj.svg"})

    def test_css_file(self):
        self.assertEqual(set(wa.loads(b"@import 'a.css'; p { background: url(b.png) }", ".css")), {"a.css", "b.png"})

    def test_match_links(self):
        data = b"""<link rel=match href=r.html><link rel="mismatch" href='n.html'><link rel=stylesheet href=s.css>"""
        self.assertEqual(wa.match_hrefs(data), ["r.html", "n.html"])


    def test_link_rel_author_and_help_are_not_loads(self):
        data = b"""<link rel="author" href="mailto:a@b"><link rel=help href="spec.html">
<link rel="stylesheet" href="s.css"><link rel=preload href="f.woff">"""
        self.assertEqual(set(wa.loads(data)), {"s.css", "f.woff"})

    def test_srcset_poster_background_and_namespaced_svg(self):
        data = b"""<img srcset="a.png 1x, b.png 2x"><video poster="p.png"></video>
<table background="bg.png"></table><svg:svg><svg:image xlink:href="i.png"/><svg:use href="u.svg#x"/></svg:svg>"""
        self.assertEqual(set(wa.loads(data)), {"a.png", "b.png", "p.png", "bg.png", "i.png", "u.svg#x"})

    def test_script_urls_with_query_or_fragment(self):
        self.assertEqual(set(wa.loads(b"""<script>a.src = "x.png?v=2"; b.href = 'y.svg#frag';</script>""")),
                         {"x.png?v=2", "y.svg#frag"})

    def test_link_import_manifest_prerender(self):
        data = b"""<link rel=import href=i.html><link rel=manifest href=m.json><link rel=prerender href=p.html>"""
        self.assertEqual(set(wa.loads(data)), {"i.html", "m.json", "p.html"})

    def test_scripts(self):
        self.assertEqual(set(wa.loads(b"""<script>img.src = "s.png"; load('/x/y.js');</script>""")),
                         {"s.png", "/x/y.js"})
        self.assertEqual(set(wa.loads(b"""fetch("data.json"); let n = "not a path";""", ".js")), {"data.json"})


class SuiteOf(unittest.TestCase):
    def test_outside_both_suites(self):
        target = wa.harness_resolve(C3 + "/css-lists/t.html", "../../images/green-16x16.png")
        self.assertEqual(target, "pkg/visualtest/testdata/images/green-16x16.png")
        self.assertIsNone(wa.suite_of(target))
        self.assertEqual(wa.suite_of(C3 + "/css-lists/t.html"), C3)


class Plan(unittest.TestCase):
    """plan() against a scratch repo, with the upstream tree and downloads
    stubbed."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.repo = self.tmp.name
        subprocess.check_call(["git", "init", "-q", self.repo])
        self.saved = (wa.REPO, wa.load_upstream, wa.download, wa.RELOCATIONS)
        wa.REPO = self.repo
        wa.RELOCATIONS = os.path.join(self.repo, "none.tsv")
        self.upstream = wa.Upstream("sha", None, {})
        wa.load_upstream = lambda sha, cache: self.upstream
        wa.download = lambda sha, up, ublob: self.bytes[up]

    def tearDown(self):
        wa.REPO, wa.load_upstream, wa.download, wa.RELOCATIONS = self.saved
        self.tmp.cleanup()

    def put(self, local, data, track=True):
        path = os.path.join(self.repo, local)
        os.makedirs(os.path.dirname(path), exist_ok=True)
        with open(path, "wb") as f:
            f.write(data)
        if track:
            subprocess.check_call(["git", "add", "-f", local], cwd=self.repo)

    def mkdir(self, local):
        os.makedirs(os.path.join(self.repo, local), exist_ok=True)
        return local

    def ignore(self, pattern):
        with open(os.path.join(self.repo, ".gitignore"), "w") as f:
            f.write(pattern + "\n")

    def set_upstream(self, files):
        self.bytes = files
        self.upstream = wa.Upstream("sha", None, {})
        self.upstream.update({p: wa.git_blob_sha(d) for p, d in files.items()})

    def test_two_copies_of_one_upstream_file(self):
        self.set_upstream({"css/css-a/reference/r.html": b"R"})
        self.put(C3 + "/css-a/r.html", b"R")
        self.put(C3 + "/css-a/sub/r.html", b"R")
        # Same bytes at one upstream path from two local copies: one moves,
        # the other is removed as a duplicate of the planned target.
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        kinds = sorted(a[0] for a in actions if a[0] in ("mv", "rm"))
        self.assertEqual(kinds, ["mv", "rm"], log)

    def test_existing_target_with_other_bytes(self):
        self.set_upstream({"css/css-a/reference/r-ref.html": b"NEW", "css/css-a/t.html": b"T"})
        self.put(C3 + "/css-a/t.html", b"T")
        self.put(C3 + "/css-a/reference/r-ref.html", b"OLD")
        self.put(C3 + "/css-a/r-ref.html", b"NEW")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        self.assertNotIn("mv", [a[0] for a in actions], log)
        self.assertIn(("write", C3 + "/css-a/reference/r-ref.html", b"NEW"), actions)

    def test_dangling_load_is_reported(self):
        self.set_upstream({"css/css-a/t.html": b'<img src="../../images/x.png">'})
        self.put(C3 + "/css-a/t.html", b'<img src="../../images/x.png">')
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        self.assertIn(("dangling", C3 + "/css-a/t.html", "pkg/visualtest/testdata/images/x.png"), log)

    def test_ignored_targets_are_not_fetched(self):
        # The corpus fonts are gitignored and installed out of band; a fetch
        # there could never be committed.
        self.ignore("fonts/")
        self.set_upstream({"css/css-a/t.html": b'<link rel=stylesheet href="/fonts/x.css">',
                           "fonts/x.css": b"X"})
        self.put(C3 + "/css-a/t.html", b'<link rel=stylesheet href="/fonts/x.css">')
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        self.assertEqual(actions, [])
        self.assertIn(("ignored", C3 + "/fonts/x.css", "fonts/x.css"), log)

    def test_nothing_is_written_through_a_symlink(self):
        # scripts/setup-worktree.sh links the gitignored corpus directories of
        # the main tree into a worktree. git cannot say whether a path beyond
        # a link is ignored, and a write there would land in the other tree.
        outside = tempfile.TemporaryDirectory()
        self.addCleanup(outside.cleanup)
        os.symlink(outside.name, os.path.join(self.repo, self.mkdir(C3 + "/fonts"), "noto"))
        self.set_upstream({"css/css-a/t.html": b'<link rel=stylesheet href="/fonts/noto/x.css">',
                           "fonts/noto/x.css": b"X"})
        self.put(C3 + "/css-a/t.html", b'<link rel=stylesheet href="/fonts/noto/x.css">')
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        self.assertEqual(actions, [])
        self.assertIn(("ignored", C3 + "/fonts/noto/x.css", "fonts/noto/x.css"), log)

    def test_a_load_that_names_a_directory(self):
        # css-text/crashtests has a file that loads the directory it is in.
        self.set_upstream({"css/css-a/sub/t.html": b'<iframe src="../sub"></iframe>'})
        self.put(C3 + "/css-a/sub/t.html", b'<iframe src="../sub"></iframe>')
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        self.assertEqual(actions, [], log)

    def test_move_writes_nothing_more_when_bytes_match(self):
        self.set_upstream({"css/css-a/reference/r.html": b"R"})
        self.put(C3 + "/css-a/r.html", b"R")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        self.assertEqual(actions, [("mv", C3 + "/css-a/r.html", C3 + "/css-a/reference/r.html")], log)

    def test_relocation_target_outside_prefix_is_left(self):
        # Applying css-a/old/ must not write into css-a/new/.
        self.set_upstream({"css/css-a/new/r.html": b"R"})
        self.put(C3 + "/css-a/old/r.html", b"R")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/old/", [])
        self.assertEqual(actions, [])
        self.assertIn(("outside-prefix", C3 + "/css-a/old/r.html", C3 + "/css-a/new/r.html"), log)

    def test_relocation_into_ignored_path_is_skipped(self):
        # A tracked file under an ignored directory is committable; an
        # untracked target there is not.
        self.ignore("fonts/")
        self.set_upstream({"css/css-a/fonts/x.css": b"X"})
        self.put(C3 + "/css-a/x.css", b"X")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        self.assertEqual(actions, [])
        self.assertIn(("ignored", C3 + "/css-a/fonts/x.css", "css/css-a/fonts/x.css"), log)

    def test_apply_leaves_the_mapping_file(self):
        self.set_upstream({"css/css-a/t.html": b"T"})
        self.put(C3 + "/css-a/t.html", b"T")
        mapping = os.path.join(self.repo, "m.tsv")
        with open(mapping, "w") as f:
            f.write("committed\n")
        wa.plan("sha", mapping, C3 + "/", [])
        with open(mapping) as f:
            self.assertEqual(f.read(), "committed\n")

    def test_orphans(self):
        self.set_upstream({"css/css-a/t.html": b'<link rel=match href="t-ref.html">',
                           "css/css-a/t-ref.html": b"R", "css/css-a/reference/moved-ref.html": b"MV"})
        self.put(C3 + "/css-a/t.html", b'<link rel=match href="t-ref.html">')
        self.put(C3 + "/css-a/t-ref.html", b"R")
        self.put(C3 + "/css-a/old-ref.html", b"OLD")        # local-only, loaded by nothing
        self.put(C3 + "/css-a/mine.html", b'<link rel=match href="mine-ref.html">')  # louis14 test
        self.put(C3 + "/css-a/mine-ref.html", b"M")         # local-only, loaded
        self.put(C3 + "/css-a/moved-ref.html", b"MV")       # a stale copy of an upstream file
        self.assertEqual(wa.orphans(self.upstream), [C3 + "/css-a/moved-ref.html", C3 + "/css-a/old-ref.html"])

    def test_orphans_include_relocated_reftests(self):
        # A stale copy of an upstream reftest is an orphan too; a
        # louis14-authored reftest (no-upstream) is not.
        self.set_upstream({"css/css-a/sub/t.html": b'<link rel=match href="r.html">'})
        self.put(C3 + "/css-a/t.html", b'<link rel=match href="r.html">')
        self.put(C3 + "/css-a/sub/t.html", b'<link rel=match href="r.html">')
        self.put(C3 + "/css-a/r.html", b"R")
        self.put(C3 + "/css-a/mine.html", b'<link rel=match href="r.html"><p>mine')
        self.assertEqual(wa.orphans(self.upstream), [C3 + "/css-a/t.html"])

    def test_script_urls_resolve_against_the_loading_document(self):
        # testHelper.js in support/ builds 'support/x.jpg': relative to the
        # document that loads it, not to support/.
        self.set_upstream({"css/css-a/t.html": b'<script src="support/h.js"></script>',
                           "css/css-a/support/h.js": b"img.src = 'support/x.jpg';"})
        self.put(C3 + "/css-a/t.html", b'<script src="support/h.js"></script>')
        self.put(C3 + "/css-a/support/h.js", b"img.src = 'support/x.jpg';")
        self.put(C3 + "/css-a/support/x.jpg", b"J")
        self.put(C3 + "/css-a/support/support/x.jpg", b"WRONG")
        self.assertEqual(wa.orphans(self.upstream), [C3 + "/css-a/support/support/x.jpg"])

    def test_template_literal_names_protect_files(self):
        self.set_upstream({"css/css-a/t.html": b"<script>load(`frame-${i}.html?x=1`)</script>"})
        self.put(C3 + "/css-a/t.html", b"<script>load(`frame-${i}.html?x=1`)</script>")
        self.put(C3 + "/css-a/frame-1.html", b"F")
        self.put(C3 + "/css-a/other.html", b"O")
        self.assertEqual(wa.orphans(self.upstream), [C3 + "/css-a/other.html"])

    def test_identical_files_walk_without_a_mapping(self):
        # plan() audits the tree itself, so dependencies of identical files
        # are fetched even though a committed mapping leaves those rows out.
        self.set_upstream({"css/css-a/t.html": b'<link rel=match href=t-ref.html>',
                           "css/css-a/t-ref.html": b"REF"})
        self.put(C3 + "/css-a/t.html", b'<link rel=match href=t-ref.html>')
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        self.assertIn(("write", C3 + "/css-a/t-ref.html", b"REF"), actions)

    def test_import_fetches_what_the_section_lacks(self):
        # --import: every upstream file under the prefix that the corpus has
        # no file for, and what those load, wherever it lives.
        new = b'<link rel=match href="../reference/new-ref.html"><link rel=stylesheet href="/css/support/s.css">'
        self.set_upstream({"css/css-a/t.html": b"T",
                           "css/css-a/sub/new.html": new,
                           "css/css-a/reference/new-ref.html": b"REF",
                           "css/css-a/sub/META.yml": b"spec: x",
                           "css/support/s.css": b"S"})
        self.put(C3 + "/css-a/t.html", b"T")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/", [], importing=True)
        self.assertEqual(sorted(actions), [
            ("write", C3 + "/css-a/reference/new-ref.html", b"REF"),
            ("write", C3 + "/css-a/sub/META.yml", b"spec: x"),
            ("write", C3 + "/css-a/sub/new.html", new),
            ("write", C3 + "/support/s.css", b"S")], log)
        self.assertIn(("imported", C3 + "/css-a/sub/new.html", "css/css-a/sub/new.html"), log)
        self.assertIn(("fetched", C3 + "/support/s.css", "css/support/s.css"), log)

    def test_import_is_off_unless_asked(self):
        self.set_upstream({"css/css-a/t.html": b"T", "css/css-a/new.html": b"N"})
        self.put(C3 + "/css-a/t.html", b"T")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/", [])
        self.assertEqual(actions, [], log)

    def test_import_directory_does_not_reach_a_longer_name(self):
        # css-a without the slash must not take css-ab along.
        self.set_upstream({"css/css-a/new.html": b"N", "css/css-ab/new.html": b"AB",
                           "css/css-ab/t.html": b"UPSTREAM"})
        self.put(C3 + "/css-ab/t.html", b"LOCAL")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a", [], importing=True)
        self.assertEqual(actions, [("write", C3 + "/css-a/new.html", b"N")], log)

    def test_import_needs_a_section(self):
        # A suite root as the prefix would bring in every wpt directory.
        self.set_upstream({"css/css-a/new.html": b"N"})
        for prefix in (C3, C3 + "/", "pkg/visualtest/testdata/"):
            with self.assertRaises(SystemExit):
                wa.plan("sha", os.path.join(self.repo, "m.tsv"), prefix, [], importing=True)

    def test_import_leaves_ignored_and_excluded_paths(self):
        self.ignore("fonts/")
        self.set_upstream({"css/css-a/fonts/x.woff": b"W", "css/css-a/skip/s.html": b"S",
                           "css/css-a/new.html": b"N"})
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/", ["/skip/"],
                               importing=True)
        self.assertEqual(actions, [("write", C3 + "/css-a/new.html", b"N")], log)
        self.assertIn(("ignored", C3 + "/css-a/fonts/x.woff", "css/css-a/fonts/x.woff"), log)

    def test_import_takes_up_an_untracked_file(self):
        # What an interrupted run left behind: written, never staged, perhaps
        # cut short. The rerun must write and stage the upstream bytes.
        self.set_upstream({"css/css-a/whole.html": b"WHOLE", "css/css-a/cut.html": b"COMPLETE"})
        self.put(C3 + "/css-a/whole.html", b"WHOLE", track=False)
        self.put(C3 + "/css-a/cut.html", b"COMP", track=False)
        del self.bytes["css/css-a/whole.html"]  # the bytes on disk are right: no download
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/", [], importing=True)
        self.assertEqual(sorted(actions), [("write", C3 + "/css-a/cut.html", b"COMPLETE"),
                                           ("write", C3 + "/css-a/whole.html", b"WHOLE")], log)

    def test_untracked_file_that_a_file_loads_is_taken_up(self):
        # The same interrupted run, for a file outside the imported directory.
        t = b'<link rel=stylesheet href="/css/support/s.css">'
        self.set_upstream({"css/css-a/t.html": t, "css/support/s.css": b"url(img.png)", "css/support/img.png": b"P"})
        self.put(C3 + "/css-a/t.html", t)
        self.put(C3 + "/support/s.css", b"url(im", track=False)
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/", [])
        self.assertEqual(sorted(actions), [("write", C3 + "/support/img.png", b"P"),
                                           ("write", C3 + "/support/s.css", b"url(img.png)")], log)
        self.assertIn(("replaced-untracked", C3 + "/support/s.css", "css/support/s.css"), log)

    def test_relocation_onto_an_untracked_copy_stages_it(self):
        # The run stopped between writing the target and removing the copy.
        self.set_upstream({"css/css-a/reference/r.html": b"R"})
        self.put(C3 + "/css-a/r.html", b"R")
        self.put(C3 + "/css-a/reference/r.html", b"R", track=False)
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        self.assertEqual(
            actions, [("write", C3 + "/css-a/reference/r.html", b"R"), ("rm", C3 + "/css-a/r.html")], log)

    def test_relocation_onto_a_present_ignored_file_is_reported(self):
        self.ignore("fonts/")
        self.set_upstream({"css/css-a/fonts/x.css": b"X"})
        self.put(C3 + "/css-a/x.css", b"X")
        self.put(C3 + "/css-a/fonts/x.css", b"X", track=False)
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        self.assertEqual(
            (actions, log), ([], [("ignored", C3 + "/css-a/fonts/x.css", "css/css-a/fonts/x.css")]))

    def test_apply_stages_a_tracked_file_in_an_ignored_directory(self):
        # git add refuses such a path without -f, although the file is tracked.
        self.ignore("fonts/")
        self.set_upstream({"css/css-a/fonts/f.otf": b"NEW"})
        self.put(C3 + "/css-a/fonts/f.otf", b"OLD")
        with contextlib.redirect_stdout(io.StringIO()):
            wa.apply("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        staged = subprocess.check_output(["git", "show", ":" + C3 + "/css-a/fonts/f.otf"], cwd=self.repo)
        self.assertEqual(staged, b"NEW")

    def test_import_says_when_it_replaces_an_untracked_file(self):
        self.set_upstream({"css/css-a/draft.html": b"UPSTREAM", "css/css-a/new.html": b"N"})
        self.put(C3 + "/css-a/draft.html", b"MINE", track=False)
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/", [], importing=True)
        self.assertEqual(sorted(log), [("imported", C3 + "/css-a/new.html", "css/css-a/new.html"),
                                       ("replaced-untracked", C3 + "/css-a/draft.html", "css/css-a/draft.html")])

    def test_file_and_directory_in_each_other_s_place(self):
        # A local directory where upstream has a file, and a local file where
        # upstream has a directory: nothing can be written there.
        t = b'<img src="/css/css-b/README"><img src="/css/css-b/support/x.png">'
        self.set_upstream({"css/css-a/t.html": t, "css/css-b/README": b"R", "css/css-b/support/x.png": b"P",
                           "css/css-a/reference/r.html": b"REF"})
        self.put(C3 + "/css-a/t.html", t)
        self.put(C3 + "/css-a/r.html", b"REF")
        self.mkdir(C3 + "/css-a/reference/r.html")
        self.mkdir(C3 + "/css-b/README")
        self.put(C3 + "/css-b/support", b"a file")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/", [])
        self.assertEqual(actions, [], log)
        self.assertEqual(sorted(e[1] for e in log if e[0] == "skipped"),
                         [C3 + "/css-a/reference/r.html", C3 + "/css-b/README", C3 + "/css-b/support/x.png"])

    def test_one_log_line_for_one_path(self):
        self.ignore("fonts/")
        self.set_upstream({"css/css-a/fonts/x.css": b"X"})
        self.put(C3 + "/css-a/x.css", b"X")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/", [], importing=True)
        self.assertEqual(log, [("ignored", C3 + "/css-a/fonts/x.css", "css/css-a/fonts/x.css")])

    def test_import_skips_a_directory_where_upstream_has_a_file(self):
        self.set_upstream({"css/css-a/README": b"R"})
        self.mkdir(C3 + "/css-a/README")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/", [], importing=True)
        self.assertEqual(actions, [], log)
        self.assertIn(("skipped", C3 + "/css-a/README", "css/css-a/README"), log)

    def test_import_of_nothing_is_an_error(self):
        self.set_upstream({"css/css-a/new.html": b"N"})
        with self.assertRaisesRegex(SystemExit, "nothing under css/css-b"):
            wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-b", [], importing=True)
        with self.assertRaisesRegex(SystemExit, "not in a corpus suite"):
            wa.plan("sha", os.path.join(self.repo, "m.tsv"), "./" + C3 + "/css-a", [], importing=True)

    def test_apply_prefix_may_be_part_of_a_name(self):
        self.set_upstream({"css/css-a/pre-1.html": b"UP", "css/css-a/other.html": b"UP"})
        self.put(C3 + "/css-a/pre-1.html", b"LOCAL")
        self.put(C3 + "/css-a/other.html", b"LOCAL")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/pre-", [])
        self.assertEqual(actions, [("write", C3 + "/css-a/pre-1.html", b"UP")], log)
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), "", [])
        self.assertEqual(len(actions), 2, log)

    def test_a_symlink_itself_is_not_written(self):
        outside = tempfile.TemporaryDirectory()
        self.addCleanup(outside.cleanup)
        os.symlink(os.path.join(outside.name, "x.css"), os.path.join(self.repo, self.mkdir(C3 + "/css-a"), "x.css"))
        self.set_upstream({"css/css-a/x.css": b"X"})
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/", [], importing=True)
        self.assertEqual(actions, [], log)

    def test_import_does_not_fetch_what_a_relocation_brings(self):
        # A relocated local copy is planned to its upstream path before the
        # import looks, so the file is moved, not downloaded.
        self.set_upstream({"css/css-a/reference/r.html": b"R"})
        self.put(C3 + "/css-a/r.html", b"R")
        actions, log = wa.plan("sha", os.path.join(self.repo, "m.tsv"), C3 + "/css-a/", [], importing=True)
        self.assertEqual(actions, [("mv", C3 + "/css-a/r.html", C3 + "/css-a/reference/r.html")], log)

    def test_deleted_paths_are_not_hashed(self):
        self.set_upstream({"css/css-a/t.html": b"T"})
        self.put(C3 + "/css-a/t.html", b"T")
        self.put(C3 + "/css-a/gone.html", b"G")
        os.remove(os.path.join(self.repo, C3 + "/css-a/gone.html"))
        rows = wa.audit_rows(self.upstream)
        self.assertEqual([r[0] for r in rows], [C3 + "/css-a/t.html"])


class Download(unittest.TestCase):
    """download() against a stubbed urlopen: each read takes the next of
    self.reads, raising it when it is an exception."""

    def setUp(self):
        self.urls, self.reads = [], []
        test = self

        class Resp:
            def __enter__(self):
                return self

            def __exit__(self, *a):
                return False

            def read(self):
                result = test.reads.pop(0)
                if isinstance(result, Exception):
                    raise result
                return result

        self.addCleanup(setattr, wa.urllib.request, "urlopen", wa.urllib.request.urlopen)
        self.addCleanup(setattr, wa.time, "sleep", wa.time.sleep)
        wa.urllib.request.urlopen = lambda url, timeout: self.urls.append(url) or Resp()
        wa.time.sleep = lambda s: None

    def test_timeout_mid_read_is_retried(self):
        self.reads = [TimeoutError("read timed out"), b"X"]
        self.assertEqual(wa.download("sha", "css/x", wa.git_blob_sha(b"X")), b"X")

    def test_incomplete_read_is_retried(self):
        self.reads = [http.client.IncompleteRead(b"X"), b"X"]
        self.assertEqual(wa.download("sha", "css/x", wa.git_blob_sha(b"X")), b"X")

    def test_server_error_is_retried(self):
        self.reads = [wa.urllib.error.HTTPError("u", 502, "Bad Gateway", None, None), b"X"]
        self.assertEqual(wa.download("sha", "css/x", wa.git_blob_sha(b"X")), b"X")

    def test_path_is_percent_encoded(self):
        # css/css-text/support/ruler-h-50%.png: a bare % is a bad request.
        self.reads = [b"X"]
        wa.download("sha", "css/a b/ruler-50%.png", wa.git_blob_sha(b"X"))
        self.assertEqual(self.urls, ["https://raw.githubusercontent.com/web-platform-tests/wpt/sha/css/a%20b/ruler-50%25.png"])


class DomDirectory(unittest.TestCase):
    def test_dom_maps_like_other_top_level_dirs(self):
        local = C3 + "/dom/events/scrolling/scroll_support.js"
        self.assertEqual(wa.upstream_path(local), "dom/events/scrolling/scroll_support.js")
        self.assertEqual(wa.harness_resolve(C3 + "/css-position/t.html", "/dom/events/scrolling/scroll_support.js"), local)


class CheckIgnored(unittest.TestCase):
    def test_bad_path_does_not_poison_the_batch(self):
        with tempfile.TemporaryDirectory() as repo:
            subprocess.check_call(["git", "init", "-q", repo])
            with open(os.path.join(repo, ".gitignore"), "w") as f:
                f.write("fonts/\n")
            saved = wa.REPO
            wa.REPO = repo
            try:
                wa.check_ignored(["../outside/x", "a/fonts/f.ttf", "a/b.html"])
                self.assertTrue(wa.ignored("a/fonts/f.ttf"))
                self.assertFalse(wa.ignored("a/b.html"))
            finally:
                wa.REPO = saved


class TopLevel(unittest.TestCase):
    def test_any_upstream_top_level_directory_maps(self):
        saved = wa.TOP_LEVEL
        try:
            wa.set_top_level({"css", "html", "fonts", "svg"}, {"css-a", "reference"})
            self.assertEqual(wa.upstream_path(C3 + "/html/x.js"), "html/x.js")
            self.assertEqual(wa.local_path("svg/y.svg", C3), C3 + "/svg/y.svg")
            self.assertEqual(wa.upstream_path(C3 + "/css-a/t.html"), "css/css-a/t.html")
        finally:
            wa.TOP_LEVEL = saved


class Classify(unittest.TestCase):
    def setUp(self):
        self.upstream = {
            "css/css-grid/grid-model/display-inline-grid.html": "aaa",
            "css/css-grid/reference/x-ref.html": "bbb",
            "css/css-position/overlay/green-ref.html": "ccc",
            "css/css-text/word-spacing/word-spacing-001.html": "ddd",
        }
        self.index = wa.UpstreamIndex(self.upstream)

    def test_direct(self):
        self.assertEqual(wa.classify("css/css-grid/reference/x-ref.html", "bbb", self.index)[0], "identical")
        self.assertEqual(wa.classify("css/css-grid/reference/x-ref.html", "zzz", self.index)[0], "differs")

    def test_relocated_within_section(self):
        self.assertEqual(wa.classify("css/css-grid/x-ref.html", "bbb", self.index),
                         ("relocated", "css/css-grid/reference/x-ref.html", "bbb"))

    def test_same_bytes_only_in_another_section_is_ambiguous(self):
        status, up, _ = wa.classify("css/mediaqueries/green.html", "ccc", self.index)
        self.assertEqual(status, "ambiguous")
        self.assertEqual(up, "css/css-position/overlay/green-ref.html")

    def test_same_name_different_bytes(self):
        self.assertEqual(wa.classify("css/css-text/word-spacing-001.html", "eee", self.index),
                         ("relocated-differs", "css/css-text/word-spacing/word-spacing-001.html", "ddd"))
        self.assertEqual(wa.classify("css/css-text/nothing.html", "eee", self.index)[0], "no-upstream")


class Excluded(unittest.TestCase):
    def test_local_path_space(self):
        ex = ["filter-effects", "css-masking", "compositing"]
        self.assertTrue(wa.excluded(C3 + "/css-masking/clip-path/x.html", ex))
        self.assertFalse(wa.excluded(C3 + "/css-grid/x.html", ex))
        # An upstream-only spelling must not be what decides.
        self.assertFalse(wa.excluded(C2 + "/reference/x.xht", ["css/CSS2"]))


if __name__ == "__main__":
    unittest.main()
