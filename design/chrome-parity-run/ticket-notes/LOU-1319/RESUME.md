# LOU-1319 (C23): resume
Updated 2026-12-27. Lane 2. Never merge; report to the thread that sent the task.

**STOPPED after /code-review round 3 of 3 on 79971f9a6: 4 blockers open, goes to Ian through the orchestrator. Commit nothing more without a decision.**
- Blockers, all in pkg/render/hit_testing.go, reproduced in Chrome 159 (round3-79971f9a/cases.py, all.json = Chrome, f5 = head, f5m = merged with master 314577d17):
  1. hitTestCulledInlineAncestors: a float right before the item must not stop the walk (box_fragment_painter.cc:202-272 @ feb46ee8, !previous_sibling.Item()->IsFloating()).
  2. hitsFloatOfLine: a float before the first line belongs to that line's box; containingLineBox is nil for it.
  3. hitTestLayer: skip a transformed layer when the point is outside its background rect (HitTestTransformedLayerInFragments, paint_layer.cc ~:1772).
  4. hitTestLineBox: resolve percentage radii for the line's rect (:2733-2740).
- Not blocking, no gap page yet: table overflow auto/scroll/one-axis hidden; float on flex/grid items; flex items with negative margins; overflow:clip as a BFC (gone on master 314577d17); equal-depth 3D.
- Merge with master 314577d17: no conflict, builds, vet ok, but TestElementFromPoint fails on 2 pages that #832 (LOU-1545) made right. On a rebase delete the gap entries "inline with a background in a high line" and "positioned inline with a line height" (72 left) and correct the counts in the PR body (74 differ -> 72, and "inline boxes in a line higher than their text (2 pages)" goes).

- Worktree /home/ubuntu/.t3/worktrees/louis14/t3-44affbd6-f964095d9a7c5531, branch feat/LOU-1319-hover-hit-testing, head 79971f9a6 (pushed, tree clean), merge-base a9f02912c. Merges cleanly with origin/master as fetched on 2026-12-27.
- PR 1 of 2: https://github.com/iansmith/louis14/pull/821 = hit testing (pkg/render/hit_testing.go) + document.elementFromPoint (pkg/js/element_from_point.go).
- Commits: 3164449a1 RED, 27d5af08a implementation, 76ff6699d RED round 1, a9f194f31 fixes, 02c082db1 RED round 2, fa4e9f9de fixes, 1d38f487f RED edges+cycles, 1b1bb4b62 fix, 6206bf211 RED form controls/columns/circle edges, 00536c5ad fix, 37429b310 RED table-part controls/fieldset/columns, 0e2ae7ea9 fix, ffc756f25 re-plan 2, 454d1e5cd RED review 1, b7cfb7155 fixes review 1, 9c1285f95 RED review 2, 79971f9a6 fixes review 2.
- Gate on 0e2ae7ea: 9 sections, exit 0, no new failures (gate-{a,b,c,d}.txt).
- RE-PLAN 2 (last) in progress: option A in ffc756f25 (gate passed, gate-ffc756f2/). /code-review round 1 of 3 on it: 5 blockers, all fixed in b7cfb7155 (387 pages, 66 gaps). Gate on it passed (gate-b7cfb715/). Round 2 of 3: one blocker (one-axis clip with border-radius) and the order of floats, both fixed in 79971f9a6 (410 pages, 74 gaps); the rest became gap pages. Gate on 79971f9a6 passed (gate-79971f9a/). Round 3: blockers, see the top. Option B is the orchestrator's own ticket. PR 2 only on the orchestrator's go.
- RE-PLAN 1: used up. Three /code-review rounds; round 3 on 0e2ae7ea left real findings, all reproduced in Chrome 159 (replan1-round3/cases.py, chrome.json, *.txt). 
- Options for re-plan 2 (replan1-round3/*.diff, tried as overlays, not committed):
  A. drop isInlineBlockControl and the replaced/form-control exemption from hit_testing.go; 4 pages become gaps; regressions gone.
  B. A plus one line in layout_tree_builder.go layoutObjectDisplay (isTableColumnDisplay -> isTablePartDisplay): fixes the cause, but is a layout change outside the brief and needs a wide gate; unthemed checkbox/radio still need an exception.
- tools/: scripts to compare pages with Chrome (paths inside point at the deleted scratch dir lou1319: adjust).
- Design: inclusive tests inside a clip, one exclusive test on the bounds of the outermost clip-path (hitTester.insideClipPath); broken references per (client, clipPath) found in document order as SVGResource::FindCycle.
- first-letter-recursion/ has the page and stack for the separate ticket.

## CLOSED by re-plan 1: from round 3 (all reproduced; pages in review3/cases.py, Chrome 159's results in review3/chrome.json)
In hit_testing.go, from fa4e9f9de:
1. rectContains (right/bottom outside) is applied to every shape and nested clip. Proposed: inclusive there (HitTestLocation::Intersects(RectF), hit_test_location.cc:240-244 @ a9f50e52), and the exclusive test once, on the bounds of the outermost clip-path in the layer's space.
2. clipPathContains walks every simple path of a clip-path reference graph: factorial. Proposed: one depth-first search per HitTest that remembers its result per clipper.
Older gaps: CSS transform on <clipPath>, display:none <clipPath>, path()/rect()/xywh()/geometry boxes, negative centers and side keywords of circle()/ellipse(), order of overlapping flex items (flex_layout.go:1181), clip-path over columns, initial/invalid clip-rule.

## PR 2 (from origin/master after #821 merges)
:hover/:active, detach, dirty hover in the frame, mouse action_sequence, target test selectors/remove-hovered-element.
- Blink @ feb46ee8: document.cc :5940 HoveredElementDetached, :5958 ActiveChainNodeDetached, :9081 UpdateHoverActiveState; selector_checker.cc ShouldMatchHoverOrActive ~:465, :2649, :2688.
- louis14: css/matcher.go returns false for hover/active; dom_animation.go updateAllLifecyclePhases / runAnimationFrame is where dirty hover belongs (not in the brief's file list).
- HitTest builds the paint tree on each call: reuse it per layout, measure on a large page.
