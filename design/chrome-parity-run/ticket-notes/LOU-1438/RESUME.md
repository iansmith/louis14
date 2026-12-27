# LOU-1438 resume notes (drawer half of PR 1 of S3)

Written 2026-12-24 when the orchestrator stopped the lane. Nothing is uncommitted and nothing is running.

## State

- PR: https://github.com/iansmith/louis14/pull/781 (open, mergeable, against `master`, linked to the thread). **Not merged; this lane never merges.**
- Branch `feat/LOU-1438-shape-result-bloberizer`, head `0de745d2` (pushed; local and `origin` agree), merge-base `2fc1cf3f`. `origin/master` was `6b6ecef9` at the last fetch (21 commits ahead of the merge-base, none in this branch's files then).
- Worktree: `/home/ubuntu/.t3/worktrees/louis14/t3-1b78d6c8-752078fea16e5001`, `git status --short` empty.
- Files changed against the merge-base: `pkg/text/shape_result_view.go`, `pkg/text/shape_result_view_test.go`, `pkg/render/shape_result_bloberizer.go` (new), `pkg/render/shape_result_bloberizer_test.go` (new), `pkg/render/render.go`.

Commits, oldest first:

| SHA | Title |
|---|---|
| `6e3f8176` | RED: paint draws the glyphs of layout's shape result |
| `1d53b76d` | Draw plain text from the glyphs of layout's shape result |
| `b7cf920c` | RED: text with font-language-override is drawn as a string |
| `f96be450` | Draw text with font-language-override as a string |
| `9a706e33` | RED: a run whose face paint cannot open is still drawn |
| `0de745d2` | Draw a fragment as a string when a run's face cannot be opened |

`/simplify` ran before each of the six commits.

## Gate

Command, three parts run together, baseline `/home/ubuntu/louis14/scratch/baseline-2fc1cf3f`, Chrome results from `/home/ubuntu/louis14/scratch/wptfyi-2026-12-20`:

```
MAX_SLOTS=2 python3 scripts/wpt-gate.py --out scratch/gate-lou1438-<head>-<part> <worktree> <sections>
A: css-text css-fonts css-ui css-ruby
B: css-writing-modes css-text-decor css-pseudo css-inline
C: css2 css-overflow css-transforms
```

| Head | A | B | C | Note |
|---|---|---|---|---|
| `1d53b76d` | exit 1 | exit 0 | exit 0 | `css-fonts/font-language-override-02` pass → fail (Chrome passes); fixed by `f96be450` |
| `f96be450` | exit 0 | exit 0 | exit 0 | |
| **`0de745d2`** (current head) | **exit 0** | **exit 0** | **exit 0** | finished before the stop; `RESULT: PASS` in each; no `SETUP/BUILD FAILED`, `[setup failed]` or `SWEEP FAILED` |

All 11 sections ran and finished on the current head. Failing counts, merge-base → head: css-text 374→374, css-fonts 18→18, css-ui 4→4, css-ruby 11→11, css-writing-modes 2→2, css-text-decor 32→32, css-pseudo 9→9, css-inline 2→2, css2 1→1, css-overflow 10→10, css-transforms 2→2.

- No pass/fail flip. 23 tests that fail at the merge-base change diff count (20 css-text, 3 css-text-decor). The list on `0de745d2` is identical to the one on `f96be450` (`changes-0de745d2.txt` here; made by `cmpout.py` here), and each is explained in the PR body.
- Logs of the last run: `gate-0de745d2/` here. The per-section outputs are in the worktree under `scratch/gate-lou1438-0de745d2-{a,b,c}/` (gitignored).
- The full corpus was not run (the orchestrator runs it).

## Review rounds (`/code-review high 781`, at most 3 allowed)

### Round 1, on `f96be450`: 7 findings

1. **important, fixed** (`9a706e33` RED, `0de745d2`): `drawShapeResult` skipped a run whose face `openFont` could not open, so part of a fragment was not drawn. `shapeResultToDraw` now returns nil for such a fragment and the string path draws it (`fontRuns` falls back to the text's first font). The guard in `drawShapeResult` stays: one face's glyph ids cannot be drawn in another.
2. **nit, not changed**: text with OpenType features now blends as `DrawText` where the string path used `DrawTextWithFeatures`. mazarin's two formulas differ by at most one level on edge pixels when neither the text colour nor the backdrop channel is 0 or 255. The brief names this and forbids a mazarin change; the gate shows no flip. A featured row (`without kerning`) was added to `TestDrawShapeResult_PaintsThePixelsOfTheString`; it passes.
3. **pre-existing, not in this PR**: mazarin's string path adds HarfBuzz's y-up offset to a y-down pen, so marks on string-path fragments sit on the wrong side. The fix is in mazzy. Follow-up.
4. **nit, not changed**: `lang`-dependent glyph forms show only on the glyph path, so a fragment changes form when a shadow or selection sends it to the string path. Interim difference; the glyph path is Blink's behaviour. Already described in the PR body through the 23 diff-count changes; a plain sentence saying so should be added.
5. **nit, low confidence, refuted for lack of a case**: glyph ids come from layout's face and paint reopens the face by path. Round 2's differential render found no differing case.
6. **nit, refuted**: `ForEachGlyph` (all glyphs) and the bloberizer's `advance` are used only by tests; `dc`, `from`, `to` have one caller. The ticket asks for exactly this API, for PR 2 to 4.
7. **nit, partly fixed** (`0de745d2`): `shape_result_bloberizer.h` lines corrected to `:33`, `:135-165`, `:148-153` @ `feb46ee808abee961e9321277b70b55697d3f8ad`. Refuted: the file-level "Blink sources named in this file are under … @ SHA" header is the convention `pkg/text/shape_result_view.go` already had on master; the `synthesizesSmallCaps` comment is older text that was moved.

### Round 2, on `0de745d2`: finished before the stop; no important finding, 2 nits, neither acted on

The reviewer confirmed the fix of finding 1, and rendered about 55 snippets on both paths: identical except Devanagari, Thai, Myanmar and `lang`-dependent forms, where the glyph path is the correct one.

1. **nit, real, not fixed**: `pkg/text/shape_result_view.go:290` cites `ForEachGlyphImpl, :433-453`. In the 159 copy (`/home/ubuntu/lane-scratch/plan-2026-12-22/b159/third_party/blink/renderer/platform/fonts/shaping/shape_result_view.cc`) the function is `:432-454` (`template` line at 431). I opened the lines; the fix is a comment change.
2. **nit, outside the files this lane holds**: `inlineLayoutUnitFromFloatRound` in `pkg/text/shape_result_view.go:277` ports `platform/geometry/layout_unit.h`, which CLAUDE.md places in `pkg/geometry/layoutunit`. That package is not one of this lane's files, so this is a follow-up, or a decision for the orchestrator.

### Round 3: not started

## What is left before the PR is ready

1. Decide about round 2's nit 1. If the citation is corrected, the head changes: `/simplify`, commit, push, then the gate again on the new head (the rule is that the gate describes the final head, even for a comment), and round 3 is the last round allowed. If it is left, round 2 stands as the last round, with two nits and no real bug.
2. Update the PR body (`gh pr edit 781 --body-file …`). The text posted is `pr-body-as-posted.md` here; it describes head `f96be450`. It needs:
   - head `0de745d2` and the gate result on it (table above; the 23 diff-count rows are unchanged);
   - the new condition of `shapeResultToDraw` (a run whose face cannot be opened) in the list of conditions, with what removes it (PR 4 decides, when the string path ends);
   - the review rounds and what was refuted (above);
   - a sentence on round 1's finding 4 (forms depend on the path until PR 2 to 4), and round 2's nit 2 under "For another ticket".
3. Before the PR is merged by whoever merges: `origin/master` has moved; the gate and tests are against merge-base `2fc1cf3f`. No rebase was done.
4. The final report COMMON.md asks for (below is what it would have held).

## Follow-ups I would have reported

- **Tests fixed: none.** This half moves plain text to layout's glyphs; `alternates-order` stays red until the feature half.
- **For the feature half of PR 1**: give layout the `font-variant-alternates` and `@font-face` `font-feature-settings` inputs, then delete two conditions of `shapeResultToDraw` and their test rows (details in the PR body).
- **For PR 2**: the rtl and bidi conditions, the view of the box's own item, `shapeResultCovers` (details in the PR body). LOU-1314 (PR 5) deletes the `font-language-override` condition and must not merge before PR 2.
- **mazzy**: the string path's y sign for mark offsets (round 1, finding 3).
- **`<textarea lang="ja">` with `all: inherit`** (`css-text-decor/text-emphasis-line-height-001z`): its text fragment reaches paint with an empty `FontLocale`. Not traced, not checked against Blink.
- **`pkg/geometry/layoutunit`**: home for the InlineLayoutUnit rounding (round 2, nit 2).
- **`css-fonts/font-language-override-01`** fails with 147 px before and after (LOU-1314).

## Not checked

- Soft hyphens and separators on the glyph path have no committed test (a temporary pixel probe compared them with the string path earlier; it was deleted).
- `fillGlyphs` and `drawShapeResult` have only run on LTR results; `ForEachGlyphInRange`'s RTL walk is unit-tested on hand-made results only.
- The glyphs of `text-spacing-trim-dot-001` were not listed one by one.
- The one-level blending difference of featured text on mid-tone backdrops was derived from mazarin's arithmetic, not measured on pixels.
- CodeRabbit was not looked at.
- The full corpus.
