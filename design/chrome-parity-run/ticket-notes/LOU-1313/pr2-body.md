LOU-1313, 2 of 2 (the first was #858). Fixes `css-fonts/small-caps-001` and `-002`.

Layout measured small-caps text as if its letters were full size, and a second routine in paint drew the small capitals character by character. So the text did not fill its box, and its small letters sat too low. Now layout and paint both use the shaper's small caps, as Blink does, and the second routine is gone.

## What changes

- **`pkg/text`**: a `Font` made for a style carries `font-variant-caps` and `font-synthesis-small-caps`. Shaping, upright shaping, measuring and their cache keys all read them there (`FontDescription::SetVariantCaps`, `platform/fonts/font_description.h:392 and :445 @ feb46ee808abee961e9321277b70b55697d3f8ad`).
- **`pkg/render`**: every run is drawn at the size it was shaped at. Text that is still drawn as strings (with tabs, a transform on `::first-line`, or marks on right-to-left text, for example) is shaped with the same `Font`.
- **`pkg/layout`**: the fonts a line uses are listed with their size, so the small font counts as a font of its own (`ShapeResultView::UsedFonts`, `platform/fonts/shaping/shape_result_view.cc:397-406`, same commit).
- **Emphasis marks** follow the caps too: `é` as a mark in small-caps text is drawn as a small `É` (`font_fallback_list.cc:286-300` and `shape_result.cc:1081-1093`, same commit). Such a mark is measured and placed with the font it is drawn in, half the text's size without the face's `size-adjust` (`simple_font_data.cc:302-319`, same commit).
- **Tab stops** are those of the first font in the list that has a space, small caps or not. **This changes text without small caps too: in upright vertical text the stops were one line height per space apart, now one space width.** Two tabs at 24px reach 96px, as in Chrome; before it was 416px.
- **Web fonts lose the tables Chrome's decoder drops** (own commit, own test; `platform/fonts/web_font_decoder.cc:125-179`, same commit, and `src/ots.cc:115-165, 553-571`, OTS @ 46bea9879127d0ff1c6601b078e2ce98e83fcd33). A font such as Exo has small capitals in `GSUB` and other rules in Apple's `morx`; Chrome only ever sees `GSUB`, so with `morx` left in, its capitals stayed full size. **This also changes such fonts without small caps.** `web_font_decoder.go` is new and does this. `woff.go` and `woff2.go` change only because both wrote the header of a font file themselves; all three files now share one function for it, and `decodeWebFont` moved from `woff2.go` to the new file.

## Exported names

- Added: `text.UsedFont{FontPath, FontSize}`, `text.FontDescription.EmphasisMark`, `(*text.Font).ShapeSpace`.
- Changed: `ShapeResult.UsedFonts()` and `ShapeResultView.UsedFonts()` return `[]text.UsedFont` (were `[]string`). The `usedFonts` parameter takes that type in `text.EmHeightAscent`, `text.EmHeightOverAdjustment`, `text.NormalizedTypoHeight`, `layout.EmHeightDescent`, `layout.EmHeightUnderAdjustment` and `layout.InlineLayoutStateStack.AccumulateUsedFonts`, which no longer takes a style.
- Removed: `text.FontDescription.VariantCaps` and `.NoSynthesisSmallCaps` (now unexported on `text.Font`), `render.PaintLayer.FontSynthesisSmallCaps`.

`layout/text_fit_decorations.go`, `layout/ruby_utils.go` and `layout/inline_layout.go` change only for these types.

## Compared with Chrome 159

1680 generated cells (fonts, caps values, decorations, shadows, spacing, vertical text, marks, tabs), each in two width modes, on `06e362a83`. "Closer" and "further" compare the pixel difference to Chrome before and after; "box" is the number of cells whose box is within 1px of Chrome's.

| cells | widths | unchanged | closer | further | summed difference | box, before → after | box, same text without caps |
|---|---|---|---|---|---|---|---|
| 600 | whole pixels | 221 | 354 | 25 | 272.8M → 127.2M | 232 → 446 | 448 |
| 600 | fractional | 220 | 353 | 27 | 318.7M → 206.7M | 224 → 425 | 411 |
| 720 (2 equal) | whole pixels | 260 | 422 | 36 | 362.8M → 177.4M | 286 → 527 | 531 |
| 720 (2 equal) | fractional | 258 | 428 | 32 | 417.2M → 273.9M | 272 → 507 | 485 |
| 360 with tabs | whole pixels | 178 | 178 | 4 | 54.5M → 25.7M | 176 → 281 | 279 |
| 360 with tabs | fractional | 178 | 175 | 7 | 63.7M → 41.4M | 169 → 265 | 264 |

**Some cells do get further from Chrome by pixels** (4 to 36 per row). An earlier version of this text said the caps code caused none of them. That was wrong: small-caps text with a tab went to the wrong tab stop. That is fixed here with its own test. Of the cells that still get further, only four differ from Chrome by more than 1.25 times what the same text without caps does. Each has a cause that is there without caps too:

- `<b>Bold</b> and <i>Italic</i> mix`, in two cells (16px LinLibertine with `letter-spacing: -1px`, and 20px Exo with a shadow): Chrome makes bold and italic letters for a web font that has none, louis14 does not. Small capitals have more ink than lower case, so the same lack counts for more.
- `áè B́c` in 17px Exo: another fallback font for the `B́`, and the letters stand one pixel higher.
- 12px Exo with a tab: the baseline is one pixel higher than Chrome's.

Three cells without caps change, all closer to Chrome: two upright vertical ones with tabs, and one with Exo (the dropped `morx`).

**Six more cells are closer by pixels, but their box is 2 to 5px further off than on an earlier head of this branch** (all with `size-adjust` and emphasis marks). The box itself is now as high as Chrome's (52px; master 56px). But Chrome puts an inline-block that has emphasis marks lower when its container has a fixed height, and louis14 does not, with or without caps. The too large marks used to hide a part of that.

## Cost for text without caps

Mean of four function layouts each; allocations are equal. Measured on `0c7e26830`, before the last nine commits (emphasis marks and tabs).

| | master | branch |
|---|---|---|
| shape one word | 2100 ns | 2067 ns |
| shape 1100 characters | 35.4 µs | 35.2 µs |
| style a font and make its cache key | 1190 ns | 1213 ns |
| measure a cached word | 544 ns | 572 ns |
| lay out and paint a page of 25 paragraphs | 122.5 ms | 123.1 ms |

The 25 ns is the lookup of the property, once per styled font. The cache key of text without caps is unchanged.

## Cost for small caps

Rendering a whole page, median of six rounds over two function layouts, on `06e362a83`:

| | master | branch |
|---|---|---|
| 25 paragraphs in small caps | 182.9 ms | 138.2 ms |
| 10 paragraphs in small caps with a tab after each word | 54.3 ms | 36.7 ms |
| 10 stroked SVG texts of 88 characters in small caps | 12.3 ms | 13.5 ms |

The SVG text is the string path without a cache (see "Known limits"); longer texts were not measured.

## Gate

`scripts/wpt-gate.py` on `06e362a83`, merge-base `c603e1645`, all 46 sections of the baseline, in two halves: both exit 0. Fixed: `css-fonts/small-caps-001`, `css-fonts/small-caps-002`. New failures: none.

| section | failing before | failing after |
|---|---|---|
| css-fonts | 17 | 15 |
| css-text | 236 | 236 |
| css-pseudo | 9 | 9 |
| css-text-decor | 29 | 29 |
| css-lists | 12 | 12 |
| css2 | 5 | 5 |

The other 40 fail as many tests as before.

## Tests

The emphasis mark test was red for a wrong extra reason at first: at 40px Liberation Serif's edges differ from Chrome's by a pixel without caps too. It now uses Ahem, whose numbers are the same in both of Chrome's width modes.

## Known limits

- `text-fit` with fixed letter spacing scales the rounded small size; Blink rounds after scaling.
- Small-caps text in a font file the rasterizer cannot open is drawn without small caps.
- Small-caps text that is drawn as a string is shaped again for each measuring and drawing, without a cache. Blink draws no strings; this goes away with LOU-1292.
- Several lines of small-caps text with emphasis marks and `size-adjust`: the first line now stands as in Chrome (master: 20px off at 80px). The second is 20px off, as on master, and later ones can be further off than on master, because louis14 adds the mark's height to every line where Chrome uses the free space of the line before. That is the same without caps.

## Review

`/code-review high`, three rounds. Rounds one and two: each found one real fault in the emphasis marks (rounding twice; the metrics of a `size-adjust` face), both fixed with a test that failed first. Round three, on `06e362a83`: nothing that blocks, one issue that was there before (below) and five nits. Two nits are the first two limits above. Three are left as they are, since no page shows them:

- `cacheKeyID` lacks the computed size, which matters only for small caps with `font-size-adjust`; nothing but tests calls the two methods that would return a wrong width.
- A run built by hand in `measure.go` (`shapeAdvancesMixedFloat`) has no `FontSize`; only its positions are read.
- The comment on `shapeFeatures` in `render.go` does not name small caps as the exception.

## Follow-ups (no tickets filed)

- `GetTextEmphasisStyle` puts a quoted `text-emphasis` string in lower case.
- An emphasis mark in upright vertical text is centred by its advance; Blink centres its ink (#718 is a draft for this).
- Also seen without caps: block position under emphasis marks, the lookup of `'Noto Serif'`, the choice of system fallback fonts, `-webkit-text-stroke` not painted, DejaVu's advances at small sizes in whole-pixel mode (11px `x          x`: 44px, Chrome 54px), glyph edges of Liberation Serif one pixel off.
- From the first pull request: kerning pairs missing in Exo 2, a combining mark outside the `unicode-range` of its letter's font, rounding with `font-size-adjust`, metric overrides of `@font-face` on the small font.
- Emphasis marks: a mark in text without caps still gets `size-adjust`; of a mark of several characters, small-caps text draws the first glyph and other text all of them; half the used size is taken where Blink takes half the computed size (`font-size-adjust`); an upright mark takes the glyph of the horizontal shape, so a font's vertical alternate is not used.
- Emphasized text on several lines with free space between them: 40px/60px Ahem has its second line at 90px, Chrome at 80px.
- An inline-block with emphasis marks in a container of fixed height stands 14px too high (28px Lato).
- Web fonts without a bold or italic face get no made-up bold or italic.
- A tab in a `text-overflow` string goes to a tab stop; Chrome gives it a fixed width.
- `widenForSoftLineBreak` measures its space with the rasterizer, not with `ShapeSpace`.
- `cmd/l14render-file` fetches web fonts but does not use them for text.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
