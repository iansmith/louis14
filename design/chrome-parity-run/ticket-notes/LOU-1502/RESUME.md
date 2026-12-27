# LOU-1502 status (2026-12-26): DONE, waiting for the orchestrator to merge

PR https://github.com/iansmith/louis14/pull/795, head b59dc72d, merge-base 4b992ec4. Gate exit 0 on that head (8 sections, same fail lists), 26/26 mutations caught, test merge with master fddcdb48 passes, two review rounds done, PR text current. Nothing is left to do here except the merge, which is not this lane's. The follow-ups are in the PR text. Everything below is history.

# STATUS 2026-12-26 14:05: implementation done, UNCOMMITTED in the worktree; NEXT: /simplify, commit A = RED `pkg/text/upright_zero_advance_test.go` alone, commit B = everything else, gate (8 sections, 4 parts), push, PR, link, /code-review high.
# Results: compute ON DEMAND (`ensureItemsShaped`; eager cost 5.4% CPU, up to 8.9%; on demand x1.000, images identical). Unit tests 1281 pass (`~/lane-scratch/LOU-1502/layout.sh <worktree>`). All stop rules mutation-checked (`mut.py`). Agreement: 0 unexplained; WPT differences all item-side = Chrome.

# LOU-1502 (S2 PR 1): `InlineNode::ShapeText` across inline items — resume notes

Written 2026-12-26 at a handover (lane moved from Fable 5.2 to Opus 5.6 on the orchestrator's request).

## MILESTONE 2026-12-26: commits A (7ee2f37f RED upright) and B (implementation) made; NEXT: gate 8 sections in 4 parts, push, PR, link, /code-review high

## MILESTONE: PR #795 open at b2d1585b, gate exit 0 (8 sections, same fail lists). NEXT: /code-review high 795 (max 3 rounds), then clean ~/lane-scratch/LOU-1502 and report

## MILESTONE: review round 1 on #795: 2 real bugs (3 font props not inherited; stale first-line result), RED + fix in the tree uncommitted, then /simplify, commit RED, fix, push, round 2, re-gate

## State

- Worktree: `/home/ubuntu/.t3/worktrees/louis14/t3-3990bb9f-568b8af9e2545be8`
- Branch: `feat/LOU-1502-shape-text`, cut from `origin/master`
- Head: `4b992ec4f769867ad71f1bbdf2f7f3ce949e0bb8` (= merge-base = master; **no commits of mine yet**)
- `scripts/setup-worktree.sh "$PWD"` has run: "207 fonts linked, 30 testdata support paths linked, mazzy resolved"
- Baseline for the gate exists: `/home/ubuntu/louis14/scratch/baseline-4b992ec4`
- Working tree: **clean**. No tracked edits, **no untracked files**. `wip.patch` next to this file is empty (0 bytes).
- Builds: unchanged from master, so yes; **I have not run a build, a test, a gate, a Chrome measurement or a perf measurement.**
- No background command, review, subagent or scratch tree of mine exists. No PR, nothing pushed.

Everything so far was reading. Nothing is done from the work list; the findings below are what the reading produced.

## Task (short)

Read first, in full: `/home/ubuntu/louis14/docs/plan-2026-12-22/briefs/COMMON.md`, the worktree `CLAUDE.md`, `/home/ubuntu/louis14/docs/plan-2026-12-22/briefs/S2.md` (**PR 1 only**), and the orchestrator's task message at the top of this thread (it has changes that are newer than the brief). One PR, never merge.

Files I hold: `pkg/layout/{inline_item,inline_layout,bidi,engine,font_orientation_segments}.go`, new `pkg/layout/{inline_node,inline_item_segment}.go`, tests.
Read-only: `pkg/layout/{line_breaker,line_breaker_ruby,inline_item_result,inline_layout_ruby,line_truncator}.go`; `pkg/render`; in `pkg/text` only a bug a RED test shows, and never `shaping_line_breaker.go`, `shape_result_view.go`, `shape_result_test.go` (LOU-1497). Another file needed: stop and report which and why.
Do not call `ShapeResult.ApplySpacing` (S4).

## What I found in Blink (not in the code yet)

Chrome 159 = `feb46ee808abee961e9321277b70b55697d3f8ad`, files under `/home/ubuntu/lane-scratch/plan-2026-12-22/b159/`; pin = `a9f50e522efa9005e6ec765a9a785c74f5c2c86b` at `/home/ubuntu/blink-a9f50e52`. Lines below are 159 unless marked "pin". **Re-open each line before citing it in code**; I read them but copied line numbers by hand.

`third_party/blink/renderer/core/layout/inline/inline_node.cc`:
- `InlineNode::PrepareLayout` :648 — CollectInlines, SegmentText, ShapeTextIncludingFirstLine (pin :663).
- `ReusingTextShaper::Reshape` :298 — `data_.segments->ShapeText(...)` when segments exist, else `shaper_.Shape(font, direction, start, end, range)` with the start item's `CreateRunSegmenterRange()` and `range.end = end_offset`.
- `ShouldBreakShapingBeforeText` :472 — different `Font`, different direction, or `!EqualsRunSegment`.
- `ShouldBreakShapingBeforeBox` :494 — inline-start padding, margin or border, or `vertical-align` not baseline. `ShouldBreakShapingAfterBox` :512 — the inline-end ones.
- `FirstLineNeedsReshape` :554 — fonts differ.
- `InlineNode::SegmentText` :1203 — `SegmentBidiRuns` (:1323), `SegmentScriptRuns` (:1213), `SegmentFontOrientation` (:1279), then `segments->ComputeItemIndex(items)`.
  - `SegmentScriptRuns`: for 8-bit, non-bidi text it sets one Latin / Keep / kText range on every text item (`InlineItem::SetSegmentData`, pin `inline_item.cc:187`) and leaves `segments` null. Otherwise it runs a horizontal `RunSegmenter`; one range covering everything → `SetSegmentData`, no segments; else `segments->ComputeSegments`.
  - `SegmentFontOrientation`: only in a vertical typographic mode, for text items whose font orientation is `kVerticalMixed`; creates segments if missing (`Append(text_length, item)`) and calls `AppendMixedFontOrientation(text, item.Start, item.End, segment_index)`.
- `InlineNode::ShapeText` :1541-1785 — the loop:
  - skips non-text and empty items; `is_next_start_of_paragraph` follows `IsForcedLineBreak` unless the item is opaque;
  - from a text item scans forward and stops at: a control item (:1627); a text item where `ShouldBreakShapingBeforeText`; a text item starting with ZWNJ (:1644); an open tag where `ShouldBreakShapingBeforeBox`; a close tag where `ShouldBreakShapingAfterBox`; anything else (`else break`, :1657) — atomic inline, float, out-of-flow, ruby column, bidi control;
  - shapes `[start_item.StartOffset, end_offset)` once;
  - one item: it keeps the result. Several: `ShapeResult::CreateEmpty` per text item and `CopyRanges`; with ligatures, `EnsurePositionData`; the comment there says the SafeToBreak API is not used "because this is not a line break"; a glyph of several characters stays with the item that holds its first code unit;
  - letter and word spacing are applied at :1716-1726 — **S4 takes this; leave a comment there, keep the arithmetic**.
- `ShapeTextForFirstLineIfNeeded` :1787-1855 — only if the first-line style differs from the block's; copies the items with `SetStyleVariant(kFirstLine)`; a `text-transform` difference gives a transformed `text_content` and an offset map (this is what LOU-1403 waits for; PR 2 closes it, I only have to build the function so that it can); clones the segments; reshapes when `needs_reshape || FirstLineNeedsReshape`; stored as `data->first_line_items_`.
- `ShapeTextIncludingFirstLine` :1857 — `UpdateIndex`, `ShapeText`, `ShapeTextForFirstLineIfNeeded`.

`inline_item_segment.cc` (read in full at 159): `PackSegmentData`, `UnpackSegmentData`, `ToRunSegmenterRange`, `Clone`, `OffsetForSegment`, `Ranges`, `ComputeSegments` :153, `AppendMixedFontOrientation`, `PopulateItemsFromFontOrientation`, `Split` :216, `AdjustOffsets`, `ComputeItemIndex` :231, `ShapeText` :246. Class layout in pin `inline_item_segment.h`: `end_offset_`, packed `segment_data_` (script, font fallback priority, render orientation); `InlineItemSegments` has `segments_` and `items_to_segments_`.
`inline_item.h` (pin :252-266): `SegmentData`, `SetSegmentData`, `CreateRunSegmenterRange`, `EqualsRunSegment`; `segment_data_` at pin :309-310. `inline_item.h` and `inline_node.h` are **not** in the 159 tree: fetch from `raw.githubusercontent.com/chromium/chromium/<SHA>/<path>` if cited at 159.

`platform/fonts/font_description.cc` pin :136-157, `FontDescription::operator==`: family list, locale, sizes, size_adjust, letter_spacing, word_spacing, font_selection_request, fields, feature and variation settings, palette, alternates. **CSS `direction` is not part of it.**

Consequence I worked out, not verified by a run: in a fresh layout Blink's `segment_data_` is the same for every text item (the one range, or 0 when segments exist), so the "run segment" stop rule (`!EqualsRunSegment`) can only fire on hand-built or reused items. Its test has to build items with different segment data directly.

Not read yet: `inline_node_test.cc` in the pin tree (`/home/ubuntu/blink-a9f50e52/third_party/blink/renderer/core/layout/inline/inline_node_test.cc`) — its ShapeText cases are to be ported.

Nothing was measured in Chrome yet.

## What I found in louis14 (not in the code yet)

- `collectInlineItems(wdm)` in `pkg/layout/inline_layout.go` (~:1856): `CollectInlines` → `ResolveBidiLevels[Plaintext]` → `StripBidiControls` → `SplitItemsAtLevelBoundaries`; returns early when there are no items. This is where the new call goes, after `SplitItemsAtLevelBoundaries`. `prepareInlineItems` caches the result per `BlockLayoutAlgorithm` (`bla.inlineItemsCache`), so one IFC is collected once per algorithm object.
- Other paths that break lines on the same data: `countLinesForWidth` (`inline_layout.go:25`, text-wrap balance, its own `LineBreaker` on the same `itemsData` — gets shaped items for free) and the ruby sub-line breaker (`line_breaker_ruby.go:36`, built on `subData`).
- **`measureInlineMinMax` in `pkg/layout/min_max_sizing.go` (:701) calls `CollectInlines(node)` directly — no bidi resolution, no `collectInlineItems` — and builds its own breakers (:744, :778). That file is not in my list.** So this path does not get shaped items unless the results are computed where the data is built or on demand. Nothing reads the results in production in PR 1, so it does no harm now; it must be in the PR text as a thing PR 2 has to settle, or reported if it turns out to need an edit there.
- Main line loop `inline_layout.go` ~:925-1000: `lb.useFirstLineStyle = isFirstLine && bla.node.FirstLineStyle != nil`, `lb.NextLine(&line)` at ~:951, `line.justify` at ~:1242. The agreement check belongs right after `NextLine`, before justification.
- First-line style: `firstLineStyleResolver` (`newFirstLineStyleResolver(firstLineStyle, containerStyle, fonts)`, `open`, `visit(item)`), `inline_layout.go` ~:2293-2440; the breaker's `measuringStyle(item)` (`line_breaker.go:387`) uses it.
- `pkg/layout/font_orientation_segments.go` has `segmentFontOrientation(content, size, style, wdm, bidiLevel, fonts) []orientationSegment`, which cuts one **fragment's** text for painting. Callers: `inline_layout.go` (~:3157, ~:3179), **`inline_layout_ruby.go:532` (read-only for me)**, tests, and a comment in `line_truncator.go`. Because a read-only file calls it, it cannot be renamed in this PR.
- `bidi.go`: `SplitItemsAtLevelBoundaries` (:1121), `splitTextItem(item, start, end, level)` copies the item struct for each piece (so a new field on `InlineItem` is copied too: a shape result must be set after splitting, which the call order gives).
- The breaker's measuring (`line_breaker.go`, read-only): `measureTextContent` (:1246) strips U+00AD (`shownText`) and adds `letterSpacing*(runes-1)` and `wordSpacing*count(" ")`; `measureRun` (:3916): upright → `font.MeasureTextVertical` (rounds with `FromFloat64Ceil`), mixed → sum of orientation runs shaped apart, else `font.MeasureText`; `measureItemTextAt` (tabs, `letterSpacingBeforeControl`); `applyCrossSpanKerning` (:3562) runs across zero-size open/close tags, stops at `isBidiBoundary` tags (:3744), merges only when all items are level 0, uses `canMergeShapingContext` (:3778) and `canKernWithNeighbors` (`!keepsSize && !hasUprightCharacter`), sets `r.softHyphenSpacing`, adds `r.hyphen.advance()`.
- `canMergeShapingContext` also compares `Style.GetDirection()` and `BidiLevel`, and letter/word spacing. The `GetDirection` part is stricter than Blink's font equality.
- `InlineItemResult` fields the agreement check needs (`inline_item_result.go`, read-only): `TextStart/TextEnd`, `InlineSize`, `keepsSize`, `hyphen` (its advance is inside `InlineSize`), `softHyphenSpacing`, `justified`, `expansions`, `noShapeResult`, `RubyColumn` (sub-lines), `Style`, `hasOnlyPreWrapTrailingSpaces`.
- `pkg/text` API: `NewHarfBuzzShaper(text)`; `Shape(font, description, direction, start, end) *ShapeResult`; `ShapeSegments(font, description, direction, start, end, segments []RunSegmenterRange)`; `FontDescription{Size, Features, Orientation}`; `RunSegmenterRange{Start, End, Script, RenderOrientation, FontFallbackPriority}`; `NewRunSegmenter(text, orientation)` / `Consume()`; `NewOrientationIterator(text).Consume()`; `ShapeResult`: `StartIndex`, `EndIndex`, `NumCharacters`, `Direction`, `Width`, `SnappedWidth`, `CopyRange(start, end, target)`, `CopyRanges([]ShapeRange)`, `SubRange`, `EnsurePositionData`, `CachedPositionForOffset`, `CachedWidth(start, end)`, `Clusters()`.
  - **Open:** the constructor I saw is the unexported `newShapeResult(startIndex, numCharacters, direction)`. `CopyRanges` needs empty targets (Blink `ShapeResult::CreateEmpty`). Check `pkg/text/shape_result.go` for an exported way to make one, and for the `ShapeRange` struct. If there is none, that is a `pkg/text` addition that the file rules do not cover → `SubRange` may do instead (check whether it keeps a ligature glyph with the item that holds its first code unit, as `CopyRanges` does); if not, stop and report.
  - `text.GetFontFeatures` (`pkg/text/font_features.go:59`): its comment says the ligature features Blink's `FromFontDescription` turns off under letter-spacing and `text-rendering: optimizeSpeed` (:53-87) are **not ported**. So ligatures stay on under letter-spacing today; S2 says keep what `pkg/text` does. Mention in the PR.
- Test helpers to reuse: `describeInlineItems(t, style, content)` in `control_items_test.go` (`html.Parse(ahemBlockPage(style, content))`, `buildTestTree(doc.Root.ElementByID("m"), css.ApplyStylesToDocument(doc, 800, 600))`, `CollectInlines`); `NewLayoutEngine(800, 600).Layout(doc)`; `orientationTestStyle`, `orientationTestLines` in `font_orientation_segments_test.go`; `shaping_context_locale_test.go`. `lineWork *int` is an existing package variable a test sets: the model for the agreement-check hook. `pkg/layout` has no `TestMain` (grep found none).

Still unread: `pkg/layout/engine.go` (`visualShapeResult`), `hyphen_result.go` and the other U+00AD places in `line_breaker.go`, how `text-combine-upright` is measured today, the perf-pages directory `~/lane-scratch/plan-2026-12-22/handoff/T1/perf-pages` (skip `r_master`) and how T1 measured, `scripts/wpt-gate.py --help`.

## Decisions so far, with reasons (none is in code; all can be changed)

1. **Where the data lives, as in Blink:** `InlineItem.TextShapeResult *text.ShapeResult` plus a segment-data field for `EqualsRunSegment`; `InlineItemsData.segments *InlineItemSegments`; `InlineItemsData.firstLineItems *InlineItemsData` (Blink `first_line_items_`). Reason: mirror Blink's vocabulary and placement.
2. **Name of the item-level orientation step:** not `segmentFontOrientation` (taken by the fragment-level function, which a read-only file calls, so it cannot be renamed here; one definition per name). Give Blink's `InlineNode::SegmentFontOrientation` step a distinct name (e.g. `segmentItemsFontOrientation`, or keep it inside `segmentText`), with a comment saying which Blink function it is, and say in the PR that the fragment-level function is to be renamed or removed by PR 2 / S3.
3. **`shouldBreakShapingBeforeText`:** keep the `BidiLevel` comparison (not only direction) and the stop at open/close tags whose style `isBidiBoundary`, each with a comment naming the Blink line it stands in for (`else break` 159 :1657; `item.Direction() != start_direction`). louis14 has no `kBidiControl` items, so these are the stand-ins. **Undecided:** call `canMergeShapingContext` for the font part (no duplicate logic, PR 2 moves its body when it deletes `applyCrossSpanKerning`; but it carries the `GetDirection` strictness that Blink does not have) or write the Blink-exact font comparison (would duplicate). I leaned to calling it and naming the divergence in the PR; the agreement check will show whether it matters.
4. **Agreement check:** a package-level hook (as `lineWork`), called in `inline_layout.go` after `lb.NextLine(&line)` and before justification; nil in production. A `TestMain` in a test file switches it on for the whole package, runs the tests, then reports. Per text result: `item.TextShapeResult.CachedWidth(TextStart, TextEnd)` (the first-line items' results on a first-line-styled line) plus the breaker's spacing arithmetic (`ls*max(visibleRunes-1, 0) + r.softHyphenSpacing + ws*count(" ") + letterSpacingBeforeControl + r.hyphen.advance()`) against `r.InlineSize`; skip non-text results, `keepsSize`, `noShapeResult`; decide about ruby sub-lines. Every difference goes in the PR with Chrome's value from `/home/ubuntu/lane-scratch/plan-2026-12-22/chrome159.sh dump FILE.html [WxH]` and which side is right. Places I expect differences: LayoutUnit snapping at different split points, `MeasureTextVertical`'s ceil, U+00AD stripped versus shaped in place, the breaker merging only at level 0, the `GetDirection` strictness, upright and rotated runs shaped apart, min-content `keepsSize`.
5. **Cost:** measure before and after on the perf pages. More than a few per cent of the total → compute the results only when asked for (a test, or PR 2), and say so in the PR. Lazy computing on the data would also cover the min/max path without an edit in `min_max_sizing.go`.
6. **Soft hyphen:** Blink shapes U+00AD in place with zero advance. Test that it measures zero inside a word and does not change kerning or ligatures against Chrome. An advance from the shaper is a `pkg/text` bug: RED test, name it in the PR.
7. **Out of scope, to be said in the PR:** reuse of previous results / `NGShapeCache`, `TextAutoSpace` (S6), Han kerning (S7), symbol markers (`CreateForSpaces`; leave `list_marker.go`), `ReportLetterSpacing`, text-combine `override_font` (keep what `text-combine-upright` does today and say what I did).

## Exact next step

1. Read `pkg/text/shape_result.go` for `ShapeRange`, `CopyRanges` and a way to create an empty result (the open point above). This decides whether the design needs a `pkg/text` change, so do it before writing any test.
2. Read the ShapeText cases of `inline_node_test.cc` (pin tree) and `engine.go`'s `visualShapeResult`, `hyphen_result.go`.
3. Write the RED tests in new files `pkg/layout/inline_node_test.go` and `pkg/layout/inline_item_segment_test.go`:
   - one test per stop rule that fails without the rule: control item (`<br>`), different font or size, different direction or level (RTL next to LTR), run segment (hand-built items), ZWNJ at an item's start, open and close tag with padding / margin / border / `vertical-align: super`, atomic inline, float, out-of-flow, ruby column;
   - `f<span>i</span>` with a ligature font (glyph stays with the first item, the second gets none); `A<span>V</span>` kerning (the two item widths sum to "AV" shaped whole);
   - multi-byte text next to a tag (offsets are UTF-8 bytes); soft hyphen measures zero; `::first-line` with another font size; upright next to rotated in vertical text;
   - `ComputeSegments`, `Split`, `ComputeItemIndex`, `Ranges`;
   - the agreement check.
4. See them fail for the right reason (`GOTOOLCHAIN=go1.26.2 /usr/local/go/bin/go test ./pkg/layout -run <names> > <file> 2>&1`), run `/simplify`, then build && vet && tests && commit (RED), with the trailer `Co-Authored-By: <model> <noreply@anthropic.com>` that the session's attribution reminder gives.
5. Implement `inline_item_segment.go`, `inline_node.go`, the fields, the call in `collectInlineItems`; `/simplify`; commit. Then: agreement differences against Chrome, perf numbers, gate (css-text, css-inline, css-ruby, css-writing-modes, css-multicol, css-fonts, css-text-decor, css2 over up to 4 commands with `MAX_SLOTS=4` and own `--out`, css-text and css-writing-modes in different parts; no WPT result may change in either direction), push, PR, `link_pull_request`, `/code-review high <PR>` with "read via git show/diff or a scratch worktree; never checkout in ~/louis14" (at most 3 rounds), final report as COMMON.md "Finish" point 6.

Keep this file current at each milestone (RED commit, implementation, gate, review).
