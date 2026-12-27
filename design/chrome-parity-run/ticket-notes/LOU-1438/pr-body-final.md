Drawer half of PR 1 of S3 (LOU-1292). Ticket: LOU-1438. This PR does not finish the ticket's parent plan; the feature half of PR 1 and PRs 2 to 5 follow.

## What was wrong

Layout shapes every text fragment and keeps the result (`Box.TextShapeResult`), but paint threw the glyphs away: it drew the fragment's string, and the rasterizer (mazarin `DrawText`) shaped the string again, always as left-to-right script Latin with no language. Blink draws the glyphs of the fragment's shape result (`TextFragmentPaintInfo::shape_result`) and never shapes at paint.

## What changes

- `pkg/text/shape_result_view.go`: `ShapeResultView.ForEachGlyph` (all glyphs) and `ForEachGlyphInRange` (`[from, to)`), with Blink's `GlyphCallback`. The advance grows over glyphs left out, so a slice is drawn where it stands in the whole fragment.
- `pkg/render/shape_result_bloberizer.go` (new): `fillGlyphs` turns a view and a range into one blob run per run and font; `drawShapeResult(dc, view, from, to, x, y, layer)` makes one `DrawGlyphs` call per blob run. The font size is the layer's (a run has a path and no size; S9 adds one). The synthetic italic skew is applied per face, about the baseline.
- `pkg/render/render.go`: `shapeResultToDraw` is the one place that chooses the path. `drawTextSegment` draws the view it returns at `(box.X, math.Round(baseline))`; for nil it draws strings as before.

### What still takes the string path, and what removes each condition

| Condition in `shapeResultToDraw` | Removed by |
|---|---|
| no result of this text (hyphen and ellipsis strings, a part of a fragment cut at a highlight or selection edge) | S3 PR 4 |
| a highlighted or selected part that is the whole fragment | S3 PR 4 |
| `HasFirstLineTextTransform` | LOU-1403 |
| sideways and upright vertical text | S3 PR 3 |
| odd bidi level, a right-to-left result, a run that is right-to-left or has no glyphs | S3 PR 2 |
| letter-spacing or word-spacing | S4 |
| text shadows | S3 PR 4 |
| a tab in the text | T6 |
| synthesized small caps | S9 |
| `font-variant-alternates`; a run in a face whose `@font-face` rule has `font-feature-settings` | feature half of S3 PR 1 |
| `font-language-override` | LOU-1314 (S3 PR 5) |
| a run whose face paint cannot open (the string path then draws the text in its first font) | S3 PR 4 decides what is drawn, when the string path ends |

Until PRs 2 to 4 are in, the glyph forms of a text can depend on the path: a fragment in a language with its own forms (for example `lang="ja"`) changes form when a shadow or a selection sends it to the string path. The forms of the glyph path are Blink's.

## Blink reference

All at Chromium `feb46ee808abee961e9321277b70b55697d3f8ad` (Chrome 159):

- `third_party/blink/renderer/platform/fonts/shaping/shape_result_view.cc`: `ForEachGlyphImpl` :432-454 (the code comment says :433-453), `ForEachGlyph` :456-470, the range form :473-519 and :521-536
- `shaping/shape_result.h` `GlyphCallback` :119-126; `shaping/shape_result_run.h` `IsHorizontal` :100-102
- `shaping/shape_result_bloberizer.h` the class :33, `FillGlyphs` :39-48, `Add` :135-165 (the vertical baseline offset :148-153)
- `shaping/shape_result_bloberizer.cc`: `CommitPendingRun` :186-247, `Blobs` :257-264, `AddGlyphToBloberizer` :314-334, `AddFastHorizontalGlyphToBloberizer` :336-351, the constructor taking a view :550-591, `CanUseFastPath` :621-629, `DrawTextBlobs` :641-695
- `platform/fonts/font.cc` `Font::DrawText` :98-118; `platform/fonts/text_fragment_paint_info.h` :16-38

## Tests

Unit tests, RED first (`6e3f8176`, `b7cf920c`, `9a706e33`):

- `pkg/text`: `TestShapeResultViewForEachGlyph` (LTR and RTL, whole and `[1,3)`), `...InsideResult` (a view that starts mid-result), `...Composite`, `...Offsets`.
- `pkg/render`: `TestFillGlyphs_OneRunPerFont`; `TestDrawShapeResult_OneCallPerFont`, `_FontSizeIsTheLayers`, `_VerticalOffsets` (an `OffsetY` draws below the baseline; a real mark HarfBuzz moves up is drawn higher), `_SlicesDrawAsTheWhole` (`[0,2)` and `[2,4)`), `_SyntheticItalic`, `_PaintsThePixelsOfTheString`; `TestDrawTextSegment_PlainTextDrawsItsShapeResult`; `TestDrawTextSegment_StringPath` (one subtest per condition above, with the run whose face cannot be opened from `9a706e33`).

WPT tests fixed: none. The tests of S3 need PR 2 and later; `css-fonts/alternates-order` needs the feature half.

## Gate

`python3 scripts/wpt-gate.py` on head `0de745d2`, merge-base `2fc1cf3f`, baseline `scratch/baseline-2fc1cf3f`, wpt.fyi cache `wptfyi-2026-12-20`, in three parts run together: **all three exit 0** (`RESULT: PASS`), no setup or build failure in the output.

| Section | failing at merge-base | failing at head |
|---|---|---|
| css-text | 374 | 374 |
| css-fonts | 18 | 18 |
| css-text-decor | 32 | 32 |
| css-writing-modes | 2 | 2 |
| css-pseudo | 9 | 9 |
| css-ruby | 11 | 11 |
| css-inline | 2 | 2 |
| css-ui | 4 | 4 |
| css-overflow | 10 | 10 |
| css-transforms | 2 | 2 |
| css2 | 1 | 1 |

No test changes between pass and fail. 23 tests that fail at the merge-base fail at head with another pixel count (20 in css-text, 3 in css-text-decor); the other nine sections have no changed line. Six of the 23 pass in Chrome: they failed before this PR, for reasons this PR does not touch, and are not new failures.

### Why diff counts change

Paint now draws what layout shaped, with the fragment's real script and the content language (`lang`). The string path shaped everything as script Latin with no language. Fonts, advances and the rounded baseline are the same on both paths (the string path already took its font runs from the shape result), so the changes are glyph forms:

1. **Language forms.** In Noto Sans CJK SC, `lang="ja"` selects other glyphs (`locl`) for some Han characters and for digits (for example 文 glyph 20036 → 20035, drawn 1px lower; `5` glyph 63158 → 22). `lang="zh-hans"` selects other glyphs for `：` and `；` in the `text-spacing-trim` tests' font. Chrome shapes with the content language too.
2. **Script.** Devanagari is now shaped as Devanagari (`हिंदी` gives glyphs `619 61 652 42 653` with reordering) where the string path shaped it as Latin (`61 67 6 42 68`).
3. **Marks.** A combining mark with a y offset is now placed on the right side: the string path added HarfBuzz's upward offset to a y that grows downward.

As a check, keeping every fragment with a non-English `lang` on the string path (an experiment, not in this PR) returned every count but `text-transform-upperlower-006` to its merge-base value.

The pixel counts are those of the gate's sweeps. "Chrome" is its wpt.fyi result. The cause numbers refer to the list above.

| Test | merge-base | head | Chrome | cause |
|---|---|---|---|---|
| `css-text/hanging-punctuation/hanging-punctuation-allow-end-001.xht` | 7613 | 7576 | fail | 1 (ja) |
| `css-text/hanging-punctuation/hanging-punctuation-block-bound-001.html` | 28301 | 28302 | fail | 1 (ja) |
| `css-text/hanging-punctuation/hanging-punctuation-first-001.xht` | 2980 | 2934 | fail | 1 (ja) |
| `css-text/hanging-punctuation/hanging-punctuation-force-end-001.xht` | 7613 | 7576 | fail | 1 (ja) |
| `css-text/hanging-punctuation/hanging-punctuation-inline-bound-001.html` | 27693 | 27694 | fail | 1 (ja) |
| `css-text/hanging-punctuation/hanging-punctuation-last-001.xht` | 590 | 579 | pass | 1 (ja) |
| `css-text/line-breaking/segment-break-transformation-punctuation-001.html` | 10607 | 10602 | fail | 1 (ja) |
| `css-text/line-breaking/segment-break-transformation-punctuation-002.html` | 1281 | 1259 | fail | 1 (ja) |
| `css-text/line-breaking/segment-break-transformation-punctuation-003.html` | 1706 | 1720 | fail | 1 (ja) |
| `css-text/overflow-wrap/overflow-wrap-normal-keep-all-001.html` | 1694 | 1484 | fail | 1 (ja) |
| `css-text/text-align/text-align-last-justify-br.html` | 580 | 602 | pass | 1 (ja) |
| `css-text/text-justify/text-justify-distribute-001.html` | 660 | 684 | pass | 1 (ja) |
| `css-text/text-justify/text-justify-inter-character-001.html` | 660 | 684 | pass | 1 (ja) |
| `css-text/text-justify/text-justify-none-001.html` | 2814 | 2804 | pass | 1 (ja) |
| `css-text/text-spacing-trim/text-spacing-trim-colon-001.html` | 8480 | 8359 | pass (4 variants) | 1 (zh-hans) |
| `css-text/text-spacing-trim/text-spacing-trim-dot-001.html` | 5411 | 5397 | pass (4 variants) | 1 (zh-hant) |
| `css-text/text-transform/text-transform-upperlower-006.html` | 3 | 4 | fail | 3 |
| `css-text/word-break/word-break-break-all-006.html` | 1413 | 1459 | fail | 2 |
| `css-text/word-break/word-break-break-all-008.html` | 1713 | 1555 | fail | 2 |
| `css-text/word-space-transform/word-space-transform-030.html` | 11669 | 11709 | fail | 1 (ja) |
| `css-text-decor/text-emphasis-line-height-001a.html` | 2366 | 2385 | fail | 1 (ja) |
| `css-text-decor/text-emphasis-line-height-001b.html` | 2366 | 2385 | fail | 1 (ja) |
| `css-text-decor/text-emphasis-line-height-001z.html` | 3066 | 3247 | fail | 1 (ja) |

In every row but `text-transform-upperlower-006` and `text-emphasis-line-height-001z`, the test's and the reference's images both changed between merge-base and head: both sides go through the new path.

- `segment-break-transformation-punctuation-002` has no Han character; with `lang="ja"` all its text is in Noto Sans CJK SC and the digits take other glyphs (`5`: 63158 → 22; `301`: 63156 63153 63154 → 20 17 18), with the same advances.
- `text-spacing-trim-colon-001` changes only in the `zh-hans` column (x 150 to 180: `：` glyph 196 → 300, `；` 197 → 301 in the test's font) and `-dot-001` only in the `zh-hant` column (x 268 to 302); the glyphs of `-dot-001` were not listed one by one.
- `word-break-break-all-006` and `-008` hold Devanagari among other scripts.
- `text-transform-upperlower-006` (`lang="en"`): lowercase of U+0130 is `i` + U+0307. At the merge-base the combining dot was drawn fused onto the stem of the `i`; now it is above the `i`'s own dot, where the font places it. The reference has a plain `i`, so the test fails either way, as it does in Chrome. The reference image did not change.
- `text-emphasis-line-height-001z`: only the reference changed (Japanese form of 試). The test's text is in a `<textarea lang="ja">` with `all: inherit`, and its fragment reaches paint with an empty content language, so layout shaped it with the default forms, the ones the string path drew. Both sides are on the new path. Why the textarea's text has no language was not traced (see "For another ticket").

### `font-language-override-02`

At `1d53b76d` this test went from pass to fail (Chrome passes it). It has `lang="tr"` and `font-language-override: "DEU"` on `fi` in Linux Libertine and expects the ligature. Layout does not apply the override (LOU-1314), so its result is the Turkish one, without the ligature. The test passed at the merge-base only because the string path used no language at all. `b7cf920c` and `f96be450` keep fragments with `font-language-override` on the string path, which restores the earlier drawing exactly; `-01` (`lang="en"`, override `"TRK"`) fails with 147 px before and after.

## Review

`/code-review high`, two rounds; no important finding is open.

- Round 1 (`f96be450`): one important finding, fixed in `9a706e33` (RED) and `0de745d2`: a run whose face could not be opened was not drawn. Header line numbers corrected. Not changed: text with features blends as `DrawText`, at most one colour level apart on edge pixels (derived from mazarin's arithmetic, not measured). Refuted: "layout's and paint's face could differ" (no case found; round 2 compared about 55 snippets on both paths), "unused API" (the ticket asks for it, for PRs 2 to 4), and the file-level Blink citation header (the convention `shape_result_view.go` already had).
- Round 2 (`0de745d2`): two nits, both left: the `ForEachGlyphImpl` line numbers in a comment, and the place of `inlineLayoutUnitFromFloatRound` (below).

## What the feature half of PR 1 has to connect

- Give layout's shaper the `font-variant-alternates` features and the `@font-face` descriptor's `font-feature-settings`, merged per font path (`horizontalGlyphShaper`, `uprightVerticalGlyphShaper`); move `resolveFontFeatures`, `resolveFontFeatureSettingsDescriptor` and `fontVariantAlternatesFeatures` out of `pkg/render`; add the inputs to `measureCacheKey`, `Font`'s cache key and `canMergeShapingContext`; pass them at the 8 `text.GetFontFeatures(style)` calls in `pkg/layout`.
- Then delete two conditions of `shapeResultToDraw` (`len(layer.FontVariantAlternates) > 0`, and `FontFeatureSettingsForPath(run.FontPath)` in the loop over runs) and their rows in `TestDrawTextSegment_StringPath`. `alternates-order` stays red until then.
- `DrawGlyphs` blends as `DrawText`, not as `DrawTextWithFeatures`: text with features may change by one colour level when it moves to the glyph path.

## What PR 2 has to connect

- `shapeResultToDraw` returns nil for an odd `BidiLevel`, a result whose direction is not LTR, and any run that is RTL or has no glyphs (`visualShapeResult` drops the glyphs of rtl text). When `Box.Text` stays logical and the fragment keeps its view, delete those conditions. `ForEachGlyphInRange` already walks RTL runs as Blink does (unit-tested on hand-made results); `fillGlyphs` and `drawShapeResult` have only been run on LTR results.
- `drawTextSegment` passes `view.StartIndex(), view.EndIndex()` and the fragment's left edge. With one result across items (S2), the box needs the view of its own item; offsets given to `drawShapeResult` are those of the view's text, as in Blink (`TextFragmentPaintInfo` `from`, `to`).
- `shapeResultCovers` compares the result's extent with `len(box.Text)`; it needs to follow whatever replaces `Box.TextShapeResult`.
- A glyph of a ligature across items belongs to the item that holds its first character: not handled here.
- LOU-1314 (PR 5) must not merge before PR 2; it deletes the `font-language-override` condition.

## For another ticket

- `<textarea lang="ja">` with `all: inherit` (`css-text-decor/text-emphasis-line-height-001z`): the text fragment's `FontLocale` is empty. Not traced, and not checked against Blink.
- mazarin's string path puts a mark's y offset on the wrong side of the baseline (it adds HarfBuzz's upward offset to a y that grows downward). The fix is in mazzy; text that still takes the string path has the fault.
- `inlineLayoutUnitFromFloatRound` (`pkg/text/shape_result_view.go`) ports `platform/geometry/layout_unit.h`, so it belongs in `pkg/geometry/layoutunit`.
- Not checked in a committed test: soft hyphens and separators on the glyph path. They were compared with the string path in a temporary pixel probe during the work; `TestDrawShapeResult_PaintsThePixelsOfTheString` covers plain strings.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
