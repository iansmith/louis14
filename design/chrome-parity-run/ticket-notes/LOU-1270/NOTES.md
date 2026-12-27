# LOU-1270: upright emphasis mark in vertical text — state at 2026-12-22 ~01:00 UTC

Branch fix/LOU-1270 (from 56d9f080), head d6fe87fb. NOT mergeable. Blocked on upright glyph vertical origins.

Commits
- 928f6cf7 RED (superseded): mark on the mark font's ascent.
- 5fb1c8cb mark font's FontMetrics ascent + emphasisMarkOfLayer dedupe. Gate: 8 new failures
  (text-emphasis-line-height-003a-d, -004a-d, Chrome fails them) but NOT as Chrome does: with a CJK mark font
  (vmtx advance 1em, FreeType ascent 1.16em) the marks move 7px down the line. gate-5fb1c8cb.out.
- 3010116a RED: Blink's real rule, ink centre of the mark glyph on the character's middle
  (shape_result_bloberizer.cc:246-263, :571-572 @ a9f50e52).
- d6fe87fb WIP: that rule, glyph bounds taken from a raster of the mark (no glyph-bounds API in louis14).
  Gate exit 0, 30 new failures, all on tests Chrome fails (gate-d6fe87fb.out). Unit test
  TestTextEmphasisOverRubyMatchesNestedRuby/vertical-over, /vertical-under fail.

Why blocked
- Chrome 159, text-emphasis-position-property-003 (16px CJK text): mark rows 54-60 in test AND ref; test/ref differ
  only by 1px across the line (35 px). louis14 @ d6fe87fb: test mark rows 54-60 (= Chrome), ref ruby rows 56-62.
- Chrome 159, text-emphasis-line-height-003 (40px Ahem, CJK fallback): mark rows 59-78 in test and ref.
  louis14 @ d6fe87fb: test 61-78 (centre 70 = middle of the 50-90 character), ref ruby 59-76.
  With the ruby glyph on the CJK font's VORG origin (0.88em: 60+17.6 -> 78) the ref would be 61-78.
- Cause: louis14 draws every upright glyph at cell top + PRIMARY font FreeType ascent (drawTextSegment's
  IsVerticalText loop; open_type_vertical_data.go says the origin path is not ported). Blink:
  OpenTypeVerticalData::GetVerticalTranslationsForGlyphs, open_type_vertical_data.cc:303-358 @ a9f50e52
  (VORG, else vmtx top side bearing + bounds, else the glyph font's ascent). Base kanji in Ahem text are 3px up
  the line against Chrome for the same reason.

Chrome screenshots here (sha1 = wpt.fyi hash): text-emphasis-line-height-003d/-003-ref/-004d/-004-ref,
c-text-emphasis-position-property-003(+ref), c-text-emphasis-ruby-003(+ref).

Also seen, not done: Blink centres a horizontal/rotated mark's INK on the character (mid_glyph_offset -
glyph_center.x(), :250-259), louis14 centres its advance; Blink centres an upright mark's ink across the line too
(-glyph_center.x(), :261-263), louis14 puts it where ruby would be, which is why louis14 passes the vertical
text-emphasis tests Chrome fails by 1px.

# 2026-12-22 ~01:47 UTC: across-the-line placement of the upright mark — NOT done, head stays 2ec7a2f4

What the source says (@ a9f50e52):
- TextPainter::Paint draws the marks at text_origin + (0, emphasis_mark_offset_) (text_painter.cc:406-412);
  text_origin.y = fragment top + integer primary ascent (text_fragment_painter.cc:516-522);
  emphasis_mark_offset_ = floor(-FixedAscent - annotation ascent - EmphasisMarkDescent) over,
  ceil(FixedDescent + annotation descent + EmphasisMarkAscent) under (text_painter.cc:510-550).
- An upright glyph is added at (-glyph_center.x(), mid - glyph_center.y()) (shape_result_bloberizer.cc:261-263)
  and the upright blob is turned -90deg about that point (font.cc:622-628, setSinCos(-1, 0, point)).
  So the centre of the glyph's bounds is ON the mark line: across the line, markDescent past the fragment's
  over edge (for Ahem 40px + 20px CJK mark: edge + floor(2.4) = edge + 3, the mark overlapping the text 6px).
What Chrome 159 shows:
- text-emphasis-line-height-003: mark columns 51-68, reference ruby 52-68; the mark's centre is about 9.5px past
  the kanji's right ink edge, i.e. where ruby text is, one column off. Not edge + 3.
- Chrome's kanji ink is columns ~15-50 where louis14's is 8-46: the base text itself is not where louis14 puts it
  across the line, in test and reference alike.
So either the annotation metric / fragment box of a central-baseline text item is not what louis14 has
(box.AnnotationMetrics, box.Width), or the reading above misses a step. Not resolved; nothing was changed, because a
guess here moves every vertical text-emphasis test.
Next step for whoever picks this up: log Blink's emphasis_mark_offset_, text_origin and physical_box for
text-emphasis-line-height-003 (or derive them from SetTextEmphasisAnnotationMetrics + the line's central baseline),
then compare with louis14's box.X/box.Width/AnnotationMetrics for the same fragment.
