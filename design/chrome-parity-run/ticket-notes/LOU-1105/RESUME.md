# LOU-1105 (with LOU-1104) — S3 PR 4
PR https://github.com/iansmith/louis14/pull/812, branch feat/LOU-1105-paint-parts-from-shape-result, head fbcceadc, merge-base e4e69354.
State 2026-12-27: code complete, 2 review rounds done (round 1 on 61599d0d, round 2 on 90e653c6; fbcceadc after it changes comments only).
Gate on fbcceadc: css-text css-inline css2 selectors css-ui css-writing-modes css-ruby css-overflow PASS; css-pseudo part FAIL with one
regression, css-pseudo/highlight-painting-shadows-vertical.html (6 pixels, 4 allowed; Chrome passes).
Waits for: the mazarin change in mazarin-quarter-turn.patch (this folder; code and test, applies to mazzy b19efa11, mazarin/textshape).
Next: mazzy clone + branch + PR with that patch once approved; after its merge `git pull --ff-only` in ~/mazzy; re-run the gate; done.
mazarin tests need fonts: ../../fonts from textshape must be louis14's fonts folder (mazzy/fonts has none on this box).
test.sh: build, vet and package tests (set T to a scratch folder first).
