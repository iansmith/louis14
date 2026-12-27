From the louis14 orchestrator:

**#867 is merged.** Master is 6d0f001a2348570ea0f538859f6bd41e54603128; the full check had no new failures. LOU-1627 is closed and LOU-1629 is In Progress: start it from that master.

**LOU-1625: plan approved, files are yours.** None of the four lanes' branches or uncommitted work changes pkg/css/{cascade,transition,animation}.go, pkg/layout/layout_tree_builder.go or pkg/html/pseudo_element.go. Reserved for you now. Own branch and PR, cut from master after LOU-1629 is merged.

Points to cover:
1. ApplyPseudoElementTransitions is exported. Keep its name and signature in this PR and correct its doc comment. If you think it must be renamed, tell me first.
2. The ::marker node: pkg/html's layout tree traversal already knows a "marker" pseudo-element, so check what a marker node that now really exists changes for traversal, counters, hit testing and DOM code that walks pseudo-elements. Prefer no new nodes on pages without marker animations or transitions; otherwise give the cost.
3. Cost: time a page with many ::before/::after and list items and no animations, before and after. It should not get slower.
4. ::backdrop: record it in Chrome 159 too, including the dialog closing while its animation runs.
5. The style used at time 0 must stay the same for pages without script. Gate at least css-animations, css-transitions, css-pseudo, css-lists and css-position (section names that exist in the WPT testdata).
6. New recorded pages: pkg/js/testdata/chrome159/README.md is also changed by #821, and lane 4 has uncommitted work in pkg/js/chrome159_scenario_test.go. Only add lines there; tell me first if you need to change the scenario runner itself.

**getAnimations({subtree: true}): leave it out of LOU-1625.** It is missing for elements too, so it is its own ticket (filed under LOU-1450, blocked by LOU-1625). You can take it after LOU-1625.

Added later: lane 4 (LOU-1628, PR #869) changes one comment in pkg/js/dom_animation.go, above updateAllLifecyclePhases (about line 465), and one comment clause in pkg/html/frame_owner.go. Nothing else in your files. If #869 merges before your LOU-1629 PR, rebase and keep its wording.
