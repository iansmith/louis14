# LOU-1513 RESUME (2026-12-26, finished; waits for the orchestrator's merge)
Worktree /home/ubuntu/.t3/worktrees/louis14/t3-62c9a285-58e1f015f29b6e7d, branch feat/LOU-1513-breaker-reads-shapes
Head ded8feec, PUSHED. Merge-base 2c99ef17 (master merged in by 4b7fa9c4). PR #800. Merges cleanly with master b8cfdbf3; build, vet, layout/text/render tests ok there.

## State
- Gate on ded8feec, all four parts exit 0 (sections as in the PR). 17 fixed, 4 allowed new failures: css-text shaping-009, -010, -011, white-space-vs-joiners-002.
- /code-review high: 3 of 3 rounds used. The round 3 fix (ded8feec, two lines) has had no review after it.
- NEXT: nothing here. The orchestrator checks and merges. Then LOU-1403 (PR B) from master.

## Follow-ups from the reviews
- LOU-1403: `first` items of a ::first-line with a text-transform are shaped without the typed bidi controls (strippedControls is not copied, shapeTextForFirstLineIfNeeded); only tests read them now.
- pkg/render/render.go:4840 has a stale comment ("Layout shapes upright text as horizontal text").
- A space beside a typed bidi control at a line edge (`&#x2066; AB`): taken off the line, counted in the block's width (324 / line 272, Chrome 324 for both). Same at the merge-base.
- text-indent is applied to the anonymous block of text AFTER a block child (Chrome: only the first line). Same at the merge-base.
- `A&shy;<bdi>i</bdi>` with a hyphen wider than the rest wraps although it fits; a soft hyphen before a typed PDI at the text's end makes two lines (Chrome one). Same at the merge-base.
- S4: letter-spacing over tags, after the last letter, on bidi controls in sizing. text-rendering: optimizeSpeed ligatures not ported. Small-caps widths differ from Chrome, before and after.

## /simplify: skipped on purpose (report as follow-ups)
- NewLineBreaker's fonts parameter is only passed on now (exported signature); Font.UprightVerticalAdvances/MeasureTextVertical/ShapeAdvances (font.go) have only test callers.
- applyFirstLineStyles resolves the first-line styles again that item.onLine(true) has (LOU-1403 touches it); countLinesForWidth (text-wrap: balance) never sets useFirstLineStyle (older).
- Tabs have no shape result: ShapeResult::CreateForTabulationCharacters is not ported.
- Inline content is shaped once for sizing and once for layout; the hyphen is shaped per line.
- Arabic with word-break: break-all, 1000 words at 100px: 1.1 s -> 2.0 s: an unsafe candidate end is reshaped each time (S5 takes it away). Hebrew 0.295 -> 0.147, Arabic 1.59 -> 0.71, Latin break-all 0.194 -> 0.130 s.

## Decisions
- Fragments get a result from 0 covering their own text (fragmentShapeResult, coverText; soft hyphens dropped); coverText is marked S3 (LOU-1292).
- An unsafe line END is always reshaped (shapeLineAt, "S5 replaces this"); START only at a wrapped line's start. Truncator and break-at-previous do not reshape (as Blink).
- Spacing stays arithmetic on top (textSpacing, "S4 replaces this"): A<span>V</span> with letter-spacing 10px is 260, Chrome 280, as before.
- First line whose text differs: onBlockText in inline_node.go shapes the block's text in the first line's style, marked "LOU-1403 replaces this". Say so in the PR.
- r.Item stays the block's item (maps keyed by it); item.onLine(first) gives the shaped one.
- Agreement test removed: its two sides are one now. Its three known differences: line edges inside joined shaping (tested), Arabic over a tag at a level other than 0 (tested), first line with other text = LOU-1403.

## More Chrome 159 numbers (200px unless said; | = next line; chrome/widths*.html)
A<span>V 125 135; spans "A V  A V" 572, min 260; A&shy;<span>V</span> x 428; embed 141 135; of|f|ice spans 315 0 205; A<span 100px>V 141 68;
Kufi ع x3 over tags 103 119 123; AVAV break-all 141|135|141|135; office width 0 break-all o115|ff142|i64|c98|e107 (ours o|f|f|i|c|e: S5), 400px 315|205;
::first-line 300px: 187 202, next lines 260, min-content 389; ruby base 125 135, annotation 127.5 132.5; justify 700px last line 125 135 440.

## For the final report
- Brief wrong: ruby sub-lines are made in line_breaker_ruby.go, not inline_layout_ruby.go; the lazy flag was InlineItemsData.shaped; ::first-line {none} claim of
  the stopgap comment is not Chrome's behaviour; comparing bidi direction only is unsafe without the stop at a bidi-boundary tag.
- S3 gap: fragments painted as strings (shadow, RTL, vertical, spacing, highlights) of an item split inside a ligature or joined letters still draw their own string;
  watch WPT bidi-normal-005, bidi-unset-005/006 in the gate.
- S4: letter-spacing over tags, ligatures under letter-spacing. pkg/text unchanged so far (lane LOU-1519 edits shape_result.go, shape_result_view.go: keep any fix small, name it).

## Scratch kept in ~/.claude/ticket-LOU-1513/scratch
before.txt, zz_snapshot_test.go.txt, render-before, ed.py (edit helper), red.txt (RED run), testcompile.txt. /tmp/claude-lou1513 has the same; its s1-s6.py are applied, never re-run.

## Split
A (LOU-1513): breaker, fragments, min/max, ruby, truncator, hyphen read item results; old measuring, lazy switch,
  lineBroken and agreement test go. First line reads firstLineItems results only where TextContent is the block's;
  otherwise measured as today, marked "LOU-1403 replaces this". Paint stopgap stays.
  Files: held pkg/layout list + line_breaker_ruby.go; comments in types.go:98, layout_result.go:695,725.
B (LOU-1403), after A: InverseMapOffset, breaker/fragments read the transformed first-line text, stopgap removed.
  Files: inline_node, line_breaker, inline_layout, paint_layer, render.go, shape_result_bloberizer_test.go:373
  + pkg/wtf/text_offset_map.go. text_offset_range.go / selection_paint.go only if we want better than Chrome.

## Chrome 159 (chrome/firstline.html, chrome/caret.html here; client rects, 20px Noto Serif)
- straße ::first-line uppercase: 128 = STRASSE. Next line starts at the right character.
- block uppercase + ::first-line none: 111 = HELLO ABC, uppercase STAYS (same for a span's own uppercase).
- he<span>llo</span> capitalize: 92 = Hello, not HeLlo (98). uppercase block+first-line, p none: uppercase.
- Range rects and caretRangeFromPoint on such a first line use the first-line offsets unmapped (off by one per ß).
- 200px: A<span>V 260; direction:rtl alone 260; embed ltr or rtl 276; A&shy;V 260; office, of&shy;fice, of<span>f</span>ice 520.

## Traps for A
- louis14 has no bidi control items: direction instead of level needs the stop at an isBidiBoundary tag kept (embed = 276).
- shapeResultCovers (render.go) wants a result from 0 as long as box.Text. Views start at the item offset and include
  U+00AD, which fragment text lacks: rebase and drop those in layout, or paint falls back to strings silently.
- CachedWidth ceils to 1/64; today's widths are float sums.
- floats, atomicLayouts, positioned maps, nodeTextOffsets are keyed by *InlineItem of data.Items, not the first-line copies.
- ruby_utils.go:1990 calls measureItemText: keep its signature or that file is needed too.
- Seven test files build a LineBreaker without shaped items (list in the report).

## Orchestrator's answer (2026-12-26): split approved, PR A = LOU-1513 now; do NOT begin LOU-1403
- Extra files for A: line_breaker_ruby.go; ruby_utils.go only if measureItemText cannot sensibly keep its signature (no wrapper just to avoid it);
  comments in types.go, layout_result.go. pkg/render not changed at all in A.
- Widths: item result's inline size = shape result's SNAPPED width (cite SnappedWidth + line_breaker.cc 159), min/max too. A flipped WPT test is never explained by 1/64 alone: trace.
- Bidi: compare direction, keep the stop at a bidi-boundary tag (comment: stands in for bidi control items). 260/276 become tests.
- Paint must not fall back to strings: rebase result to fragment text in layout (soft hyphens too). Test + count before/after on same pages: line's first/middle/last item, soft hyphen, item after a tag. Counts in PR.
- Soft hyphen: test our shaper first (A&shy;V 260, of&shy;fice 520). pkg/text fault may be fixed with its test.
- First line whose text differs: measured as today, "LOU-1403 replaces this"; PR says what measures it (old functions still go).
- Maps keyed by *InlineItem read with block's item on a first line: test float, atomic, positioned with ::first-line font.
- Speed numbers in PR. Gate, /simplify, max 3 code-review rounds, no merge.
### For LOU-1403 (PR B, own branch from master after A merged; orchestrator starts it)
- Files: + pkg/wtf/text_offset_map.go and test. Copy Chrome's UNMAPPED selection/caret offsets (FirstLineOffsetMap's one caller is the break token, line_breaker.cc:4807 159).
  An offset past the end of the block's text must be clamped, never panic. ::first-line none leaving uppercase in place is the contract.
