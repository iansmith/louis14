# Shaping / spacing / case / text-fit survey (161 tests)

louis14 master de13d8c9; mazzy `mazarin/textshape` @51878e8b; Blink @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b (all Blink paths below are relative to `third_party/blink/renderer/`). `platform/wtf` is not in the checkout: `CaseMap`, `unicode::ItalicMathVariant`, `WordBreakIterator` helpers cannot be cited by line.

Evidence codes: **V-exp** = reproduced by a minimal experiment in a scratch clone; **V-code** = read in the code and consistent with the images; **ASSUMED** = inferred. No fix was tried, so "unlocks N tests" always means "removes the identified cause of N tests", not "N tests seen passing".

## 1. Causes

| # | Root cause | Tests | n | Evidence |
|---|---|---|---|---|
| A | No ShapeText over the inline context; paint re-shapes strings as LTR/Latin instead of painting the glyphs layout shaped | css-text/shaping: shaping-000…008, 014, 016, 017, 018, 023, 024, 025, shaping-arabic-diacritics-002, shaping_lig-000 (18); boundary-shaping-001…006 (6); text-encoding shaping-{join,no-join,tatweel}-00{1,2,3} (9) | 33 | V-code |
| B | letter-/word-spacing not applied per glyph cluster (no ShapeResultSpacing) | letter-spacing-212, -bengali-yaphala-001, -combining-mark-001/-002, -control-chars-001, -cursive-001; word-spacing-002, -combining-mark-001; ruby-dynamic-removal-003 | 9 | V-code; the ruby one ASSUMED |
| C | `%` and `calc(%)` letter-/word-spacing | letter-spacing-percent-001, word-spacing-001, word-spacing-percent-001, word-spacing-animating-font-size | 4 | V-code |
| D | text-autospace not implemented | text-autospace-001…004, break-001, combining-marks, dynamic-001, elements-001…006 + 005b, first-line-001, ligature-001, mixed-001, no-001, supplementary-ideograph, vs-001, zh-001 | 21 | V-code |
| E | `CharacterData.replaceData/deleteData` missing | text-autospace-dynamic-text-003, -004 | 2 | V-code |
| F | text-spacing-trim / HanKerning not implemented | text-spacing-trim/* | 12 | V-code |
| G | text-fit not implemented | text-fit/* | 19 | V-code |
| H | capitalize applied at paint only, with a home-made word rule | text-transform-capitalize-001,003,005,007,009,014,016,018,020,028,033,035 | 12 | V-code |
| I | Case mapping = strings.ToUpper/ToLower: no full mapping, final sigma, or language tailoring | text-transform-letter-spacing-001/002, lowercase-102, tailoring-001,001a,002,002a,003,005,document-lang-dynamic,dynamic, upperlower-032,033,035,038…044,105,106,108 | 24 | V-code; replacement tables V-exp |
| J | `text-transform: math-auto` missing | math-auto-001/002 | 2 | V-code |
| K | `text-transform: full-width` missing | fullwidth-007 | 1 | V-code |
| L | space + U+FF9E/FF9F (Grapheme_Extend) in one item: the mark is laid out but not painted | full-size-kana-007 | 1 | V-exp (symptom); location in paint ASSUMED |
| M | No SymbolsIterator / FontFallbackPriority / variation-selector mode / font-variant-emoji in shaping | font-variant-emoji-003,004,005, variation-sequences | 4 | V-code |
| N | Synthetic small caps drawn char by char at paint, not measured | small-caps-001/002 | 2 | V-code |
| O | Monospace found by the substring "mono" | standard-font-family, standard-font-family-6 | 2 | V-code |
| P | rcap/rex (and rch, ric) units not resolved | rcap-in-monospace, rex-in-monospace | 2 | V-code |
| Q | `@font-face` font-feature-settings applied at paint, not in layout widths | alternates-order | 1 | V-exp (advance after the W differs by 6px) |
| R | font-language-override not implemented | font-language-override-01 | 1 | V-code |
| S | empty-string family name dropped | font-palette-empty-font-family | 1 | V-code |
| T | `font-size-adjust: from-font` treated as "no adjustment" | font-size-adjust-014 | 1 | V-code |
| U | font-variation-settings / MVAR not implemented | text-decoration-thickness-from-font-variable, text-underline-offset-variable | 2 | V-code |
| W | `font` shorthand: `32px / 40px X` (spaces round the slash) loses the family | monospace-contextual-forms-incremental | 1 | V-exp: contextual `ordn` and appendData work once the spaces are removed |
| X | `text-wrap-mode` longhand not parsed (the REFERENCE uses it) | text-decoration-inset-008 | 1 | V-exp: passes with `white-space: nowrap` in the ref. Belongs to the line-breaking lane |
| — | **UNEXPLAINED** | text-decoration-inset-011 (4px), text-decoration-subelements-002 (2px), text-underline-offset-calc (75px, five one-pixel columns at item boundaries) | 3 | see 1.1 |
| | **Total** | | **161** | |

### 1.1 The unexplained three
All are antialiased decoration ends at fractional x. Hypothesis, not tested: Blink rounds glyph advances to whole pixels when the font is not subpixel-positioned (`platform/fonts/skia/skia_text_metrics.cc:31-34`, `:134`, `:150`; the switch is `platform/fonts/web_font_render_style.cc:111`), so adjacent boxes start on whole pixels; louis14 keeps fractional advances. Changing that would move every text test, so do not schedule it from these three tests; re-check them after A lands.

### 1.2 By-products (not counted, worth own tickets)
- **The UA defaults have no `sup`/`sub` rule**: `<sup>` renders at full size on the baseline (V-exp). Blink: `core/html/resources/html.css:1573-1576` (`vertical-align: super; font-size: smaller`). louis14 lists sup/sub only for display (`pkg/css/cascade.go:278`). Likely to flip tests in many sections; adding it did not fix subelements-002.
- `applyCrossSpanKerning` works at bidi level 0 only.

## 2. How louis14 shapes today (question 3)

**Per word per item, and again per fragment at paint. Never across items.**

| Step | louis14 | Blink |
|---|---|---|
| Item text | `pkg/layout/inline_item.go` `collectTextNode` (:740); UTF-8 byte offsets; bidi split in `bidi.go:815` `SplitItemsAtLevelBoundaries`; no ShapeResult on the item | `core/layout/inline/inline_node.cc` SegmentText 1213-1220, SegmentScriptRuns 1223-1287, SegmentFontOrientation 1289-1329, SegmentBidiRuns 1333; UTF-16 offsets |
| Shape | None as a stage. `line_breaker.go` `handleText` (:1057), `breakTextAtWord` (:1375), `breakTextAtCharacter` (:1926) call `measureRun` (:3196) / `measureTextContent` (:1036) → `text.Font.MeasureText` (`pkg/text/font.go:218`) for every candidate string | InlineNode::ShapeText 1551-1796 shapes each run of compatible items once with the whole text as context, applies spacing (1720-1725), then cuts it per item with CopyRanges (1743-1781) |
| Boundary rule | `canMergeShapingContext` (`line_breaker.go`:3062): size, family, features, spacing, direction. `applyCrossSpanKerning` (:2858) then moves widths between neighbours, so a ligature's second item gets width 0 while paint still draws its letters | ShouldBreakShapingBeforeText 472-491 (font, direction, …), ShouldBreakShapingBeforeBox 494-509 and AfterBox 512-527 (margin/border/padding, vertical-align) |
| Segments | `harfBuzzShaper.shapeSegment` (`pkg/text/harfbuzz_shaper.go`): font fallback only; one LTR run; no script, language, or context | HarfBuzzShaper::Shape 1146-1247 → RunSegmenter (`run_segmenter.cc` 18, 30, 44) → ShapeSegment 965-1144 → ShapeRange 308-358 (language/script/direction 339-341) |
| Result | `ShapeResult` (`pkg/text/shape_result.go`): glyph, character index, advance, y offset. No x offset, script, or safe-to-break | ShapeResult: position data 2232, safe-to-break 2375/2401, CopyRange 1690, SubRange 1819 |
| Line break | re-measures strings | ShapingLineBreaker::ShapeLine `shaping_line_breaker.cc:255-605`: look up the candidate by x (331), reshape line start to the next safe offset (308-323), reshape line end from the previous safe offset (520-577), join pieces as a view (606-629). Host: LineBreaker::BreakText `line_breaker.cc:1603-1685`, ShapeText 2045 |
| Paint | **strings**: `render.go` `drawTextRuns` (:4561) → mazzy `DrawText*`; RTL is a visually reversed string; `drawTextRunsWithSpacing` (:5400) and `drawTextSmallCaps` (:6479) go char by char; `shapeFeatures` (:472) adds @font-face features here only | ShapeResultBloberizer paints the same glyphs: FillGlyphsNG 520, FillFastHorizontalGlyphs 601 |

**mazzy half of the problem**: `draw_impl.go` `drawTextUntransformed` (1504-1539) and `MeasureTextWithFeatures` (1673) hard-code `Direction: LTR, Script: Latin`, so Arabic and Mongolian paint unjoined whatever layout does. `harfbuzz.go:50` calls `buf.AddRunes(runes, 0, len)`, so no context can be passed. go-text already supports context (buffer.go:152), GlyphUnsafeToBreak (harfbuzz/glyph.go:92) and variations (font/variations.go:506).

**Is the structural port the right prerequisite? Yes.** RunSegmenter alone fixes no test in A: joining needs (1) script/direction/context passed to HarfBuzz, (2) one shape across items, (3) the glyph list painted. Any two of the three still leave the images wrong.
- Whole port (W0–W3) removes: A 33, L 1 (assumed), Q 1; and with W4, B 9.
- Hard prerequisite for: D 21, F 12, M 4, N 2, R 1.
- Independent of it: C 4, G 19 (spacing.html also needs W4/W4p), H–K 39, O, P, S, T, W, X. E 2 can be coded now, but its tests also need D. U needs mazzy and font loading only.

PR #722 (`origin/fix/LOU-1303`): keep its RED tests `pkg/layout/shape_offset_item_boundary_test.go` (+100) and `pkg/text/harfbuzz_shaper_offset_test.go` (+107); drop its shaper and shape_result changes.

## 3. Work items

Size S/M/L. "Opus" = hard, "Sonnet" = well specified.

### W0 — mazzy: shaping parameters and glyph drawing. M, Opus. Depends on: nothing. Separate mazzy PR.
- `types.go`/`harfbuzz.go`: `ShapingParams` gets item offset+length inside a context text, explicit direction (today 0 means both LTR and auto, `toHBDirection` :110), script, language, ranged features (`FontFeature` Start/End); `ShapedGlyph` gets x/y offsets and unsafe-to-break.
- `DrawContext`: new `DrawGlyphs(font, glyphs, positions)` plus its path in `draw_text_transform.go:100`. Also glyph bounds and GSUB/GPOS feature lookup (for W7), variations on an opened font (for W12).
- Blink: ShapeRange 308-358; HarfBuzzDirection 250-260.
- Risk: additive API, so none until W1/W3 use it.

### W1 — pkg/text: run segmenter, shape results. L, Opus. Depends on W0 (the iterators do not).
- New: `script_run_iterator.go` (`platform/fonts/script_run_iterator.cc:325`), `symbols_iterator.go` (`symbols_iterator.cc:34`), `small_caps_iterator.go` (`small_caps_iterator.cc:18`), `run_segmenter.go`, `shape_result_view.go` (`shape_result_view.cc` 185, 289-326, 343), `shape_result_spacing.go` (used by W4). `orientation_iterator.go` exists.
- Changed: `harfbuzz_shaper.go` (Shape overloads with a pre-segmented range; ShapeSegment 965-1144; CommitGlyphs 509; ExtractShapeResults 627; SplitUntilNextCaseChange 849), `shape_result.go` (CopyRange(s), SubRange, position data, safe-to-break), `font.go`.
- Keep UTF-8 byte offsets; do not convert to UTF-16 in this port.
- Risk: css-fonts, css-writing-modes.

### W2 — pkg/layout: ShapeText and ShapingLineBreaker. L, Opus. Depends on W1. **Owned files of the line-breaking lane.**
- W2a: new `pkg/layout/inline_node.go` (ShapeText, ShouldBreakShaping*, ShapeTextForFirstLineIfNeeded 1799-1885) and `inline_item_segment.go` (`inline_item_segment.cc:225`, `:255`); `InlineItem.TextShapeResult`; measuring reads the item's result; delete `applyCrossSpanKerning`, `canMergeShapingContext`, `measureTextContent`.
- W2b: new `pkg/text/shaping_line_breaker.go`; `breakTextAtWord`/`breakTextAtCharacter` become BreakText over it.
- Files: `line_breaker.go`, `inline_item.go`, `inline_layout.go` (:3044), `inline_layout_ruby.go` (:488), `line_truncator.go` (:181, :321), `bidi.go`, `font_orientation_segments.go`, `engine.go` (:642, :925).
- Risk: css-text, css-inline, css-ruby, css-writing-modes, css-multicol, CSS2 text/linebox. Run the full corpus once.

### W3 — pkg/render: paint the shape result. L, Opus. Depends on W0, W1; for A also W2a.
- Fragment carries a ShapeResultView; `drawTextRuns` → `DrawGlyphs`; delete visual string reversal, `drawTextRunsWithSpacing`, `shapeFeatures` at paint.
- Files: `render.go`, `paint_layer.go`, `text_decoration_skip_ink.go`, `svg_text_painter.go`, emphasis marks, selection and caret (`frame_caret.go`).
- Risk: css-pseudo (highlights), css-text-decor, css-writing-modes, svg.

### W4 — ShapeResultSpacing. S/M, Sonnet. Depends on W1, W3. Removes B (9).
- Blink: `shape_result_spacing.cc` SetSpacing 14, ComputeSpacing 103-139 (cursive scripts skip letter-spacing 122-130; word-spacing on nbsp 132-136); ShapeResult::ApplySpacingOrExpansion 992-1045; IsCursiveScript 976-989. Flag IgnoreLetterSpacingInCursiveScripts is stable (`runtime_enabled_features.json5:3551`).
- No Bengali or Arabic system font is available, so bengali-yaphala-001 and cursive-001 are judged on fallback boxes or blanks: confirm they can pass.

### W4p — percentage spacing. S, Sonnet. Independent. Removes C (4).
- `pkg/css/style.go:6783`, `:6791` use GetLength. Blink keeps a Length and resolves it against the font size (`css_properties.json5` letter-spacing 4181, word-spacing 8150). Files: `style.go`, animation interpolation.

### W5 — text-transform. M, Sonnet with Opus review. Independent of shaping. Removes H 12 + I 24 + J 2 + K 1 = **39**; largest quick win.
- Blink: ComputedStyle::ApplyTextTransform `core/style/computed_style.cc:1968-2027`, ApplyFullwidthTransform 1889-1916 (space → U+3000 only when white space is preserved), ApplyFullSizeKanaTransform 1918, ApplyMathAutoTransform 1946-1964 (one-character text only), Georgian capitals mapped back 1866-1885; LayoutText::TransformAndSecureText `core/layout/layout_text.cc:888-893`, PreviousCharacter 857-877; Capitalize `platform/text/capitalize.cc:16-60`.
- New `pkg/css/text_transform.go` + a TextOffsetMap; hook at `inline_item.go` `applyCollectionTextTransform` (:723, called :828, :841); delete `applyTextTransform`/`capitalizeWords` in `render.go` (:4499, :4513, :5682) and `ApplyMeasurableTextTransform` (`style.go:7646`).

| Part | Tests | Note |
|---|---|---|
| Case mapping | 24 | `golang.org/x/text/cases` (already in go.mod) gave the right result for ß, ﬃ, ŉ, ΐ, final sigma, İ, lt, tr/az and Dutch IJ. **It is wrong for Greek uppercase** (ή, θεϊκό, ευφυΐα): port ICU's Greek upper rule for `el` |
| Capitalize | 12 | 10 fail only because layout measures untransformed text; 007 also needs titlecase Dž; 033 needs the previous character across items; 035 needs UAX #29 words (`·`). ICUCapitalization is only "experimental" at the pin (json5:3547): compare 035 against the default path first |
| math-auto | 2 | |
| full-width | 1 | |
| Missing fonts | 0 | |

- upperlower-105/106/108 also need selection offsets mapped through TextOffsetMap (`frame_caret.go`, highlight code).
- Missing files: `/fonts/DoulosSIL-R.woff` (capitalize-001…009, upperlower-033, 039-044) and `/fonts/GentiumPlus-R.woff2` (the .woff fallback exists). Both sides fall back alike, so **no failure here is caused by a missing font**.

### W6 — TextAutoSpace. M, Opus. Depends on W1, W2, W3. Removes D (21).
- New `pkg/layout/text_auto_space.go`, `pkg/text/east_asian_spacing_type.go` + generated table; `ShapeResult.ApplyTextAutoSpacing`; property in `style.go`.
- Blink: `core/layout/inline/text_auto_space.cc` ResolveConditional 30, SpacingApplier 87-238, Apply 242-311; MayApply `text_auto_space.h:60-75`; called from ShapeText at 1566 and 1784; ShapeResult 1142, 1169-1281; removed at line ends by UnapplyAutoSpacing 1283 (`shaping_line_breaker.cc:333-339`, `:582-588`); width `simple_font_data.cc:475`. The default is no-autospace (`css_properties.json5:6173`).

### W7 — HanKerning. L, Opus. Depends on W0 (glyph bounds, ranged features), W1, W2b. Removes F (12).
- New `pkg/text/han_kerning.go`, `text_spacing_trim.go`.
- Blink: `platform/fonts/shaping/han_kerning.cc` GetCharType 142-168, AppendFontFeatures 221-337, ApplyKerning 364, FontData 400-535; line edges `shaping_line_breaker.cc:90-108`, `:341-362`. Default is `normal` (`css_properties.json5:6439`), so it changes **all CJK text**: gate css-writing-modes, css-ruby, css-text line-break.

### W8 — text-fit. L, Opus. Mostly independent (see section 4). Removes G (19).

### Smaller items
| Item | Tests | Files | Blink | Size | Depends |
|---|---|---|---|---|---|
| W9 emoji, variation selectors | M 4 | `pkg/text/harfbuzz_shaper.go`, `font_fallback_iterator.go` | `harfbuzz_shaper.cc:184-198`, 1003-1020; `symbols_iterator.cc:34`; `variation_selector_mode.cc:9-19` | M Opus | W1 |
| W10 small caps in the shaper | N 2 | `harfbuzz_shaper.go`; delete `drawTextSmallCaps` | `harfbuzz_shaper.cc:849-941`, 1049-1088; `opentype/open_type_caps_support.cc` | M Opus | W1, W3 |
| W11 font-language-override | R 1 | `style.go`, `font_features.go` | `css_properties.json5:1806`; `harfbuzz_shaper.cc:943-961` | S Sonnet | W0, W1 |
| W12 font-variation-settings, MVAR | U 2 | mazzy font opening, `pkg/text/fontcache.go`, `font_metrics.go` | `font_description.cc:588-615`; `font_custom_platform_data.cc:113`; `simple_font_data.cc:140` | M Opus | mazzy |
| W13 CharacterData methods | E 2 | `pkg/js/dom.go` (:647-695) | not in the surveyed tree | S Sonnet | tests also need W6 |
| W14 monospace test | O 2 | `style.go:6636-6648` | generic family, not name matching | S Sonnet | — |
| W15 rcap/rex/rch/ric | P 2 | `css_primitive_value.go` (~105-125) | not cited | S Sonnet | — |
| W16 empty family name | S 1 | `pkg/text/measure.go:455` | not cited | S Sonnet | — |
| W17 font-size-adjust from-font | T 1 | `style.go:6536-6540`, `pkg/text/css_font_selector.go:74` | `font_builder.cc:402-420`; `font_size_functions.cc` MetricsMultiplierAdjustedFontSize | S Sonnet | — |
| W18 font shorthand slash | W 1 | `style.go:4504` `expandFontProperty` (splits on whitespace) | `shorthands_custom.cc:3094` ConsumeFont | S Sonnet | — |
| Q | 1 | none of its own | ResolvedFeatures, `harfbuzz_shaper.cc:324-335` | — | W1, W3 |

## 4. text-fit (question 4)
**Exists at the pin and is on by default**: `CssTextFit` is stable (`runtime_enabled_features.json5:2054`); `CssTextFitReshaping` (2059) has no status, so port scaling only.

| Piece | Blink | louis14 |
|---|---|---|
| Value | `core/style/text_fit.h:13-56`, `text_fit.cc:13`; parse `css_parsing_utils.cc:10030`; convert `style_builder_converter.cc:4232`; `css_properties.json5:7890` | new `pkg/css/text_fit.go`; `style.go` |
| Measure | `core/layout/inline/text_fit_utils.cc` ShouldApplyTextFit 237-254 (off with floats, initial letters, ruby), MeasurePerBlockScale 256-386, LineFitter 388-~568; `text_fit_scale.h:15`, `:27` | new `pkg/layout/text_fit_utils.go`, `text_fit_scale.go` |
| Two passes | `core/layout/block_layout_algorithm.cc:666-778`; `inline_child_layout_context.cc:96`, `:106` | `block_layout.go`, `inline_child_layout_context.go` |
| Lines | `inline_layout_algorithm.cc:285`, 621, 659, 975, 1173, 1364-1374; `inline_box_state.cc:112`, 243, 316, 340-404, 1287-1309 | `inline_layout.go`, `inline_box_state.go` |
| Paint | `text_painter.cc:361`, 606, 801-814; `used_font.h`; `fragment_item.cc:792-862`; `highlight_painter.cc:365` | `render.go`, `text_decoration_info.go`, emphasis, highlights |

Split: W8a value + measure + lines (most tests), W8b paint of decorations, emphasis, highlights. spacing.html also touches W4/W4p.

## 5. File-touch matrix
★ = owned by the line-breaking lane.

| | line_breaker ★ | inline_item ★ | inline_layout ★ | block_layout | bidi / ruby / truncator / engine | render.go | css/style.go | pkg/text shaper + result | mazzy | other |
|---|---|---|---|---|---|---|---|---|---|---|
| W0 | | | | | | | | | X | |
| W1 | | | | | | | | X | | new pkg/text files |
| W2 | **X** | **X** | **X** | | X | | | X | | inline_node.go |
| W3 | | | x (fragment field) | | x | **X** | | | | paint_layer, svg_text |
| W4 | x | | | | | x | | X | | |
| W4p | x (resolve call) | | | | | x | X | | | |
| W5 | | **x (one function)** | | | | x (delete two functions) | X | | | frame_caret |
| W6 | | x | | | | | x | X | | |
| W7 | x (via W2b) | | | | | | x | X | | |
| W8 | | | **X** | X | | X | X | | | inline_box_state |
| W9, W10, W11 | | | | | | W10 | W11 | X | | |
| W12 | | | | | | | x | fontcache | X | |
| W14, W17, W18 | | | | | | | x (separate functions) | W17 selector | | |
| W13, W15, W16 | | | | | | | | | | js/dom, css_primitive_value, measure |

**Cannot run in parallel**
- W2 with the line-breaking lane. Either that lane takes W2b, or W2 starts after it merges.
- W2, W3, W4, W6, W7, W9, W10 with each other: same shaper, result, or fragment types. Order: W0 → W1 → W2a → W3 → W4 → W2b → W6, W7, W9–W11.
- W8 with W2a or line-breaking edits in `inline_layout.go`; W8b with W3.

**Can start now, side by side**: W0; W1's iterators; W5 (agree the one `inline_item.go` function with the line-breaking lane); W4p; W13–W18; W8a if `inline_layout.go` is agreed. `style.go` is shared by W4p, W5, W8, W14, W17, W18, but in separate functions: small merges, not blocking.
