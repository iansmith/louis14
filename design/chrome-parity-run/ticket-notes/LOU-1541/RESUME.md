# For the LOU-662 lane: whole-pixel advances and nearest-pixel x (written 2026-12-27)

All of this was measured on branch `wip/emphasis-marks-shape-result` (= 2e2157d3b, on master 6b29ea54): the
emphasis marks drawn from the shape result, centred by their ink. It was not measured on plain master.

**The measurement.** Mark at 16.000, ruby glyph at 15.984.
- Test text-emphasis-position-under-left-001.xht draws the marks; its reference draws the same mark as ruby.
- I put a temporary print of fontID, glyphs and positions before DrawGlyphs in Renderer.drawBlobRun
  (pkg/render/shape_result_bloberizer.go) and ran the one test; the print is removed.
- Mark U+25CF at 10px, unhinted advance 6.047: ruby at x = 15.984 (= 1023/64), drawn at pixel 15; mark at 16.000,
  drawn at 16. Chrome 159 paints test and reference the same, both at 16.
- Second case, "^" at 8px in Noto Sans CJK JP (text-emphasis-property-002): ruby 13.781 (drawn 13), mark 14.000.
- On master mark and ruby have the same fractional x, so both are floored to the same pixel and the tests pass.
- Chrome 159 shots of these pages: ~/lane-scratch/lou1541/reg/*.png; ASCII viewer cmp.py there
  (`python3 cmp.py x0 y0 x1 y1 files`). louis14's: <worktree>/output/reftests/<name>_{test,ref,diff}.png;
  ~/lane-scratch/lou1541/pdiff.py <name>... prints the differing pixels (run it in the worktree root).

**Where mazarin floors x.** mazarin/textshape/draw_impl.go: splitPenX (:1538) returns floor(x) and the fraction.
Callers: DrawGlyphs (:1711, each position's device x) and :1510 (strings). Device y is rounded.
pkg/render's slantedPenOffset (render.go) moves slanted runs so that they match that floor; it must go or change
when the floor does. Text draw calls in pkg/render: drawTextRuns (render.go), drawBlobRun
(shape_result_bloberizer.go), glyph_blur_context.go:51, :58, :69.

**The experiment.** nearest-pixel-experiment.patch in this directory (also in ~/lane-scratch/lou1541/). It applies
to 2e2157d3b: subtracts slantedPenOffset from the x of upright runs and drops it for slanted ones. It does not
touch glyph_blur_context.go. It is a probe, not a proposed fix. Results: ~/lane-scratch/lou1541/exp-nearest/.

Fixed by it (the 4 that fail on the marks branch and that Chrome passes, all css-text-decor):
- text-emphasis-position-under-left-001.xht, text-emphasis-position-under-right-001.xht
- text-emphasis-property-002.html, text-emphasis-style-property-002.html

Broken by it (Chrome passes them, they fail alone too):
- CSS2/colors/color-applies-to-001.xht and -002.xht: 110 px, one letter 1px off (x 46-56). The test splits
  "Filler" and " Text" into two cells, the reference has one text, so the second part starts at an unhinted
  fractional width. I expect whole-pixel advances to fix it; NOT proved.
- css-pseudo/selection-intercharacter-011.html and -012.html: 3 px, max difference 13, at x = 317, y 105-107, at
  the edge of a selection background. Cause not looked into.

css-text-decor: 32 failing at the merge-base, 40 on the marks branch, 58 with the experiment.
- css-text-decor-fails-marks-branch.txt (the 40) and css-text-decor-fails-nearest-pixel.txt (the 58), here.
- The new ones are vertical emphasis tests that wpt.fyi says Chrome fails (gate: "allowed"). In the three I looked
  at (text-emphasis-style-property-003, -position-property-003, -ruby-003) the marks are 1px across the line from
  the reference's ruby. Cause not analysed.

Unit test that panicked: pkg/render TestAhemGlyphNoFractionalSeam (frac=0.0): deviceHomography
(tracking_draw_context.go:161) asserts a *trackingDrawContext, and the test passes a plain DrawContextImpl
(slantedPenOffset -> drawContextAffine). The panic stopped the package, so the other pkg/render tests did NOT run
with the experiment.

# For the emphasis marks ticket (blocked by the above)
- Code and tests: branch wip/emphasis-marks-shape-result (2e2157d3b; RED commit a191846ab). PR #818 no longer has them.
- Allowed failures there, to explain in its PR: text-emphasis-position-{over,under}-{left,right}-002.xht. In a local
  Chrome 159 with the repo's Ahem, over-left-002 and its reference are identical images.
- Review findings (/code-review high round 1), none applied:
  1. drawEmphasisMarks shapes the mark with layer.FontFeatures only. The @font-face font-feature-settings descriptor
     and font-variant-alternates that master applied (shapeFeatures) are lost. CONFIRMED in Chrome 159: a face with
     descriptor "sups" and text-emphasis "1" paints the superscript 1, horizontal and upright vertical
     (~/lane-scratch/lou1541/chrome/feat.{py,html,png}). The features depend on the face that has the mark.
  2. text_emphasis.go: the shortcut NumGlyphs() == rune count is wrong for a ligature plus a character of two glyphs.
     Right condition: each character has exactly one glyph. A scan of ~/louis14/fonts (without CJK and Condensed)
     showed only fonts whose "fi" is one glyph in what I looked at, so test it with a made-up result.
  3. isTextContent8Bit does not see <wbr>, isolates, a block in an inline or lines in another fragmentainer, and walks
     the block for each fragment with a ligature. Better computed in layout and carried on the fragment.
  4. stringEmphasisMarkMiddles drifts in synthesized small caps and word-spacing-only text (string path).
  5. sideways_emphasis.go:64-67 "was not reproduced against Chrome" is out of date once the marks are ported.
- Follow-ups seen: cross-line position of marks in vertical modes differs from Chrome by 2-5 px; text-emphasis-color of
  highlight pseudo-elements is ignored (highlight_painter.cc:161-164 @ feb46ee8); text-emphasis-style strings are
  lowercased (GetTextEmphasisStyle, css/style.go); textshape has no box of a slanted outline ("^" 2px left at 27px).

# Caret (PR #818), done 2026-12-27, not merged
Head c8105d629, gate PASS on it. Files: pkg/render/frame_caret.go, frame_caret_offset_test.go. 3 review rounds used.

Follow-ups, measured in Chrome 159 unless noted (none filed):
- The caret at the ends of a text against its line's direction (AdjustInlineCaretPositionForBidiText, inline_caret_position.cc:247 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Chrome's values are in TestFrameCaret_OffsetInShapedText, flag againstLine.
- An offset inside a grapheme should move to the grapheme's end before the fragment is looked up (canonicalCaretPosition; InRenderedText, core/editing/visible_units.cc:524-547 @ same SHA a9f50e52). NotoSerif 40px, width 76px, overflow-wrap:anywhere, "aae+U+0301+bbbb", offset 3: louis14 x=66 on line 1, Chrome x=0 on line 2. Needs letter spacing per grapheme first.
- The string measure gives a combining mark its own letter spacing: "e+U+0301+x", NotoSerif 40px, letter-spacing 5px, offset 2: 31 against 26.
- Between two preserved tabs: "\t\tX", Ahem 20px, offset 1: 20 against 160. highlightPainter already uses TabStopInterval.
- Block caret at the end of right-to-left text: 203-226 against 180-203 (Kufi 40px, meem dal shadda teh, width 280px). Probably the clamp to the line start; not traced.
- Justified CJK with a combining mark: 20 against 90, the same at the merge-base (seen by review round 3).
- Small caps and ::first-line transforms: caret measured from the untransformed text (by reading, not measured).
- Right-to-left text with emphasis marks keeps the string measure until the marks land.

- Not a bug: the block caret's width is the letter measured alone; Chrome 159 does the same (chrome/caretj.py: seen 50px, not 34).

# Earlier notes
# LOU-1541
- Branch feat/LOU-1541-remaining-string-users at c940c85e. Split sent to the orchestrator 2026-12-27:
  PR 1 = emphasis + caret (this branch); PR 2 = SVG text + skip-ink (new branch from master after PR 1).
- Chrome 159 numbers: ~/lane-scratch/lou1541/chrome/c_*.t, caret.py output in caret/.
- Marks: centre of the grapheme's share, centred by ink bounds; 8-bit horizontal text gets one mark per cluster.
- Caret: ShapeResult.CaretPositionForOffset with kToEnd; block caret width stays the letter measured alone.
- Follow-up to report: cross-line position of marks in vertical modes differs from Chrome by 2-5 px.
- Delete pkg/render/zz_scratch_test.go before committing.
- Split APPROVED 2026-12-27. This branch = emphasis + caret only (keep svg_text_painter.go and text_decoration_skip_ink.go out). Fast-forwarded to 6b29ea54; gate against scratch/baseline-6b29ea54.
- Put the Chrome numbers in tests; cite Blink 159 code for the ffi difference (shape_result_view.cc ForEachGraphemeClusters `text.Is8Bit()`, inline_node.cc Ensure16Bit).

## Found for LOU-1552 (SVG text + skip-ink; own branch from master after this PR merges; do not start)
- SVG text has no shape result: pkg/layout/svg/svg_text.go has SVGTextMeasurer (Advance(text, style), FontHeight(style)) and SVGText.Layout (~:532); pkg/render/svg_text_painter.go measures with measureSegmentAdvance and paintFragment measures each selection segment alone (~:235); shadows via drawTextRunsWithSpacing (~:259), paintSegmentGlyphs (~:289), Ahem stroke boxes by prefix (~:362).
- Where to make/keep one: per fragment, cached in the painter (small), or in SVGText.Layout for the whole text and split into fragments, as Blink does (whole text through InlineNode, segments keep kerning/joining). The second is what overlaps LOU-1279.
- Blink: TextPainter::PaintSvgTextFragment text_painter.cc:630 @ a9f50e52, :620 (159): DrawText(font_, fragment_paint_info, origin, flags) per paint-order pass.
- Skip-ink: text_decoration_skip_ink.go:131-146 buildGlyphExtentsHorizontal measures rune by rune; one caller, skipInkGlyphs (render.go), gated on Ahem. mazarin has no outline call, so real intercepts are out of reach; glyph positions from the result are possible (fillGlyphs + GlyphBounds).
- Blink: Font::GetTextIntercepts (font.cc, 159) fills type kTextIntercepts; IsSkipInkException leaves out characters failing CanTextDecorationSkipInk for `auto`; upright blobs skipped (InterceptsFromBlobs).
- Neither was measured in Chrome yet.
