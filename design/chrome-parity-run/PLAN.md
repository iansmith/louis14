# Plan: finish Chrome parity (2026-12-22)

Master `de13d8c9`. **505 tests** fail in louis14 and pass in Chrome 159. This plan is 69 work items on at most 4 lanes, about 95 PRs.

## Decisions (Ian, 2026-12-22)

1. The orchestrator merges PRs itself, in louis14 and mazarin, under the checks below.
2. The run is on the cloud box, orchestrator included. It replaces the box's stopped lanes.
3. The box's scheduled power-off (2026-12-23 01:30 UTC) is cancelled for this run. When the run finishes or stops, set a new one and tell Ian.
4. After the 505 tests pass, go on to Phase 2 without asking.
5. Third-party data and fonts are approved: Chromium's hyphenation patterns, ICU break data (Japanese, Thai, Khmer, Burmese), openly licensed fonts for five scripts, Liberation Mono as generic monospace. Commit data with its license files; fonts stay in the gitignored `fonts/`.
6. The `inline_layout.go` split in T3 is approved.
7. Close the 74 tickets found already done, each with its evidence.

## Vetting log

- Chrome sources: Chromium `a9f50e522efa9005e6ec765a9a785c74f5c2c86b` (2026-07-01), the copy on this machine and the SHA the code already cites. All 133 Blink citations below were opened there on 2026-12-22 by a script that checks the function name at the line.
- Chrome 159.0.8154.59 is `feb46ee808abee961e9321277b70b55697d3f8ad` (2026-12-02), the version the pass/fail results come from. "`file:N` → M" gives the line in each. "renamed" means the function has a new name in 159.
- **Lanes port the Chrome 159 form** when the two differ, and cite both SHAs. Drift is small in `line_breaker.cc` (142 lines added of 4,767) and large in `shape_result.cc` (780 of 2,641).
- Blink paths are under `third_party/blink/renderer/` unless they start with `ui/`.

## Scope

- In scope: a test in the corpus that Chrome passes. A test Chrome fails is not counted, listed or worked on.
- Edge no longer matters. The old queue skipped 15 tests that only Edge fails; they are back in.
- 26 failing tests had no published Chrome result. Run in Chrome 159 here: 11 fail there too (dropped), 15 pass. Of those, `overflow-clip-003` is dropped as well, because Chrome with classic scrollbars fails it the same way louis14 does.
- The Mac gives exactly the cloud box's fail lists: 46 sections, 8,352 tests, 97 seconds.

| Section | Tests |
|---|---|
| css-text | 418 |
| css-fonts | 14 |
| css-contain | 8 |
| css-ui | 8 |
| css-images | 7 |
| css-text-decor | 6 |
| css-values | 6 |
| selectors | 6 |
| css-backgrounds | 4 |
| css-variables | 4 |
| css-color | 3 |
| css-grid | 3 |
| css-overflow | 3 |
| css-sizing | 3 |
| css-inline | 2 |
| mediaqueries | 2 |
| css-multicol | 1 |
| css-nesting | 1 |
| css-position | 1 |
| css-pseudo | 1 |
| css-ruby | 1 |
| css-transforms | 1 |
| css-will-change | 1 |
| filter-effects | 1 |
| **Total** | **505** |

## Lanes

Computed by `schedule.py` in this folder: each item lists the files it edits, and the script asserts that no two running items share one. Position is in relative size units, not hours. Total work 193 units, longest dependency chain 30, end at 49.

A lane is one subagent at a time. **O** = the complex-work model, *S* = Sonnet 5.6 High.

- **Lane 1:** *C1* (0–1) → *C2* (1–4) → *X1* (4–7) → **T3** (7–13) → **S2** (13–18) → **S3** (18–23) → **T7** (23–26) → **T12** (26–29) → **S7** (29–34) → **T10** (34–37) → **C24** (37–41) → **C16** (41–44) → **P14** (44–47) → *P13* (47–49)
- **Lane 2:** **T1** (0–2) → **T2** (2–5) → *P1* (5–6) → **P10** (6–11) → **P7** (11–14) → **T11** (14–17) → **T13** (17–20) → **T14** (20–25) → **X2** (25–30) → **T9** (30–33) → **T6** (33–36) → **T15** (36–38) → **P5** (38–39) → **S11** (39–42) → **S9** (42–45) → **S12** (45–47) → *P4* (47–48)
- **Lane 3:** **S0** (0–3) → **S1** (3–8) → **P6** (8–11) → **P11** (11–16) → *C6* (16–17) → *C7* (17–19) → **S5** (19–23) → *S4* (23–25) → **S6** (25–28) → **T8** (28–31) → **C22** (31–36) → **C23** (36–40) → **C20** (40–43) → **C8** (43–45) → *C12* (45–47) → *S10* (47–48)
- **Lane 4:** *C4* (0–1) → *C13* (1–2) → *T5* (2–3) → *C17* (3–5) → *T4* (5–6) → *C14* (6–7) → *C3* (7–8) → **C5** (8–12) → *C11* (12–14) → **C15** (14–17) → **C21** (17–20) → *C10* (20–22) → **C18** (22–25) → **C19** (25–30) → **P12** (30–34) → **S8** (34–37) → *P3* (37–38) → **P9** (38–42) → *P2* (42–43) → **P8** (43–45) → *C9* (45–47) → *T16* (47–48)

| Position | Tests fixed | Share |
|---|---|---|
| 5 | 146 | 28% |
| 10 | 195 | 38% |
| 15 | 224 | 44% |
| 20 | 255 | 50% |
| 25 | 314 | 62% |
| 30 | 386 | 76% |
| 35 | 426 | 84% |
| 40 | 480 | 95% |
| 45 | 493 | 97% |
| 49 | 505 | 100% |

How the split avoids conflicts:

- `line_breaker.go` and `inline_layout.go` have one owner at a time: T1, T2, T3, S2, then the smaller items. `inline_item.go` goes T1, T5, X1, T3, S2.
- C2 adds every text property first, so text lanes never edit `style.go`.
- T3 moves justification, balancing and bidi reordering into their own files, named as in Blink, so T8, T10 and T14 can run beside other work.
- `render.go` passes from T1 to X1 to the paint items to S3, never two at once.
- A lock is held from launch until merge, not until the PR opens. When real durations differ from the estimate, the orchestrator reruns the script; it never launches an item whose files are held.
- A lane that needs an unlisted file stops and asks. Before its PR, `git diff --name-only` must be a subset of its list plus tests.

## Work items

Size: 1 = small, 3 = one subsystem, 5–6 = several slices. Files marked `+` are new. Prefixes: T line layout, S shaping, X large text features, C style/script/forms, P paint/grid/SVG.

### T: line layout

| Item | Tests | Model | Size | After | LOU | Files | Chrome reference: pin → 159 |
|---|---|---|---|---|---|---|---|
| **T1** Finish #717: only space/LF/tab/CR collapse. Rebase #717. It breaks `hyphens-auto-003`, which Chrome passes: make the U+3000 run hang after the preceding space before merging. The other 8 tests it breaks also fail in Chrome. | 34 | Opus | 2 | – | 1239 (#717) | `layout/flex_layout.go`<br>`layout/grid_layout.go`<br>`layout/inline_item.go`<br>`layout/inline_layout.go`<br>`layout/layout_tree_builder.go`<br>`layout/line_breaker.go`<br>`layout/ruby_inline_items.go`<br>`layout/svg/svg_text.go`<br>`render/render.go`<br>`text/character.go`<br>`text/harfbuzz_face.go`<br>`text/harfbuzz_shaper.go`<br>`text/measure.go`<br>`text/text_break_iterator.go` | `platform/text/character.h:150` (IsCollapsibleSpace) → 179<br>`core/layout/inline/line_breaker.cc:2471` (ShouldBreakSpaces) → 2506 |
| **T2** LineInfo: alignment width, hang width, bidi trailing spaces, break-spaces. New `line_info.go` holding `LineInfo` with Blink's methods. Alignment uses the width without hanging spaces; `break-spaces` spaces do not hang; trailing spaces take the base bidi level. | 64 | Opus | 3 | T1, C1 | 1287, 1291 | `layout/bidi.go`<br>`layout/inline_layout.go`<br>`layout/line_breaker.go`<br>`layout/line_info.go+` | `core/layout/inline/line_info.h:157` (WidthForAlignment) → 157<br>`core/layout/inline/line_info.cc:275` (UpdateTextAlign) → 275<br>`core/layout/inline/line_info.cc:291` (ComputeTrailingSpaceWidth) → 291<br>`core/layout/inline/line_breaker.cc:2758` (SplitTrailingBidiPreservedSpace) → 2794<br>`core/layout/inline/inline_layout_algorithm.cc:938` (ApplyTextAlign) → 949 |
| **T3** LineBreaker re-port: states, trailing spaces, overflow/rewind; split inline_layout.go. Four PRs: (a) result flags on `InlineItemResult`; (b) `LineBreakState` and `HandleTrailingSpaces`; (c) `HandleOverflow`, `RewindOverflow`, `RetryAfterOverflow`; (d) `<wbr>` and tabs as control items. Also moves existing code out of `inline_layout.go` into `justification_utils.go`, `paragraph_line_breaker.go` and `logical_line_builder.go`, so later items do not collide. The survey's quick patch for trailing spaces must not ship: it breaks two css-sizing tests Chrome passes. | 14 | Opus | 6 | T2, T5, X1 | 1287, 1288, 1284 | `layout/bidi.go`<br>`layout/inline_item.go`<br>`layout/inline_item_result.go+`<br>`layout/inline_layout.go`<br>`layout/justification_utils.go+`<br>`layout/line_breaker.go`<br>`layout/line_breaker_ruby.go`<br>`layout/logical_line_builder.go+`<br>`layout/min_max_sizing.go`<br>`layout/paragraph_line_breaker.go+` | `core/layout/inline/line_breaker.h:160` (LineBreakState) → 165<br>`core/layout/inline/line_breaker.cc:1009` (BreakLine) → 1024<br>`core/layout/inline/line_breaker.cc:2426` (HandleTrailingSpaces) → 2461<br>`core/layout/inline/line_breaker.cc:4069` (HandleOverflow) → 4138<br>`core/layout/inline/line_breaker.cc:4324` (RewindOverflow) → 4393<br>`core/layout/inline/inline_item_result.h:161` (may_break_inside) → 161 |
| **T4** line-break: loose rules. Apply the loose rules from ICU: `line_loose.txt:346`, `line_loose_cj.txt:359` @ ICU `d578f2e8`. | 5 | Sonnet | 1 | T1 | 1286 | `text/text_break_iterator.go` | see text |
| **T5** Segment break beside U+200B. Drop a newline next to U+200B, looking across items. | 2 | Sonnet | 1 | T1 | 1287 | `layout/inline_item.go` | `core/layout/inline/inline_items_builder.cc:104` (ShouldRemoveNewline) → 91 |
| **T6** Tabs as control items. A tab is a control item with its own shape result; delete the recomputation in `render.go`. | 24 | Opus | 3 | T3, S3, C2 | 1293, 1287 | `layout/inline_item.go`<br>`layout/line_breaker.go`<br>`render/render.go`<br>`text/font.go`<br>`text/shape_result.go` | `core/layout/inline/line_breaker.cc:2944` (HandleControlItem) → 2980<br>`platform/fonts/font.cc:303` (TabWidth) → 365<br>`platform/fonts/shaping/shape_result.cc:1897` (CreateForTabulationCharacters) → 2093 |
| **T7** HyphenString and per-item hyphen. `hyphenate-character`, U+2010 when the font has it, hyphen stored on the item result, breaks at soft hyphens on item edges. | 12 | Opus | 3 | T3, S5, C2 | 1295, 1284 | `layout/hyphen_result.go+`<br>`layout/inline_layout_ruby.go`<br>`layout/line_breaker.go` | `core/style/computed_style.cc:1806` (HyphenString) → 1815<br>`core/layout/inline/line_breaker.cc:732` (AddHyphen) → 736 |
| **T8** Justification. `text-justify` and expansion opportunities per character class; stop at `EndOffsetForJustify`. | 17 | Opus | 3 | T3, S4, C2 | 1291 | `layout/justification_utils.go+`<br>`text/justification_opportunity.go+`<br>`text/shape_result.go` | `core/layout/inline/justification_utils.cc:314` (ApplyJustification) → 315<br>`platform/text/justification_opportunity.cc:39` (CheckOpportunity) → 39 |
| **T9** text-indent: hanging, each-line, OOF static position. `hanging` and `each-line`; indent on the first line only for min-content; static position of out-of-flow boxes. | 8 | Opus | 3 | T3, C2 | 1291 | `layout/inline_layout.go`<br>`layout/line_breaker.go`<br>`layout/min_max_sizing.go` | `core/layout/inline/line_breaker.cc:45` (ShouldApplyTextIndent) → 46<br>`core/layout/inline/line_breaker.cc:810` (PrepareNextLine) → 814<br>`core/layout/inline/inline_layout_algorithm.cc:760` (PlaceOutOfFlowObjects) → 769 |
| **T10** text-wrap: balance (ParagraphLineBreaker, ScoreLineBreaker). Port the bisection and the score-based balancer; replaces the line-count search. | 9 | Opus | 3 | T3, T9 | 1287 | `layout/paragraph_line_breaker.go+`<br>`layout/score_line_breaker.go+` | `core/layout/inline/paragraph_line_breaker.cc:145` (AttemptParagraphBalancing) → 145<br>`core/layout/inline/score_line_breaker.cc:168` (BalanceBreakPoints) → 170 |
| **T11** word-break: auto-phrase. Japanese phrase breaks from ICU's own model: `source/data/brkitr/adaboost/jaml.txt`, engine `source/common/mlbe.cpp:36` @ ICU `d578f2e8`. | 9 | Opus | 3 | T3, T4 | 1288, 1309 | `text/phrase data+`<br>`text/text_break_iterator.go` | `platform/text/text_break_iterator.h:274` (LocaleWithKeyword) → 264<br>`platform/text/layout_locale.cc:368` (LocaleWithBreakKeyword) → 378<br>`core/layout/inline/line_breaker.cc:4241` (disable_phrase_) → 4310 |
| **T12** hyphens: auto with Chromium's patterns. Pattern matcher plus the files Chromium ships in `third_party/hyphenation-patterns`; `hyphenate-limit-chars`. Replaces the suffix-guessing function. | 10 | Opus | 3 | T7 | 1295 | `layout/line_breaker.go`<br>`text/hyphenation.go+` | `platform/text/hyphenation.cc:12` (Initialize) → 13<br>`platform/text/hyphenation/hyphenation_minikin.cc:166` (HyphenLocations) → 167 |
| **T13** Thai/Khmer/Burmese dictionaries; fonts for 5 scripts. ICU `source/common/dictbe.cpp:233` (Thai), `:666` (Burmese), `:872` (Khmer) @ `d578f2e8` with its dictionaries, plus openly licensed fonts for the five scripts. | 7 | Opus | 3 | T11 | 1288 | `fonts/`<br>`text/dictionary_break_engine.go+`<br>`text/text_break_iterator.go` | see text |
| **T14** Bidi reorder and box rebuild. Keep bidi controls as items; reorder on the logical line; rebuild box edges after reordering. | 2 | Opus | 5 | T3 | 710 | `layout/bidi.go`<br>`layout/inline_box_state.go`<br>`layout/inline_item.go`<br>`layout/inline_node.go+`<br>`layout/logical_line_builder.go+` | `core/layout/inline/logical_line_builder.cc:688` (BidiReorder) → 693<br>`core/layout/inline/inline_box_state.cc:690` (UpdateAfterReorder) → 702<br>`core/layout/inline/inline_box_state.cc:986` (CreateBoxFragments) → 998 |
| **T15** Trace the 8 unexplained white-space/bidi tests. Eight tests with no proven cause. Re-run after T3 and T14 (some should already pass), then trace the rest. | 8 | Opus | 2 | T14, S5 | 1287, 1309 | `layout/inline_layout.go`<br>`layout/line_breaker.go` | `core/layout/inline/logical_line_builder.cc:726` → 731 |
| **T16** Re-import line-breaking-text-001 from upstream. Our copy has one block where its reference has two. Sync both files from upstream. | 1 | Sonnet | 1 | – | 1286 | `testdata` | see text |

### S: shaping

| Item | Tests | Model | Size | After | LOU | Files | Chrome reference: pin → 159 |
|---|---|---|---|---|---|---|---|
| **S0** mazarin: context, direction, script, ranged features, DrawGlyphs. A mazarin PR, made in a separate clone. Additive API. | 0 | Opus | 3 | – | 1292 (mazarin) | `mazarin/textshape` | `platform/fonts/shaping/harfbuzz_shaper.cc:308` (ShapeRange) → 312 |
| **S1** RunSegmenter, ShapeResult/ShapeResultView, HarfBuzzShaper. Two PRs: iterators, then shaper and results. Reuses the two RED test files from #722, which is then closed. | 0 | Opus | 5 | S0, T1 | 1303 (replaces #722) | `text/font.go`<br>`text/harfbuzz_shaper.go`<br>`text/run_segmenter.go+`<br>`text/script_run_iterator.go+`<br>`text/shape_result.go`<br>`text/shape_result_view.go+` | `platform/fonts/shaping/run_segmenter.cc:44` (Consume) → 43<br>`platform/fonts/shaping/harfbuzz_shaper.cc:965` (ShapeSegment) → 893<br>`platform/fonts/shaping/harfbuzz_shaper.cc:1146` (Shape) → 1091<br>`platform/fonts/shaping/shape_result_view.cc:289` (Create) → 303<br>`platform/fonts/script_run_iterator.cc:325` (Consume) → 320 |
| **S2** InlineNode::ShapeText across items. Shape each run once with the whole inline context, then cut per item. Deletes `applyCrossSpanKerning` and `canMergeShapingContext`. | 0 | Opus | 5 | S1, T3 | 1292 | `layout/bidi.go`<br>`layout/engine.go`<br>`layout/font_orientation_segments.go`<br>`layout/inline_item.go`<br>`layout/inline_layout.go`<br>`layout/inline_layout_ruby.go`<br>`layout/inline_node.go+`<br>`layout/line_breaker.go`<br>`layout/line_truncator.go` | `core/layout/inline/inline_node.cc:1551` (ShapeText) → 1541<br>`core/layout/inline/inline_node.cc:472` (ShouldBreakShaping) → 472<br>`core/layout/inline/inline_node.cc:1799` (FirstLine) → 1787<br>`core/layout/inline/inline_item_segment.cc:255` (ShapeText) → 246 |
| **S3** Paint the shaped glyphs. Draw the glyphs layout chose instead of shaping again. Deletes RTL string reversal and character-by-character spacing. Fixes S2's tests. | 35 | Opus | 5 | S2 | 1292, 1296, 1220 | `layout/inline_layout.go`<br>`render/frame_caret.go`<br>`render/paint_layer.go`<br>`render/render.go`<br>`render/svg_text_painter.go`<br>`render/text_decoration_skip_ink.go` | `platform/fonts/shaping/shape_result_bloberizer.cc:520` (FillGlyphsNG) → renamed |
| **S4** ShapeResultSpacing: letter/word spacing per cluster. Spacing per glyph cluster; none inside cursive scripts. | 9 | Sonnet | 2 | S3 | 1293, 1227, 1071 | `render/render.go`<br>`text/shape_result.go`<br>`text/shape_result_spacing.go+` | `platform/fonts/shaping/shape_result_spacing.cc:103` (ComputeSpacing) → 104<br>`platform/fonts/shaping/shape_result.cc:992` (ApplySpacing) → 1116 |
| **S5** ShapingLineBreaker: reshape at line ends. Look up break candidates by position and reshape only the unsafe edges. | 4 | Opus | 4 | S2 | 1292 | `layout/line_breaker.go`<br>`text/shape_result.go`<br>`text/shaping_line_breaker.go+` | `platform/fonts/shaping/shaping_line_breaker.cc:255` (ShapeLine) → 259<br>`core/layout/inline/line_breaker.cc:1603` (BreakText) → 1639 |
| **S6** text-autospace. `text-autospace`, including removal at line ends. | 23 | Opus | 3 | S4, S5, C2, C14 | 1290 | `layout/inline_node.go+`<br>`layout/text_auto_space.go+`<br>`text/shape_result.go`<br>`text/shaping_line_breaker.go+` | `core/layout/inline/text_auto_space.cc:242` (Apply) → 242<br>`platform/fonts/shaping/shape_result.cc:1283` (UnapplyAutoSpacing) → 1409 |
| **S7** text-spacing-trim (HanKerning). Default is `normal`, so all CJK text changes: gate every CJK section. | 13 | Opus | 5 | S5, C2 | 1290, 1309 | `text/han_kerning.go+`<br>`text/harfbuzz_shaper.go`<br>`text/shaping_line_breaker.go+` | `platform/fonts/shaping/han_kerning.cc:221` (AppendFontFeatures) → 221<br>`platform/fonts/shaping/shaping_line_breaker.cc:351` (han_kerning) → renamed |
| **S8** Emoji and variation selectors. Emoji presentation and `font-variant-emoji`. | 4 | Opus | 3 | S1 | 706 | `text/font_fallback_iterator.go`<br>`text/harfbuzz_shaper.go`<br>`text/symbols_iterator.go+` | `platform/fonts/symbols_iterator.cc:34` (Consume) → 34<br>`platform/fonts/shaping/variation_selector_mode.cc:9` (ShouldIgnoreVariationSelector) → 9 |
| **S9** Small caps in the shaper. Split runs by case in the shaper; delete `drawTextSmallCaps`. | 2 | Opus | 3 | S3 | 1313 | `render/render.go`<br>`text/harfbuzz_shaper.go`<br>`text/small_caps_iterator.go+` | `platform/fonts/shaping/harfbuzz_shaper.cc:849` (SplitUntilNextCaseChange) → 770<br>`platform/fonts/small_caps_iterator.cc:18` (Consume) → 18 |
| **S10** font-language-override. Pass the OpenType language to HarfBuzz. | 1 | Sonnet | 1 | S1, C2 | 1314 | `text/font_features.go`<br>`text/harfbuzz_shaper.go` | `platform/fonts/shaping/harfbuzz_shaper.cc:943` (GetLanguageFromFontDescription) → 864<br>`core/css/css_properties.json5:1806` (font-language-override) → 1889 |
| **S11** font-variation-settings and MVAR metrics. Variations at font opening, and underline metrics from MVAR. | 2 | Opus | 3 | S0, C2, T1 | 1024 | `text/font_metrics.go`<br>`text/fontcache.go`<br>`text/measure.go`<br>`text/css_font_selector.go`<br>`layout/line_breaker.go`<br>`render/render.go`<br>`render/paint_layer.go` | `platform/fonts/font_custom_platform_data.cc:113` (variation_settings) → 117<br>`platform/fonts/simple_font_data.cc:140` (hasUnderlinePosition) → 142 |
| **S12** Trace the 3 unexplained decoration ends. Three tests with no proven cause; the suspect is Skia's advance rounding. Re-run after S3 first. | 3 | Opus | 2 | S3, S4 | 1129, 662 | `render/render.go`<br>`render/text_decoration_info.go` | `platform/fonts/skia/skia_text_metrics.cc:31` → 31 |

### X: text features

| Item | Tests | Model | Size | After | LOU | Files | Chrome reference: pin → 159 |
|---|---|---|---|---|---|---|---|
| **X1** text-transform (case mapping, capitalize, math-auto, full-width). Full Unicode mapping, Greek/Turkish/Lithuanian/Dutch tailoring, `capitalize` before layout, `math-auto`, `full-width`. Chrome 159 uses `CapitalizeWithPreviousCodePoint` with `ICUCapitalization` on: port that form. | 39 | Sonnet | 3 | T1, C2 | 1289 | `css/style.go`<br>`css/text_transform.go+`<br>`layout/inline_item.go`<br>`render/frame_caret.go`<br>`render/render.go` | `core/style/computed_style.cc:1968` (ApplyTextTransform) → 1969<br>`core/layout/layout_text.cc:888` (TransformAndSecureText) → 859<br>`platform/text/capitalize.cc:16` (Capitalize) → renamed |
| **X2** text-fit. Two PRs: measuring and lines, then paint. Port scaling only: `CssTextFitReshaping` has no status. | 19 | Opus | 5 | T3, C2, S3 | 1294 | `layout/block_layout.go`<br>`layout/inline_box_state.go`<br>`layout/inline_child_layout_context.go`<br>`layout/inline_layout.go`<br>`layout/text_fit_utils.go+`<br>`render/render.go`<br>`render/text_decoration_info.go` | `core/layout/inline/text_fit_utils.cc:237` (ShouldApplyTextFit) → 237<br>`core/layout/block_layout_algorithm.cc:666` (ParagraphScale) → 650<br>`platform/runtime_enabled_features.json5:2054` (CssTextFit) → 2271<br>`core/css/css_properties.json5:7890` (text-fit) → 8124 |

### C: style, script, forms, frames

| Item | Tests | Model | Size | After | LOU | Files | Chrome reference: pin → 159 |
|---|---|---|---|---|---|---|---|
| **C1** font shorthand: spaces round the slash. One tokenising fix; 39 tests load the wrong font without it. | 39 | Sonnet | 1 | – | 1286 | `css/style.go` | `core/css/properties/shorthands/shorthands_custom.cc:3094` (ConsumeFont) → 3214<br>`core/css/properties/shorthands/shorthands_custom.cc:3253` (ConsumeSlashIncludingWhitespace) → 3373 |
| **C2** Text properties parsed and computed as Blink does. Parse and compute every property the text lanes need, so that they never edit `style.go`: `text-justify`, `text-indent` keywords, `hyphenate-character`, `hyphenate-limit-chars`, `tab-size`, `text-autospace`, `text-spacing-trim`, `text-fit`, `font-language-override`, `font-variation-settings`, `text-wrap-mode`. | 1 | Sonnet | 3 | C1 | 1324 | `css/css_properties.go`<br>`css/style.go` | `core/css/css_properties.json5:6173` (autospace) → 6343<br>`core/css/css_properties.json5:6340` (text-indent) → 6538<br>`core/css/css_properties.json5:6355` (text-justify) → 6553<br>`core/css/css_properties.json5:7412` (hyphenate-character) → 7640<br>`core/css/css_properties.json5:8053` (text-wrap-mode) → 8293 |
| **C3** Percentage letter-/word-spacing. Keep a Length and resolve it against the font size. | 4 | Sonnet | 1 | C2 | 1293 | `css/animation.go`<br>`css/style.go` | `core/css/css_properties.json5:4181` (letter-spacing) → 4268 |
| **C4** text-align: match-parent. Resolve against the parent's direction at inheritance. | 2 | Sonnet | 1 | – | 1291 | `css/cascade.go` | `core/style/computed_style.cc:1845` (kMatchParent) → 1854<br>`core/css/css_properties.json5:6125` (match-parent) → 6289 |
| **C5** Custom properties resolved at the parent; cycles; deferred shorthands. Resolve at the parent, detect cycles across properties, defer every shorthand that contains `var()`. | 3 | Opus | 4 | C4, C3 | 1308 | `css/cascade.go`<br>`css/cascade_resolver.go+`<br>`css/style.go` | `core/css/resolver/style_cascade.cc:1349` (ResolveCustomProperty) → 1392<br>`core/css/resolver/style_cascade.cc:1444` (ResolvePendingSubstitution) → 1487<br>`core/css/resolver/cascade_resolver.cc:31` (DetectCycle) → 39 |
| **C6** Border width floor; background-size calc(). Two small PRs. | 2 | Sonnet | 1 | C5 | 708, 864 | `css/style.go`<br>`js/computed_style.go`<br>`render/background_image_geometry.go` | `core/css/resolver/style_builder_converter.cc:1964` (ClampLineWidth) → 1965<br>`core/paint/background_image_geometry.cc:406` (CalculateFillTileSize) → 407 |
| **C7** Generic monospace, from-font, rcap/rex, empty family, Liberation Mono. Small PRs: generic family by identity not by name, `font-size-adjust: from-font`, four units, empty family name, Liberation Mono as the generic monospace face. | 9 | Sonnet | 2 | T1, C6 | 1210, 939, 1315 | `css/css_primitive_value.go`<br>`css/style.go`<br>`text/css_font_selector.go`<br>`text/measure.go` | `core/css/resolver/font_builder.cc:402` (SizeAdjust) → 403 |
| **C8** {} block as a declaration value. Try a declaration first, then a nested rule. | 1 | Opus | 2 | – | 1308 | `css/stylesheet.go` | `core/css/parser/css_parser_impl.cc:3035` (ConsumeBlockContents) → 3184<br>`core/css/parser/css_parser_impl.cc:3308` (ConsumeDeclaration) → 3463 |
| **C9** min()/max()/calc() interpolation. Interpolate as `calc()`. | 1 | Sonnet | 2 | C3 | 865 | `css/animation.go` | `core/animation/interpolable_length.cc:651` (Interpolate) → 644 |
| **C10** <base href>; stylesheets in child frames; URL space. Base URL per document and per sheet; child frames load their stylesheets; the runner resolves `../` in URL space. | 2 | Sonnet | 2 | C5 | 868, 1192 | `css/cascade.go`<br>`css/css_style_sheet.go`<br>`html/parser.go`<br>`layout/engine.go`<br>`visualtest` | `core/dom/document.cc:4985` (UpdateBaseURL) → 5107 |
| **C11** of-type with prefixes; checkedness; iframe size attributes. Three small PRs. | 3 | Sonnet | 2 | C5 | 631, 1316 | `css/cascade.go`<br>`css/matcher.go`<br>`html/dom.go`<br>`js/dom.go` | `core/dom/nth_index_cache.cc:315` (NthOfTypeIndex) → 316<br>`core/html/forms/html_input_element.cc:1191` (SetChecked) → 1204<br>`core/html/html_iframe_element.cc:146` (CollectStyleForPresentationAttribute) → 182 |
| **C12** Truncate lengths to LayoutUnit; 15px scrollbars. Two PRs, each with a wide gate. Truncate through float32. One scrollbar constant instead of two. | 2 | Sonnet | 2 | C4 | 516, 882 | `css/cascade.go`<br>`layout/fragment_geometry.go` | `platform/geometry/length_functions.cc:60` (MinimumValueForLengthInternal) → 60<br>`ui/native_theme/native_theme_base.cc:269` (GetVerticalScrollbarButtonSize) → 269 |
| **C13** Range.selectNode; createLinearGradient. Two small PRs. | 3 | Sonnet | 1 | – | 1317 | `js/canvas_rendering_context_2d.go`<br>`js/dom_selection.go` | `core/dom/range.cc:1213` (selectNode) → 1191 |
| **C14** CharacterData.replaceData/deleteData. The two tests that need this also need S6, and are counted there. | 0 | Sonnet | 1 | – | 1290 | `js/dom.go` | `core/dom/character_data.cc:159` (replaceData) → 157 |
| **C15** Scroll into view, including focus(). Script and focus scrolling. | 2 | Opus | 3 | C11 | 753, 874 | `js/dom.go`<br>`js/scroll_into_view.go+` | `core/scroll/scroll_into_view_util.cc:646` (GetScrollOffsetToExpose) → 818<br>`core/dom/element.cc:2270` (scrollIntoView) → 2382 |
| **C16** display: table-column on any element. Columns by computed display instead of by tag. | 1 | Opus | 3 | C7, T14 | 1212 | `css/cascade.go`<br>`css/contain.go`<br>`css/style.go`<br>`layout/inline_item.go`<br>`layout/layout_tree_builder.go`<br>`layout/table_layout.go` | `core/layout/table/layout_table_column_visitor.h:34` (VisitLayoutTableColumn) → 34<br>`core/layout/layout_object.cc:342` (CreateObject) → 414 |
| **C17** <picture> source selection. `<source srcset>` and media matching. | 1 | Sonnet | 2 | – | 1213 | `html/html_srcset_parser.go+`<br>`js/html_image_element.go` | `core/html/html_image_element.cc:475` (FindBestFitImageFromPictureParent) → 549 |
| **C18** Cross-origin image orientation; URL class; image documents. The runner must keep each resource's origin. Then orientation, `URL`, image documents. | 7 | Opus | 3 | C10, C13, C17 | 616, 639, 615 | `images/loader.go`<br>`js/canvas_rendering_context_2d.go`<br>`js/dom.go`<br>`layout/engine.go`<br>`layout/intrinsic_sizing.go`<br>`visualtest` | `core/loader/resource/image_resource_content.cc:347` (ForceOrientationIfNecessary) → 348<br>`core/html/image_document.cc:233` (CreateDocumentStructure) → 252 |
| **C19** Form controls: inner editor, button text, range; textarea scrollbar. Four PRs: range, buttons, inner editor, textarea scrollbar. The inner editor makes values visible corpus-wide, so expect false passes to surface. | 8 | Opus | 5 | C18, C15, T3 | 1118, 894, 854, 687, 584 | `css/cascade.go`<br>`html/text_control_element.go`<br>`js/dom.go`<br>`layout/intrinsic_sizing.go`<br>`layout/layout_tree_builder.go`<br>`layout/length_utils.go`<br>`layout/min_max_sizing.go` | `core/layout/layout_box.cc:1339` (DefaultIntrinsicContentInlineSize) → 1248<br>`core/layout/block_node.cc:269` (ContentMinimumInlineSize) → 271<br>`core/html/forms/text_field_input_type.cc:464` (CreateShadowSubtree) → 471<br>`core/html/forms/base_button_input_type.cc:56` (CreateShadowSubtree) → 56 |
| **C20** Quirks-mode percentage heights. Document compat mode and this one quirk. | 1 | Opus | 3 | C10, C19 | 850, 825 | `html/dom.go`<br>`html/parser.go`<br>`layout/block_layout.go`<br>`layout/constraint_space.go`<br>`layout/length_utils.go` | `core/layout/length_utils.cc:1794` (AdjustChildPercentageSize) → 1800<br>`core/layout/block_node.cc:1253` (UseParentPercentageResolutionBlockSizeForChildren) → 1280 |
| **C21** Popover API and :popover-open. Popover API without the top layer. | 1 | Opus | 3 | C11 | 1318 | `css/cascade.go`<br>`css/matcher.go`<br>`js/dom.go` | `core/html/html_element.cc:1808` (ShowPopoverInternal) → 2002 |
| **C22** Frame scripting on one event loop. `parent`, `postMessage`, one event loop. Only the first error is known, so more gaps will surface. | 2 | Opus | 5 | C18 | 1192, 1193 | `js/child_frame.go`<br>`js/engine.go`<br>`js/event_loop.go`<br>`layout/engine.go` | `core/frame/local_dom_window.cc:1347` (DispatchPostMessage) → 1348 |
| **C23** Hover and testdriver actions. Real hit testing behind `:hover`, driven by testdriver actions. | 1 | Opus | 4 | C21, C10 | 1319 | `css/matcher.go`<br>`js/event_target.go`<br>`visualtest` | `core/dom/document.cc:8880` (UpdateHoverActiveState) → 9081<br>`core/input/event_handler.cc:399` (HitTestResultAtLocation) → 397 |
| **C24** Scroll snap for ::column. One test, a whole feature. Last. | 1 | Opus | 4 | C15 | 880 | `css/style.go`<br>`js/dom.go`<br>`js/snap_coordinator.go+` | `core/page/scrolling/snap_coordinator.cc:74` (UpdateSnapContainerData) → 81 |

### P: paint, grid, SVG

| Item | Tests | Model | Size | After | LOU | Files | Chrome reference: pin → 159 |
|---|---|---|---|---|---|---|---|
| **P1** Grid row contribution re-measure. Proven by prototype. | 1 | Sonnet | 1 | – | 1320 | `layout/grid_track_sizing_algorithm.go` | `core/layout/grid/grid_layout_algorithm.cc:1460` (CreateConstraintSpaceForMeasure) → 1507 |
| **P2** PaintGroup on ruby sub-lines. Proven by prototype. | 2 | Sonnet | 1 | – | 1211 | `layout/inline_layout_ruby.go` | `core/layout/layout_object.cc:1211` (PaintingLayer) → 1333<br>`core/layout/layout_inline.cc:760` (LayerTypeRequired) → 847 |
| **P3** border-image default object size; gradient stop units. Two small PRs; em stops proven by prototype. | 3 | Sonnet | 1 | – | 708, 1287 | `render/gradient.go`<br>`render/nine_piece_image_painter.go` | `core/paint/nine_piece_image_painter.cc:217` (default_object_size) → 217<br>`core/css/css_gradient_value.cc:705` (ComputeLength) → 708 |
| **P4** Abspos baseline must not stretch. Sync the stale test copy, remove its expected-failure line. | 1 | Sonnet | 1 | – | 1312 | `layout/out_of_flow_layout.go` | `core/layout/out_of_flow_layout_part.cc:2458` (auto_size_behavior) → 2588 |
| **P5** Floats in a zero-width container. Proven by prototype; gate CSS2 floats. | 3 | Opus | 1 | – | 1287 | `layout/exclusion_space.go` | `core/layout/exclusions/exclusion_space.cc:628` (FindLayoutOpportunity) → 646 |
| **P6** Opacity groups with out-of-flow children; empty inline stacking context. Two PRs. Fixed children stay in the group; the group clip does not cut children that escape it. | 2 | Opus | 3 | T1 | 1206, 1205 | `render/clip_paint_property_node.go`<br>`render/paint_layer.go`<br>`render/render.go` | `core/paint/paint_property_tree_builder.cc:1856` (EffectCanUseCurrentClipAsOutputClip) → 1995 |
| **P7** Highlight geometry in RTL and sideways-lr. Highlight rectangles in visual order. | 5 | Opus | 3 | P6 | 853 | `render/render.go`<br>`render/selection_paint.go` | `core/layout/inline/fragment_item.cc:1201` (LocalRect) → 1238<br>`core/paint/highlight_painter.cc:1063` (LocalRectInWritingModeSpace) → 1079 |
| **P8** Bidi split of the ellipsis string. One run per bidi level in the ellipsis. | 2 | Opus | 2 | T14, S2 | 1321 | `layout/line_truncator.go` | `core/layout/inline/line_truncator.cc:63` (SetupEllipsis) → 109 |
| **P9** Inline box background extent (with LOU-888/960/963). The simple fix breaks 16 tests, so it lands with the highlight, caret and first-line rules that go with it. | 1 | Opus | 4 | P7, S3 | 888, 960, 963 | `layout/inline_layout.go`<br>`layout/inline_layout_ruby.go`<br>`render/frame_caret.go`<br>`render/render.go`<br>`render/selection_paint.go` | `core/paint/highlight_painter.cc:836` (ComputeBackgroundRectForSelection) → 857 |
| **P10** Grid fragmentation. Rows and items break across columns. | 2 | Opus | 5 | P1, T1 | 1163 | `layout/grid_break_token_data.go+`<br>`layout/grid_layout.go`<br>`layout/grid_track_sizing_algorithm.go` | `core/layout/grid/grid_layout_algorithm.cc:1967` (PlaceGridItemsForFragmentation) → 1728 |
| **P11** Subgrid. After P10, same files. | 1 | Opus | 5 | P10 | 692 | `layout/grid_layout.go`<br>`layout/grid_sizing_tree.go+`<br>`layout/grid_track_sizing_algorithm.go` | `core/layout/grid/grid_layout_algorithm.cc:1410` (CreateConstraintSpaceForLayout) → 1457 |
| **P12** SVG foreignObject. A fixed-size block layout inside SVG. | 2 | Opus | 4 | C19, S3 | 629 | `layout/layout_tree_builder.go`<br>`layout/svg/svg_container.go`<br>`layout/svg/svg_node.go`<br>`render/paint_layer.go`<br>`render/svg_container_painter.go` | `core/layout/svg/layout_svg_foreign_object.cc:96` (UpdateSVGLayout) → 97 |
| **P13** Color scheme passed into SVG images. Pass the scheme through and add it to the image cache key. | 2 | Sonnet | 2 | C5, S3 | 710 | `css/cascade.go`<br>`css/media_values.go`<br>`layout/svg/svg_image.go`<br>`render/render.go`<br>`render/svg_image.go` | `core/css/style_engine.cc:4643` (ResolveColorSchemeForEmbedding) → 4802<br>`core/svg/graphics/svg_image_for_container.cc:96` (SVGImageForContainer) → 131 |
| **P14** Top layer and ::backdrop. Paint order and the backdrop box. | 1 | Opus | 3 | C21, P12 | 709 | `layout/layout_tree_builder.go`<br>`render/paint_layer.go` | `core/dom/document.cc:8549` (AddToTopLayer) → 8749 |

**Model choice.** Opus (45 items, 370 tests) takes structural ports, anything that changes most pages, and tests whose cause is not proven. Sonnet (24 items, 135 tests) takes items whose cause is known and whose change is local. A Sonnet item that fails its second review round moves to Opus.

## What is proven and what is not

- 161 of the 278 line-layout tests turned green in a throwaway prototype (commits saved in `evidence/linebreak-prototypes.patch`, not for merging).
- 26 of the 66 non-text tests were confirmed by prototype or a reduced page; the rest were read from the code.
- For shaping, causes were read from the code. No fix was tried, so S1–S7 carry the most risk.
- 11 tests have no proven cause: 8 in T15, 3 in S12.

## How it runs without you

Per item:
1. Lane starts from `origin/master` in its own worktree: `delegate_task`, `isolation: worktree`, model and effort set explicitly, `claude-opus-5-6` (complex) or `claude-sonnet-5-6` (not complex), effort `high` (Ian, 2026-12-26 for the model).
2. Lane re-reads its Blink functions at both SHAs, then commits RED tests, then the port. Blink's names, with the qualified symbol and SHA in a comment. One PR per cause.
3. `/simplify` before each commit; `/code-review` until a round is clean. After three rounds with real findings, the lane stops and I re-plan the item. (#722 went to eight rounds because its approach was wrong.)
4. Lane runs `scripts/wpt-gate.py` on its sections and reports. Lanes never merge.
5. I read the diff against Blink, run the unit tests and the full corpus on master plus the PR (97 seconds on the Mac; not yet timed on the box), and merge with `gh pr merge --merge` only if no test Chrome passes went red.
6. I update `STATE.md` in this folder, the Linear ticket and the lock table, then launch the next item.

Every 10 merges I rebuild the queue. If a count disagrees with this plan, the plan is corrected, not the test.

I stop and ask only for: a merge that would break a test Chrome passes, a change to an exported API outside the listed files, or two failed re-plans of one item.

## Before the first lane (orchestrator, in order)

1. Leave the box's old orchestrator and its lanes stopped. This plan takes over their tickets.
2. Check the box: `~/louis14` clean on `master` at `de13d8c9`, `~/mazzy` clean at `51878e8b` (both true at 17:42 UTC on 2026-12-22). About 27 GB of disk was free with 49 worktrees; watch it, and never delete a worktree with unmerged or uncommitted work.
3. Sources on the box: the pinned Blink tree is `~/blink-a9f50e52`; the Chrome 159 copies of the cited files are in `~/lane-scratch/plan-2026-12-22/b159/`. `full.py` and `run_scope.py` beside it were written for the Mac: their paths must be changed before they run on the box.
4. One tooling PR: `wptfyi.py`, `wpt-inventory.py` and `wpt-gate.py` judge by Chrome alone; CLAUDE.md's "Chrome or Edge" wording and its model rule follow.
5. File tickets for the items marked "new" (S9, S10, C7, C11, C13, C21, C23, P1, P8; some also have existing tickets). Close the 74 tickets in `evidence/tickets_to_close.md`.

## Phase 2: parity gaps that no failing test shows

27 items, from the tickets rated high importance plus three already started on the cloud box. 11 were confirmed with a small probe page; the rest were read from the code or the ticket. Same rules; file lists are added to `schedule.py` after each item's survey. The other 250 or so medium and low parity tickets stay in the backlog.

| LOU | Gap | Area | Model | Chrome reference @ pin |
|---|---|---|---|---|
| 1328 | Blocks laid out again when collapsing margins resolve, not their floats moved (added 2026-12-22 from P5; needs P5 merged) | layout | Opus | `core/layout/block_layout_algorithm.cc:1732` |
| 1215 / 517 | Fonts opened and measured at whole-pixel sizes | text | Opus | `platform/fonts/font_description.cc:271` |
| 1169 | Glyphs under a transform (louis14 half) | text | Opus | `core/paint/text_painter.cc:373` |
| 684 | Drop invalid declarations when parsing | css | Opus | `core/css/parser/css_property_parser.cc:75` |
| 683 | Property names are ASCII case-insensitive | css | Sonnet | `core/css/parser/css_property_parser.cc:329` |
| 804 | font shorthand resets its longhands | css | Sonnet | `core/css/properties/shorthands/shorthands_custom.cc:3094` |
| 1238 / 1034 | @container on pseudo-element rules | css | Sonnet | `core/css/element_rule_collector.cc:289` |
| 602 | UA stylesheet as a cascade origin | css | Opus | `core/css/resolver/style_resolver.cc:1147` |
| 1176 | 13px default for generic monospace | css | Sonnet | `core/css/font_size_functions.cc:221` |
| 1306 | Selector validity: unforgiving :has(), :not() | css | Opus | `core/css/parser/css_selector_parser.cc:410` |
| 700 | Per-chunk clip state | paint | Opus | `core/paint/paint_property_tree_builder.cc:1856` |
| 702 | Ink overflow for shadows, outlines, glyphs | paint | Opus | `core/layout/ink_overflow.cc:350` |
| 674 / 798 | mask-image layers through the effect tree | paint | Opus | `core/paint/css_mask_painter.cc:44` |
| 1184 | background-clip: text | paint | Opus | `core/paint/box_painter_base.cc:1507` |
| 1207 | z-index on static grid items | paint | Sonnet | `core/css/resolver/style_adjuster.cc:392` |
| 1150 | Automatic underline thickness | paint | Sonnet | `core/paint/text_decoration_info.cc:65` |
| 837 | line-clamp ellipsis | inline | Opus | `core/layout/inline/line_truncator.cc:173` |
| 1305, then 1270 | Vertical CJK baseline, then upright emphasis marks | inline | Opus | `core/layout/inline/inline_box_state.cc:109` |
| 1304 | Adjust SVG attribute names in the parser | svg | Sonnet | `core/html/parser/html_tree_builder.cc:701` |
| 1299 / 1144 | Opacity on SVG shapes, groups and images | svg | Opus | `core/paint/scoped_svg_paint_state.cc:65` |
| 786 | clip-path and mask on <g> | svg | Opus | `core/paint/clip_path_clipper.cc:184` |
| 1140 | Strokes scale with the transform (mazarin) | svg | Opus | `core/layout/svg/layout_svg_shape.cc:201` |
| 911 | Circle, ellipse and rx geometry from CSS | svg | Sonnet | `core/svg/svg_circle_element.cc:60` |
| 1280 | <textPath> | svg | Opus | `core/layout/svg/svg_text_layout_algorithm.cc:604` |
| 1107 / 669 | getComputedStyle: pseudo argument, frames, unset longhands | dom | Opus | `core/css/css_computed_style_declaration.cc:233` |
| 896 | EventTarget on window; Event constructor | dom | Opus | `core/dom/events/event_target.cc:528` |
| 1187 | Interpolate translate and rotate | animation | Sonnet | `core/animation/css_translate_interpolation_type.cc:96` |
| 1021 | Automatic underline offset | paint | Sonnet | `core/layout/text_decoration_offset.cc:91` |

## Files here

- `schedule.py`: items, files, dependencies, lane computation.
- `scope.json`: the in-scope tests with current diff sizes.
- `evidence/`: the four surveys (per-test causes, louis14 line numbers, more citations), the ticket triage, citation and drift data.
