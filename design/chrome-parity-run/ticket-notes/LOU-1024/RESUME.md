# LOU-1024 (lane 2) state, 2026-12-27
Worktree /home/ubuntu/.t3/worktrees/louis14/t3-3f193a4e-4e4ac0f276579089, branch feat/LOU-1024-font-variations, merge-base b5b5417eb, head cc2141f03 (12 commits), all pushed. PR https://github.com/iansmith/louis14/pull/846. No merge by this lane.
- Review: 3 rounds done (the maximum). Rounds 1 and 2 fixed; round 3: citation fixed, five findings left as follow-ups (in the PR text).
- Gates: all exit 0 on cc2141f03 (final head). PR text published.
- origin/master c69312f18: merge-tree clean.
- followup-nested-close-RED.patch (this directory): render test for the nested SVG image double close; apply on cc2141f03. Do NOT fix it by comparing *font.Face: the provider shares one face between all sizes of an instance (tried; it leaks slots). Fix ownership: a nested renderer must not close an ID a renderer above it holds (svg_image.go, newChildRenderer, maskR in render.go, svg_paint_server_pattern.go).
- Next: report to thread <id>, then PR 2.
- Then PR 2 = LOU-1021 underline position + line-through 2/3 (verify at feb46ee8 and in Chrome 159) from new origin/master.
