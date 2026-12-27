## What

A port of Blink's `ShapingLineBreaker` class as the new file `pkg/text/shaping_line_breaker.go`, plus `ShapeResultView.SnappedWidth`. This is PR 1 of S5: **nothing calls the class yet, so no pixel moves and no WPT test turns green.** The callers in `pkg/layout` are PR 2.

The class finds where a line of an already shaped text ends for an available width, and shapes again only the unsafe parts at the start and the end of the line. The shaping call is a callback the caller gives.

## Blink reference

- `platform/fonts/shaping/shaping_line_breaker.{h,cc}` @ `feb46ee808abee961e9321277b70b55697d3f8ad` (Chrome 159): `ShapeLine` (:230-631), `ShapeLineAt` (:696-728), `ShapeToEnd` (:659-694), `ConcatShapeResults` (:632-655), `PreviousBreakOpportunity` / `NextBreakOpportunity` (:177-212), `Hyphenate` (:113-175), `ShouldHyphenate` (:48-61), `FirstSafeOffset` (:93-111), `SetBreakOffset` (:214-228).
- `ShapeResultView::SnappedWidth`, `shape_result_view.h:124`, and `ShapeOptions`, `shape_options.h:15-19`, both @ `a9f50e522efa9005e6ec765a9a785c74f5c2c86b` (there is no Chrome 159 copy of these two files on the box).
- Tests: `shaping_line_breaker_test.cc` @ `feb46ee8`, with byte offsets.

How the port differs from the source, on purpose:

- Offsets are UTF-8 bytes. Each `offset - 1` and `offset + 1` of Blink is a step of one character.
- LayoutUnit against float comparisons are Blink's: the early return compares snapped widths (:286), the line-start reshape adjusts the available space by the snapped difference and clamps at zero (:322-326), and the line-end fit compares the float width with the LayoutUnit difference (:569-570).
- `EnsurePositionData` runs before any position lookup (:304, :700), which matters after `ApplySpacing` (LOU-1293) dropped the data.
- Blink's `DCHECK`s are not ported; its `CHECK`s and `NOTREACHED` are panics.

**Two places do more than Blink** (found in review round 1). Both only change states that Blink's own `DCHECK`s call impossible, but that glyphs which depend strongly on their context do reach:

- `ShapeLine`: when a break before the first safe offset was tried and did not fit, Blink drops the reshaped line start (:555) and does not have it back when the line then overflows and breaks after that offset. A release build loses the text between (`DCHECK`s at :620-625 and :653). Here the line start is dropped only when the line returned is shaped whole.
- `ShapeLineAt`: from a start that is neither safe nor the line's, Blink can start the line before its start (`DCHECK` at :720). Here the line is shaped whole, as `ShapeLine` does (:552-556).

Not ported, each with a comment at its place saying what goes there:

- S6, auto-spacing: :337-343 and :608-614. Blink's `font` constructor argument is only for these, so it is left out too.
- S7, closing punctuation (text-spacing-trim): `SetTextSpacingTrim`, :99-109, :287-289, :345-376, :383-388, :517-522. The two HanKerning tests of Blink belong to S7.

## Where the S5 draft and the source differ (the source won)

- `NoResultIfOverflow` returns no line in **two** places (:416-418, :443-445), not three. An overflow found inside the line-end loop (:587) still gives a line. My RED test expected no line there; the implementation commit corrects it and says so.
- The draft does not say that `ShouldTrimEnd` is true by default (`text_spacing_trim.h:31-38 @ a9f50e52`), so the S7 hook at :345-376 is live for normal text once S7 lands.
- `Hyphenate` skips leading spaces with the iterator's narrower `IsBreakableSpace` (:164-166), not the wider one of this file (:38-41).
- With a dictionary no opportunity ever carries a `non_hangable_run_end` (:177-212).
- The draft's line ranges are a little off: step 2 is :310-327 (draft :311-330), step 7 is :423-467 (draft :425-463). The `NOTREACHED` at :546-549 is not in the draft.

## What does not always hold

The brief asked for a randomized check that a line not marked as overflow fits the available width. Blink does not guarantee this in three cases, so the test leaves them out and says why:

- a line of trailing spaces only (:454-466);
- a line whose start was reshaped and which is then reshaped whole with no fit check (:511-526);
- a line whose reshaped start is dropped (:552-556): the fit is checked against the space already reduced for that start.

Any line can also be wider by less than one LayoutUnit: Blink compares the difference of two positions that are each rounded up. This needs fractional letter spacing to show. PR 2's callers must allow for it.

Everything else holds over random texts, break rules, ranges and widths in both directions: the break is after the start and not after the range end, not inside a character or a cluster, and repeated calls cover the text without gaps.

## Tests

23 new unit tests, all green now. 20 of them were red on the stubs of the first RED commit. `UnsafeResultStart` and some rows of the `ShapeLine` and `ShapeLineAt` tables came with the implementation commit, after a mutation run showed those paths untested; they were never red on the stubs, but each fails when the path it covers is broken. `OverflowAfterBreakBeforeFirstSafe`, a `ShapeLineAt` row and the `ShapeLineAt` part of `Invariants` are the RED commit of the review fixes. `FitsByRoundedPositions` pins existing behaviour that the comment of `IsOverflow` had wrong, so it was never red.

- Blink's cases: `ShapeLineLatin`, `ShapeLineLatinMultiLine`, `ShapeLineLatinBreakAll`, `ShapeLineZeroAvailableWidth`, `ShapeLineRangeEndMidWord`, `ShapeLineBeforeSpace`, `BreakOpportunity` (each as `TestShapingLineBreaker…`). Blink's Lucida case runs in LiberationSerif here.
- By line of the source, with a test shaper whose glyphs depend on their neighbours: `ShapeLine` (table), `ShapeLineAt`, `NonHangableRunEnd`, `WholeResult`, `UnsafeResultStart`, `OverflowAfterBreakBeforeFirstSafe`, `NoResultIfOverflow`, `Kerning`, `AfterApplySpacing`, `FitsByRoundedPositions`. Every case runs left to right and right to left.
- Right to left with real fonts: `ArabicJoining` (Noto Naskh Arabic), `RightToLeftWords` (Hebrew and Arabic).
- Hyphenation with the dictionaries of LOU-1486: `Hyphenation`, `HyphenationOpportunity` (English, and German with two-byte letters).
- `Invariants`: the randomized check, 3,500 rounds in under 0.1 s. A one-off run of 350,000 rounds with another seed also passed. A second one-off, 1,000,000 texts with a shaper that depends strongly on its context, gives 0 lines with missing or extra text on this head (138,132 before the two review fixes).
- `TestShapeResultViewSnappedWidth`.

I also ran 41 deliberate mistakes in the port (as of `5e804b05`) against the tests (one at a time, each restored). 31 are caught. The other 10 I could not make any test tell apart from the port; the reasons are from reading the code:

- the limits in `Hyphenate` counted in bytes instead of UTF-16 units, and the leading-space skip: `Hyphenation` applies the same limits and trims the word itself;
- `offset - 1` as a byte step in the line-end loop: the iterator steps over a partial character (a case with a two-byte letter is in the table anyway);
- the clamp at zero of :325: it only shows with a line end of zero width;
- the run-end handling at the range end (:484-491) and the whole-range branch of `ShapeToEnd` (:685-687): the paths before them already give the same values.

WPT tests this class is for, proven by unit tests only here; they turn green with PR 2 and S3: `css-text/line-break/line-break-shaping-001`, `css-text/overflow-wrap/overflow-wrap-shaping-001` and `-002`, `css-text/hyphens/hyphens-shaping-001`.

## Gate

`MAX_SLOTS=4 python3 scripts/wpt-gate.py --out <dir> <worktree> css-text` on head `5e8470d1`, merge-base `79207eb8`: **exit 0**. 355 tests of css-text fail at the merge-base and the same 355 on the branch; no new failure and no new pass, as expected.

All unit tests of `pkg/text` pass.

## For other tickets

- `isShapingBreakableSpace` here and `isBreakableSpaceOrOtherSeparator` in `pkg/layout/line_breaker.go:27` are the same predicate. `pkg/layout` is another lane's, so PR 2 should keep one (in `pkg/text`) and delete the other.
- `pkg/text/shape_result_test.go` changed too (test only): `arabicFont` now uses a shared `wptFont` helper that the new tests also use.
- `populateRunInfoParts` in `shape_result_view.go` scans every run of the source result for each segment. With a paragraph-long result that is a cost per line once PR 2 calls the breaker.
- `utf16Length` here, `lengthOfContents` in `pkg/js/dom_selection.go` and `UTF16OffsetToByteOffset` in `pkg/html/dom.go` have a similar loop over UTF-16 lengths. One shared helper needs files outside this lane.

## Review

Claude `/code-review high`, 3 rounds. Round 1: the two missing-text cases above (fixed, RED test first) and two misleading comments (fixed). Round 2: the comment on how exact a fit is (fixed, with a test). Round 3: no bug, two wrong comments (fixed in `5e8470d1`, comments only, not reviewed again). Not done here: the two dedupes under "For other tickets", which need files of other lanes.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
