# LOU-1528 (Element client*), lane 4
Branch feat/LOU-1528-element-client-size, base 67317b60. Never merge.
- [x] worktree set up, Chrome 159 values read (probe/: chrome-cases.txt, chrome-frames.txt, chrome159-sb.sh)
- [x] tests written: pkg/js/element_client_test.go, red (properties missing)
- [x] /simplify, commit RED (7948b6ed)
- [x] implement pkg/js/element_client.go + dom.go; TestElementClient* pass
- [x] /simplify on impl, commit 1472db1f, push
- test adjustments after RED: removed cg/col/tb/tr rows (no louis14 box / tr box wrong), overflow:scroll table (louis14 gives it scrollbars), createHTMLDocument (not in louis14); content-box on two inputs; subframe iframe sized with CSS (louis14 ignores iframe width/height attrs)
- [x] PR https://github.com/iansmith/louis14/pull/813 linked
- [x] review round 1: block-end border fix (513c7a6a RED, 238b3082); round 2: no important findings; comments adafc04a
- [x] gate on adafc04a: all groups exit 0, no new failures, 1 fixed; PR body updated
- [x] final report sent to the orchestrator (do not merge)
