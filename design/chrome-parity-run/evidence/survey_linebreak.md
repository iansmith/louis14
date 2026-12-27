# css-text line breaking / white space / alignment: root-cause survey (278 tests)

Blink pin `a9f50e522efa9005e6ec765a9a785c74f5c2c86b`. Blink paths are under `third_party/blink/renderer/`; with no directory they are in `core/layout/inline/`. louis14 is master `de13d8c9`; its line numbers are at that commit.

**Verified** = a throwaway prototype turned the tests green. **Read** = cause seen in louis14 code and Blink code (and usually in the images), no prototype. **Inferred** = plausible, not checked.

Prototypes are commits in the clone `/private/tmp/claude-501/-Users-iansmith-louis14/<id>/scratchpad/tri/linebreak/pr717` (diffs readable with `git show`; order `wip`=PR #717 merged with master, `bs`, `hang`, `font`, `bidi`, `zero`, `trail`, `loose`, `grad`, `segmp`). They were measured **cumulatively**, so each count is "newly passing on top of the previous ones", not an independent count. They are evidence, not mergeable code: no tests, some shortcuts.

## 1. Causes and counts

| # | Cause | Tests | Status |
|---|---|---|---|
| C1 | Non-CSS spaces (U+3000, U+2003, U+2028/9 …) collapsed or hung like U+0020: PR #717 / LOU-1239 | 34 | verified |
| C2 | `break-spaces`: fit checks strip trailing spaces, so spaces that must wrap hang | 40 | verified |
| C3 | Alignment/justify use the line width including hanging spaces; `text-align-last: justify` blocked at forced breaks | 16 | verified |
| C4 | `font: 25px / 1 Ahem` (spaces round the slash) is not parsed | 38 | verified |
| C5 | Trailing spaces keep their own bidi level (UAX #9 L1 not applied) | 8 | verified |
| C6 | Floats side by side in a zero-inline-size container never stack | 3 | verified |
| C7 | Trailing spaces in the *next* item don't stay on the line; hanging width counted in min-content and beside floats | 12 | verified |
| C8 | `line-break: loose` rules for IN, `！？`, East Asian PO/PR not applied (the code says so) | 5 | verified |
| C9 | Gradient stops accept only px, % and 0, not em | 2 | verified |
| C10 | Newline next to U+200B becomes a space instead of vanishing | 2 | verified |
| C11 | `text-align: match-parent` unimplemented | 2 | 1 verified, 1 (root) read |
| C12 | Tabs are glyphs inside text, not control items with their own shape result | 24 | read |
| C13 | Manual hyphen: `hyphenate-character` missing, always `-`, soft hyphen lost at item edges | 12 | read |
| C14 | `hyphens: auto`: no dictionaries, no limits | 10 | read |
| C15 | Breaking inside a joined (Arabic) word reshapes the pieces | 4 | read |
| C16 | `word-break: auto-phrase` breaks as `normal` | 9 | read |
| C17 | No font for Devanagari/Tibetan/Khmer/Myanmar/Thai; no dictionary breaking | 7 | read; per-test split inferred |
| C18 | Justification: `text-justify` missing; opportunities counted ad hoc; trailing spaces | 17 | read |
| C19 | `text-indent`: keywords, out-of-flow static position, min-content, re-applied after block-in-inline | 8 | read |
| C20 | `text-wrap: balance` is a line-count binary search only | 9 | read |
| C21 | Textarea never shows a horizontal scrollbar | 4 | checked: also absent with plain overflowing text |
| C22 | break-anywhere is one flag per breaker, not per item result (`overflow-wrap-anywhere-inline-004`; also needs C4) | 1 | read |
| C23 | Open tag with a border left at a line end before OOF boxes (`line-breaking-018`; C7 took it 7407 → 1908 px) | 1 | read |
| C24 | `hanging-punctuation-last-001`: line-end full-width punctuation not narrowed (shaping lane) | 1 | inferred |
| C25 | `line-breaking-text-001`: imported test has one div, its ref two; the imported pair also fails in local Chrome (895 px) | 1 | checked |
| U | **Unexplained**: eol-spaces-bidi-001/002/003, white-space-wrap-after-nowrap-001, white-space-zero-fontsize-002, opclns-201, hyphens-vs-float-clearance-002, word-break-break-all-005 | 8 | — |
| | **Total** | **278** | 161 pass with all prototypes; 117 remain |

Members:

- **C1** full-width-leading-spaces-002/003/005, hanging-whitespace-001, trailing-ideographic-space-005..011 and 015..025 (those in scope), trailing-other-space-separators-break-spaces-001..008/010/011/012/014.
- **C2** break-spaces-* except the tab ones, trailing-ideographic-space-break-spaces-002/004/005/006/007, trailing-other-space-separators-break-spaces-015, overflow-wrap-anywhere-002, overflow-wrap-break-word-002/008, word-break-break-all-017/022.
- **C3** text-align-last-justify-block-in-inline, hanging-whitespace-002/003, pre-wrap-012/013/014/019, pre-wrap-align-{center-001/003, end-001/003, left-003, right-001}, textarea-pre-wrap-013/014, white-space-pre-wrap-justify-001.
- **C4** 26 line-break-anywhere-*, overflow-wrap-anywhere-009/010/inline-001, break-word-009/010, min-content-size-007/008, word-break-break-all-029/030/inline-008, word-break-min-content-003/004. The syntax occurs in 50 css-text files and 1 css-pseudo file of the testdata.
- **C5** eol-spaces-bidi-004, pre-wrap-align-{center,end,left,right,start}-002, trailing-space-and-text-alignment-rtl-003, white-space-pre-wrap-trailing-spaces-023.
- **C6** white-space-intrinsic-size-001/016/020. **C9** -017/018.
- **C7** hanging-whitespace-004, pre-wrap-007, textarea-pre-wrap-007, pre-wrap-float-001, white-space-intrinsic-size-003/005/006/013/014, white-space-pre-wrap-trailing-spaces-003/012/013.
- **C8** line-break-loose-015/016b/017a/017b/018. **C10** seg-break-transformation-018/019. **C11** text-align-match-parent-001, -root-rtl.
- **C12** all 11 of tab-size/, break-spaces-tab-001/002/005/006 (005/006 also need `<wbr>`: adding it alone took them 1200 → 800 px), pre-wrap-tab-001/002, pre-tab-001, tab-bidi-001, tab-position-with-text-align, tab-stop-threshold-002/004/006, text-indent-tab-positions-001.
- **C13** hyphenate-character-001/003/004/005 (005 also needs an Arabic font), hyphens-vertical-001..004, shy-styling-001, hyphens-out-of-flow-001, hyphens-overflow-001, hyphens-span-001.
- **C14** hyphenate-limit-chars-001, hyphens-auto-004/005/010, -auto-inline-010, -auto-last-word-001, hyphens-character, hyphens-punctuation-001, hyphens-vs-float-clearance-001, lang-tag-case-insensitive.
- **C15** line-break-shaping-001, overflow-wrap-shaping-001/002, hyphens-shaping-001.
- **C16** word-break-auto-phrase-001/003/004/005/008, -intrinsic-001, -overflow-001, -wbr-nobr-001/002 (001 and wbr-nobr-001 also need `<wbr>`).
- **C17** word-break-break-all-004/007, word-break-normal-bo/hi/km/my/th-000.
- **C18** text-justify-001/006/distribute-001/inter-character-001/inter-character-atomic-inline/none-001; text-justify-and-trailing-spaces-001..006; white-space-pre-wrap-justify-002/003/004; text-align-last-justify-br/-rtl.
- **C19** below-float/2/3, with-absolute-pos-child, abspos-hanging-001, each-line-hanging, length-002, min-max-content-001.
- **C20** text-wrap-balance-003/005/float-001/float-002/line-clamp-005/line-clamp-006/overflow-002/text-indent-001/word-spacing-001.
- **C21** trailing-space-and-text-alignment-002/004/rtl-002/rtl-004.

## 2. Cause detail

### C1 — PR #717
#717 merged onto `de13d8c9` with one trivial conflict in `pkg/text/harfbuzz_face.go` (both sides kept). Touches line_breaker.go (59 lines), inline_layout.go (47), inline_item.go, layout_tree_builder.go, flex_layout.go, grid_layout.go, ruby_inline_items.go, svg/svg_text.go, render.go, text/{character,harfbuzz_face,harfbuzz_shaper,measure,text_break_iterator}.go. Blink vocabulary it needs: `IsBreakableSpaceOrOtherSeparator`, `Character::IsOtherSpaceSeparator` (used line_breaker.cc:2445, 2472, 2476).

It breaks 9 passing tests; 8 of those fail in Chrome too, one (hyphens-auto-003) is a real gap (§7).

### C2 — break-spaces
louis14: the fit checks trim trailing spaces with `strings.TrimRightFunc` in `handleText` (line_breaker.go:1057, trim ~1160), `breakTextAtWord` (1375, ~1538), `breakTextAtSoftHyphen` (1601, ~1651), `breakTextAtCharacter` (1926, ~1992) whatever the white-space value.
Blink: with break-spaces, spaces are ordinary content; `HandleTrailingSpaces` takes neither hanging branch (line_breaker.cc:2472 `!style.ShouldBreakSpaces()`), and the iterator breaks after every space (SetCurrentStyleForce, line_breaker.cc:4547).
Work: do not trim when break-spaces. 11 changed lines. In the re-port the trims disappear altogether.

### C3 — WidthForAlignment
louis14: `computeTextAlignOffset` (inline_layout.go:3797) and the justify slack in `createLineBoxEx` (2364) use `line.Width`; `LineInfo.HangWidth` is already computed (`computeTrailingSpaceWidth`, line_breaker.go:2627) but unused here; `justifyActive` is off for a forced break even with text-align-last: justify; `countJustifyOpportunities` (3769) counts trailing spaces.
Blink: `LineInfo::WidthForAlignment` = width − `HangWidthForAlignment` (line_info.h:157-165); `UpdateTextAlign` (line_info.cc:275) and `ComputeTrailingSpaceWidth` (line_info.cc:291) set hang width and `end_offset_for_justify_`; `GetTextAlign(is_last_line)` (line_info.cc:109; core/style/computed_style.cc:1824) lets text-align-last decide; `ApplyTextAlign` (inline_layout_algorithm.cc:938).
Work: move `LineInfo` into new `line_info.go` with those five methods; callers use `WidthForAlignment`. RTL also shifts the line by the hang width.

### C4 — font shorthand
louis14: `expandFontProperty` (pkg/css/style.go:4504) uses `strings.Fields`, so `25px`, `/`, `1` are three tokens and the declaration breaks.
Blink: `ConsumeFont` (core/css/properties/shorthands/shorthands_custom.cc:3094) calls `ConsumeSlashIncludingWhitespace` (:3253).
Work: tokenise the slash with optional spaces. One place. The tests look like line-breaking failures but are not.

### C5 — trailing-space bidi level
louis14: `ReorderLineVisual` (bidi.go:903, called inline_layout.go:1032) reorders results at their own levels.
Blink: `SplitTrailingBidiPreservedSpace` (line_breaker.cc:2758) splits the spaces into a result flagged `has_only_bidi_trailing_spaces`; the logical line builder gives those the base level (logical_line_builder.cc:726).
Work: same split and flag. Residual: eol-spaces-bidi-001/002/003, where the spaces sit in spans at RTL runs (row U).

### C6 — zero-width float container
louis14: `FindFloatPositionLocal` (exclusion_space.go:270) returns early when `contentInlineSize <= 0`, so nothing is pushed down.
Blink: no such exit; a float that doesn't fit an opportunity goes to the next (core/layout/exclusions/exclusion_space.cc:628; core/layout/floats_utils.cc:40).
Work: drop the condition. One line, but every float in a zero-width box is affected.

### C7 — trailing spaces across items
louis14: a line ends as soon as the next item doesn't fit; there is no "trailing" state. `finishLine` (2502) and `removeTrailingCollapsibleSpace` (2454) tidy up after the fact. Min-content lines include the hanging width. Two comparisons "content doesn't fit beside the float" in `layoutInlineChildren` (~840s, ~918) use the full width.
Blink: overflow by spaces moves to `LineBreakState::kTrailing` (line_breaker.cc:1433-1462, 2533) and `HandleTrailingSpaces` (2426) consumes spaces from following items; in kMinContent their inline size is zero (2500-2511).
Work: the re-port (W5). The interim patch (`trail`, 26 lines) is **not** shippable: it breaks css-sizing/clone-intrinsic-size and slice-intrinsic-size (§7).

### C8 — loose
louis14: pkg/text/text_break_iterator.go:686-693 lists exactly these rules as "Not applied". Prototype (19 lines in `uax14LineBreaks`) turned all five green.
Source of the rules: Chromium's ICU `source/data/brkitr/rules/line_loose.txt:346`, `line_loose_cj.txt:58-59, 78-81` @ `d578f2e8b7bd5938e21cfb6bf15c079e0aa5b738` (as cited in louis14's own comment; I did not open the ICU files). The ideograph–hyphen rule (:338-339) is still unapplied.
Work: write the rules from the ICU files, not from my shortcut (`rune > 0x7F` stands in for East Asian Width A/F/W).

### C9 — gradient em stops
louis14: `parseStopPosition` (pkg/render/gradient.go:253). Work: resolve through the element's length conversion, as math stops already are (`resolveStopPositions`). Paint area.

### C10 — segment break next to ZWSP
louis14: `collectTextNode` (inline_item.go:740) reads `node.Text`, where the parser has already turned newlines into spaces, and has no ZWSP check.
Blink: `ShouldRemoveNewline` helper (inline_items_builder.cc:104-125) removes the newline if either neighbour is U+200B, looking across items.
Work: use `RawText` for collapsible text and apply the check. My version handles a ZWSP before the newline in an earlier item, or on either side in the same item; not a ZWSP starting the next item.

### C11 — match-parent
louis14: no occurrence in pkg/css. Work: resolve in the inheritance step beside `-internal-center` (cascade.go:3329): parent start/end → left/right by the parent's direction; on the root it computes to start.

### C12 — tabs
louis14: `measureTextWithTabs` (line_breaker.go:3246) handles tabs only when a whole item is measured; once text is split they measure as ordinary glyphs; render.go (~6540-6700) recomputes positions at paint. Differences found:
1. `tabStopPx <= 0 → fontSize*8` (3272); Blink advances by letter-spacing only (platform/fonts/font.cc:303-317).
2. No minimum of half a space (font.cc:334-338).
3. letter-/word-spacing not in the stop (platform/text/tab_size.h `GetPixelSize`).
4. Uses the item's font; Blink uses the block's, `FontForTab` (inline_node.cc:2394; line_breaker.cc:2964).
5. Position ignores text-indent and float offset; Blink uses `position_ + ComputeFloatOffset()` (line_breaker.cc:674, 2966-2971).
6. `GetTabSize` (pkg/css/style.go:12177) accepts negative and percentage values.
Blink: a tab is a `kControl` item; `HandleControlItem` (line_breaker.cc:2944) builds `ShapeResult::CreateForTabulationCharacters` (platform/fonts/shaping/shape_result.cc:1897) and calls `HandleText`. inline_node.cc:2135-2150 does the shaping pass.
Work: tab control items, `Font.TabWidth`, `ShapeResult.CreateForTabulationCharacters`; paint uses the stored result and render.go's recomputation goes.

### C13 — manual hyphen
louis14: literal `"-"` at line_breaker.go:1460 and 1742, inline_layout.go:2993, inline_layout_ruby.go:454. `startsAfterBreakOpportunity` (725) returns false after U+00AD, so a soft hyphen at an item end is not a break. `hyphenate-character` is not a property.
Blink: `ComputedStyle::HyphenString` (core/style/computed_style.cc:1806): the property, else U+2010 if the primary font has it, else U+002D. `InlineItemResult::hyphen` holds its own shape result; `AddHyphen`/`RemoveHyphen`/`RestoreLastHyphen`/`FinalizeHyphen` (line_breaker.cc:732-808).
Work: property + `HyphenString`; hyphen on the item result, styled by that item.

### C14 — hyphens: auto
louis14: `findAutoHyphenPoints` (line_breaker.go:1847) guesses by suffix and double consonants. See §5.
Blink: platform/text/hyphenation.cc:12-53 (limits), core/style/computed_style.cc ~1780-1803 (`GetHyphenationWithLimits`).

### C15 — joined scripts
louis14 measures and paints substrings, so letters at the cut lose their joined forms. Blink keeps the word's `ShapeResult` and slices it (`ShapingLineBreaker`, platform/fonts/shaping/shaping_line_breaker.cc; `BreakText`, line_breaker.cc:1603). Needs a sub-range view of `text.ShapeResult`; overlaps the shaping survey. One owner should take it.

### C16 — auto-phrase. See §4.

### C17 — fonts and dictionaries
`fonts/` holds Latin, Noto Serif, CJK and Ahem families only, so these scripts render as missing-glyph boxes with different widths. bo and hi probably need fonts only; th, km and my also need dictionary breaking (§5). `uax14LineBreaks` says it finds no break inside class SA runs.

### C18 — justification
louis14: `countJustifyOpportunities` (inline_layout.go:3769); no `text-justify`.
Blink: `ApplyJustification` (justification_utils.cc:314) → `ApplyJustificationInternal` (237) → `SetupJustificationOpportunity` (80, per item 37) and `JustifyResults` (115); `JustificationContext::CheckOpportunity` (platform/text/justification_opportunity.cc:39) decides by `TextJustify` and character; the line is cut at `EndOffsetForJustify` (line_info.h:221).
Work: new `justification_utils.go`, `pkg/text/justification_opportunity.go`, the property.

### C19 — text-indent
louis14: `ResolveTextIndent` (style.go:7421) knows only a length; applied in `layoutInlineChildren` (527-535, 730-734, 904-914, 1077-1078); min_max_sizing.go:584 adds it to the overall minimum.
Blink: `ShouldApplyTextIndent` (line_breaker.cc:45-57: each-line, hanging); `PrepareNextLine` (810) sets `LineInfo::TextIndent` and starts `position_` there, so min-content sees it on the first line only; `PlaceOutOfFlowObjects` (inline_layout_algorithm.cc:760): block-level static position ignores the indent, inline-level includes it.

### C20 — balance
louis14: `countLinesForWidth` (inline_layout.go:23) and a binary search (446-470); no floats, line-clamp, overflow or indent handling.
Blink: `ParagraphLineBreaker::AttemptParagraphBalancing` (paragraph_line_breaker.cc:145; entry inline_layout_algorithm.cc:178) bisects by last break token; `ScoreLineBreaker::BalanceBreakPoints` (score_line_breaker.cc:168) → `Optimize` (174) otherwise, chosen at inline_layout_algorithm.cc:70-93.

## 3. Structural comparison with Blink's LineBreaker

| Concern | Blink | louis14 |
|---|---|---|
| Control flow | `state_`: kContinue / kTrailing / kOverflow / kDone (line_breaker.h:162-174), one loop in `BreakLine` (line_breaker.cc:1009) | none; handlers return bools |
| Trailing space | `trailing_whitespace_` (line_breaker.h:109-114, 346) + `HandleTrailingSpaces` | strings trimmed in four places, repaired in `finishLine` |
| Break facts | stored on the result: `may_break_inside`, `can_break_after`, `has_only_pre_wrap_trailing_spaces` (inline_item_result.h:161-171), `has_only_bidi_trailing_spaces`, `break_anywhere_if_overflow`, `hyphen` | recomputed: `startsAfterBreakOpportunity` (725), `resultCanBreakAfter` (1358) |
| Overflow | `HandleOverflow` (4069) → `RewindOverflow` (4324) / `RetryAfterOverflow` (4297) with `override_break_anywhere_`, `disable_phrase_` | `rewindToBreakOpportunity`, `endLineBeforeItem`, `rewindUnbreakableTail`, `retractTrailingOpenPunct`, `gluedRunStartsLine`; no retry |
| Text | one path: `HandleText` (1322) → `BreakText` (1603) | four: AtWord, AtSoftHyphen, AtCharacter, tryAutoHyphenation |
| Width | slices of one `ShapeResult` | substrings measured again |
| Tab, `<wbr>` | control items (2944; inline_items_builder.cc:610-618, 1228) | tab in text; `<wbr>` makes no item |
| Line start/indent | `PrepareNextLine` (810) | caller (`layoutInlineChildren`) |
| Alignment facts | on `LineInfo` | computed in inline_layout.go |

**Should a structural re-port come first?** Not strictly first. Evidence: small patches on the present structure fixed 161 tests. But C12, C13, C16 (retry), C18 (trailing-space half), C19, C20 and C22 (80 tests) each need state louis14 has nowhere to put; done separately, they would each add another special case to the same functions.

Recommended order: land #717 and the independent small fixes, then one owner does the re-port (W5) alone in line_breaker.go/inline_layout.go, then the dependent lanes.

- W5 by itself fixes C7 (12) and C22-C23 (2), and replaces the interim C2/C5 patches. It *may* fix eol-spaces-bidi-001..003 and wrap-after-nowrap-001. It unlocks the others.
- **#717 conflict:** real. It changes 59 lines of line_breaker.go in the very functions W5 replaces. Land it before W5; the reverse order means redoing it.
- Ship W5 in slices that each keep the gate green: (a) result flags + `line_info.go`; (b) states + `HandleTrailingSpaces`; (c) `HandleOverflow`/`Rewind`/`Retry`; (d) one text path; (e) `<wbr>` and tab control items. Slice (d), slicing shape results, is the riskiest and is the join with the shaping lane.

## 4. The LOU-1309 regressions and auto-phrase

| Test | Cause |
|---|---|
| auto-phrase-001/003/004/005 | `LineBreakPhrase` "breaks as normal" by its own comment (text_break_iterator.go:28-31). 001 also needs `<wbr>` |
| auto-phrase-008 | same; also no retry with normal breaks when a phrase overflows (`disable_phrase_`, line_breaker.cc:4241-4246) |
| pre-wrap-trailing-spaces-013 | C7, **verified** |
| word-break-break-all-005 | **not established**. Tibetan boxes; the test sets its width by script to text width − 5 px; louis14 broke one syllable earlier than the reference |
| text-spacing-trim-end-span-001 | **inferred**: 8 full-width glyphs in 7.5em fit only if the closing `）` is narrowed at the line end. Blink reshapes the end with `han_kerning_end` (shaping_line_breaker.cc:342-351). louis14 has no narrowing; before LOU-1309 the `）` presumably stayed by overflowing. Shaping lane |

**Auto-phrase in Blink:** `LineBreakType::kPhrase` turns into a locale keyword, `@lw=phrase` (platform/text/text_break_iterator.h:274-288; platform/text/layout_locale.cc:368-429); SetCurrentStyleForce sets it (line_breaker.cc:4585-4592). The segmentation is ICU's, not Blink's. From memory, not checked in the pulled sources: ICU does it with a BudouX-style machine-learned Japanese model. A Go port needs that model's data (or BudouX's own ja model, which may give different phrases) plus a small scorer. Feasible, M.

## 5. Dictionaries

- **Thai/Khmer/Myanmar:** Blink relies on ICU's dictionary or LSTM engines. louis14 has neither the engine nor the data (nor fonts). Port ICU's dictionary engine with data converted at build time: L, for 3 tests, of which km and my are `skip-chrome-fails` in `final_scope.json`, leaving Thai. **Not worth doing in this campaign for one test.**
- **hyphens: auto:** Blink uses minikin (`platform/text/hyphenation/hyphenation_minikin.cc`, `hyphenator_aosp.cc`) with `.hyb` dictionaries delivered separately from the source; on the Mac, the system hyphenator (`platform/text/apple/hyphenation_apple.cc`). louis14 lacks the matcher, the patterns and the limits. A Liang-pattern matcher in Go is S-M; the pattern files are third-party data with per-language licences, so **which to vendor is Ian's decision**. All 10 tests are `skip-chrome-fails` in `final_scope.json`, so this is also low priority.

## 6. Work items

Size: S < 1 day-equivalent of small diff, M = one subsystem, L = several slices. "O" = Opus-class judgement, "Sn" = Sonnet, mechanical. New files are named after Blink's.

| # | Work item | Tests | louis14 files | Size | Who | Needs | Risk sections |
|---|---|---|---|---|---|---|---|
| W1 | Font shorthand slash (C4) | 38 | css/style.go | S | Sn | – | css-fonts, css-pseudo |
| W2 | Land PR #717 (C1), after deciding on hyphens-auto-003 (§7) | 34 | see C1 | S | O | – | css-text, css-flexbox, css-grid, css-ruby |
| W3a | Loose rules (C8) | 5 | text/text_break_iterator.go | S | Sn | W2 (same file) | css-text line-break |
| W3b | Zero-width float container (C6) | 3 | layout/exclusion_space.go | S | O | – | CSS2 floats, css-shapes, css-multicol |
| W3c | match-parent (C11) | 2 | css/cascade.go | S | Sn | – | css-text, css-tables |
| W3d | Gradient lengths (C9) | 2 | render/gradient.go | S | Sn | – | css-images, css-backgrounds |
| W3e | Segment break at ZWSP (C10) | 2 | layout/inline_item.go | S | Sn | W2 | css-text, css-ruby |
| W3f | Textarea scrollbar (C21) | 4 | form-control/overflow code, not located | S-M | O | – | css-overflow, css-ui |
| W3g | Re-import line-breaking-text-001 (C25) | 1 | testdata | S | Sn | – | – |
| W4 | `line_info.go`, WidthForAlignment (C3); break-spaces fit (C2); trailing bidi split (C5) | 64 | new line_info.go; line_breaker.go, inline_layout.go, bidi.go | M | O | W2 | css-text, css-writing-modes, css-ruby |
| W5 | LineBreaker re-port (C7, C22, C23, perhaps 4 of U) | 14 | line_breaker.go, line_breaker_ruby.go, inline_layout.go, inline_item.go, min_max_sizing.go; new inline_item_result.go | L | O | W4 | everything with inline text: CSS2, css-text, css-inline, css-ruby, css-flexbox, css-sizing, css-multicol |
| W6 | Tabs (C12) | 24 | inline_item.go, line_breaker.go, css/style.go, render/render.go, text/shape_result.go | M | O | W5 | css-text, css-text-decor |
| W7 | Hyphen string and item hyphen (C13) | 12 | css (new property), line_breaker.go, inline_layout.go, inline_layout_ruby.go | M | O | W5 | css-text hyphens, css-ruby |
| W8 | justification_utils (C18) | 17 | new justification_utils.go, text/justification_opportunity.go; css; inline_layout.go | M | O | W4, W5 | css-text, css-ruby |
| W9 | text-indent (C19) | 8 | css/style.go, line_breaker.go, inline_layout.go, min_max_sizing.go | M | O | W5 | CSS2 text-indent and abspos, css-position |
| W10 | paragraph_line_breaker.go, score_line_breaker.go (C20) | 9 | new files; inline_layout.go | M | O | W5, W9 for text-indent-001 | css-text balance, css-overflow line-clamp |
| W11 | Auto-phrase (C16) | 9 | text/ new phrase file + data, text_break_iterator.go; retry in line_breaker.go | M | O | W5 | css-text word-break |
| W12 | Shape-result slicing (C15, C24) | 5 | text/shape_result.go, line_breaker.go, render.go | L | O | W5; shaping lane | all text |
| W13 | Fonts for hi/bo/th/km/my (C17) | up to 4 | fonts/ (gitignored) | S | Ian's decision | – | any test now showing boxes |
| W14 | hyphens: auto (C14) | 10 | new text/hyphenation*.go + data | M | O | W7; Ian's data decision | css-text hyphens |

Row U (4 not covered by W5) and km/my/th dictionaries have no work item. C17 has 7 tests; 3 need dictionaries.

### Parallelism: files touched

`X` = edits the file.

| | css/style.go | css/cascade.go | line_breaker | inline_layout | inline_item | min_max | bidi | excl_space | text_break_it | shape_result | render.go | gradient |
|---|---|---|---|---|---|---|---|---|---|---|---|---|
| W1 | X | | | | | | | | | | | |
| W2 | | | X | X | X | | | | X | | X | |
| W3a | | | | | | | | | X | | | |
| W3b | | | | | | | | X | | | | |
| W3c | | X | | | | | | | | | | |
| W3d | | | | | | | | | | | | X |
| W3e | | | | | X | | | | | | | |
| W4 | | | X | X | | | X | | | | | |
| W5 | | | X | X | X | X | | | | | | |
| W6 | X | | X | | X | | | | | X | X | |
| W7 | X | | X | X | | | | | | | | |
| W8 | X | | | X | | | | | | | | |
| W9 | X | | X | X | | X | | | | | | |
| W10 | | | | X | | | | | | | | |
| W11 | | | X | | | | | | X | | | |
| W12 | | | X | | | | | | | X | X | |
| W14 | X | | X | | | | | | | | | |

- **Wave 1, parallel:** W1, W2, W3b, W3c, W3d, W3f, W3g, W13.
- **Wave 2, after W2, parallel:** W3a, W3e, W4.
- **Wave 3, alone:** W5. Nothing else may edit line_breaker.go, inline_layout.go, inline_item.go or min_max_sizing.go.
- **Wave 4:** W6, W7, W9, W11 and W12 all edit line_breaker.go: one after another. W8 and W10 mostly live in new files with a small hook in inline_layout.go, so each can run beside W6 or W11, but not beside each other or W7/W9 without a rebase.
- W1, W6, W7, W8, W9 all edit css/style.go, in different places: textual conflicts only.
- The shaping lane also wants shape_result.go, render.go and line_breaker.go: schedule it against W5, W6 and W12.

## 7. Wider check of the prototypes

Eleven sections, 4,527 tests: css-text, css-flexbox, css-sizing, css-inline, css-ruby, css-writing-modes, css-text-decor, css-pseudo, css-images, css-overflow, css-multicol. **Not run: CSS2, css-grid, css-tables, css-position, css-fonts, css-backgrounds, css-shapes**, so W3b (floats) and W2 (grid) are not covered. I ran the regressed tests in the local Chrome with the imported files (headless, 800×600).

| Tree | Pass | Fixed | Broken |
|---|---|---|---|
| master de13d8c9 | 3728 | – | – |
| + #717 | 3754 | 35 | 9 |
| + all prototypes | 3886 | 167 | 9 |

**Broken by #717:** hanging-punctuation-first-002, segment-break-transformation-punctuation-003, text-transform-fullwidth-008, full-width-leading-spaces-004, trailing-ogham-001/002/003, text-decoration-skip-spaces-001, hyphens-auto-003. The first eight also fail in local Chrome, so #717 is matching Blink there; the gate will still list them and the PR must explain them. A later prototype step makes text-transform-fullwidth-008 and full-width-leading-spaces-004 pass again.

**hyphens-auto-003 is a real gap.** Text `XX `, six U+3000, ` XX` in a 4ch box. Chrome draws the right picture (100×100 green, no red; its 302 px difference is at the edges). With #717 louis14 shows 5,000 red pixels: the U+3000 run takes a line of its own (inferred) instead of hanging after `XX `. No prototype fixes it. Blink hangs the run in `HandleTrailingSpaces` (line_breaker.cc:2472-2477), so it belongs to W5, unless #717 is made to handle it first.

**Broken by `trail` (C7):** css-sizing/clone-intrinsic-size and slice-intrinsic-size. Both match their refs exactly in local Chrome, so this is a real regression of my patch. Cause not looked into.

The other prototypes (C2-C6, C8-C11) broke nothing in these sections.

## 8. Main citations (all @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)

| Topic | Location |
|---|---|
| ShouldApplyTextIndent | line_breaker.cc:45 |
| ComputeFloatOffset | line_breaker.cc:674 |
| AddHyphen … FinalizeHyphen | line_breaker.cc:732-808 |
| PrepareNextLine | line_breaker.cc:810 |
| BreakLine | line_breaker.cc:1009 |
| HandleText / BreakText | line_breaker.cc:1322 / 1603 |
| HandleTrailingSpaces | line_breaker.cc:2426 |
| SplitTrailingBidiPreservedSpace | line_breaker.cc:2758 |
| HandleControlItem (tab, ZWSP) | line_breaker.cc:2944 |
| HandleOpenTag / HandleCloseTag | line_breaker.cc:3947 / 4000 |
| HandleOverflow; phrase and break-anywhere retry | line_breaker.cc:4069; 4241-4254 |
| RetryAfterOverflow / RewindOverflow / Rewind | line_breaker.cc:4297 / 4324 / 4422 |
| SetCurrentStyleForce | line_breaker.cc:4547 |
| WhitespaceState / LineBreakState | line_breaker.h:109-114 / 162-174 |
| WidthForAlignment, HangWidth, EndOffsetForJustify | line_info.h:157-165, 221 |
| GetTextAlign, UpdateTextAlign, ComputeTrailingSpaceWidth | line_info.cc:109, 275, 291 |
| Break flags on the result | inline_item_result.h:161-171 |
| Balance/score choice; ApplyTextAlign; PlaceOutOfFlowObjects | inline_layout_algorithm.cc:70-93, 178; 938; 760 |
| Trailing-space level reset | logical_line_builder.cc:726 |
| ApplyJustification | justification_utils.cc:314 (237, 115, 80, 37) |
| CheckOpportunity | platform/text/justification_opportunity.cc:39 |
| AttemptParagraphBalancing; BalanceBreakPoints, Optimize | paragraph_line_breaker.cc:145; score_line_breaker.cc:168, 174 |
| Newline removal; `<wbr>`; AppendBreakOpportunity | inline_items_builder.cc:104-125; 610-618; 1228 |
| FontForTab; TabWidth; tab shape result | inline_node.cc:2394; platform/fonts/font.cc:303-364; platform/fonts/shaping/shape_result.cc:1897 |
| HyphenString; GetTextAlign(is_last_line) | core/style/computed_style.cc:1806; 1824 |
| ConsumeFont; slash with whitespace | core/css/properties/shorthands/shorthands_custom.cc:3094; 3253 |
| Phrase keyword | platform/text/text_break_iterator.h:274-288; platform/text/layout_locale.cc:368-429 |
| Line-end narrowing | platform/fonts/shaping/shaping_line_breaker.cc:342-351 |
