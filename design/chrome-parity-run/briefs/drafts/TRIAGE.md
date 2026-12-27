# Triage: the failing tests outside css-text
Written 2026-12-24. Master `51e28a52`; all 22 tests in scope are in its fail lists (`/home/ubuntu/louis14/scratch/baseline-51e28a52/`). My runs were made in the scratch tree at `d34ec4bb`, two merges earlier (#774, #775).
Pin = `a9f50e522efa9005e6ec765a9a785c74f5c2c86b`; 159 = `feb46ee808abee961e9321277b70b55697d3f8ad`. Citations are "pin / 159". Paths are below `third_party/blink/renderer/core/` unless they start with `core/` or `platform/`.
"Proven" = a throwaway change made the test pass. The patches are in `/home/ubuntu/lane-scratch/plan-2026-12-22/triage/`. They are evidence, not code to merge.

## Summary
13 of the 22 tests have a proven cause; for the other 9 the cause is read from the page, the script error or the code.

| Order | Group (one PR each) | Tests | Can it go now? | Size | Model |
|---|---|---|---|---|---|
| 1 | P8 ellipsis bidi, LOU-1321 (`P8.md`) | text-overflow-string-006, -007 | **Yes.** LOU-1436 borrows one other line of the same file | S | Sonnet |
| 2 | C20 PR 1 compat mode + percentage heights, LOU-850/825 (`C20.md`) | none alone; half of intrinsic-percent-replaced-006 | **Yes**, with two small overlaps, see below | M | Opus |
| 3 | P9 PR 1 font box, highlight, caret, LOU-963/960 (`P9.md`) | vertical-align-length-001 | After LOU-1436, or with a loan of two hunks in `inline_layout.go` | M | Opus |
| 4 | P9 PR 2 textarea caret, new ticket (`P9.md`) | caret-shape-block-002 | After P9 PR 1 | S | Sonnet |
| 5 | C20 PR 2 line-height quirk, new ticket (`C20.md`) | intrinsic-percent-replaced-006 | After LOU-1436 and C20 PR 1 | S | Opus |
| 6 | iframe size attributes, new ticket | dynamic-available-size-iframe | After LOU-449 PR 3 (`css/cascade.go`) | S | Sonnet |
| 7 | C16 table-column, LOU-1212 | contain-paint-cell-001 | After LOU-449 PR 3; `css/style.go` is reserved for LOU-692 | S-M | Opus |
| 8 | P13 color scheme into SVG images, LOU-710 | the two prefers-color-scheme tests | After LOU-449 PR 3 and LOU-616 | M | Opus |
| 9 | S3, S4 (other drafts) | first-line-bidi-001, -002; ruby-dynamic-removal-003 | No | with S3, S4 | - |
| 10 | C19 form controls | empty-span-size-001, selection-input-011, range-percent-intrinsic-size-1 | No: LOU-616 holds `intrinsic_sizing.go` | L, 3 PRs | Opus |
| 11 | C22 frame scripting, LOU-1192/1193 | background-image-shared-stylesheet, vh-update-and-transition-in-subframe | After LOU-616 | M-L | Opus |
| 12 | P12 foreignObject, LOU-629 | view-box-mutation-003, backdrop-filter-svg-foreignObject | No running lane blocks the svg files, but LOU-616 borrows two of them | L | Opus |
| 13 | C23 hover and actions, LOU-1319 | remove-hovered-element | After C21 (`css/matcher.go`) | L | Opus |
| 14 | C21, then P14 top layer, LOU-709 | replaced-object-backdrop | After C21 | M | Opus |
| 15 | C24 snap for `::column`, LOU-880 | column-style-change-triggers-relayout | Last | L for one test | Opus |

**Only P8 turns a failing test green now.** C20 PR 1 can start now but fixes nothing by itself. The two overlaps of C20 PR 1: `useParentPercentageResolutionBlockSizeForChildren` is in `layout/grid_layout_utils.go` (LOU-1434; ask for a loan, or use the way round in the brief), and `html/dom.go` gets one field while LOU-616 also adds one there.

## Proven causes

### css-ui/text-overflow-string-006, -007 (P8)
- **Cause.** The ellipsis string is measured and painted as one run in line direction. A string with characters of both directions must be split into bidi runs in visual order.
- **Evidence.** `p8-ellipsis-bidi.patch`: both pass; 35 other text-overflow tests of css-ui unchanged; pkg/layout unit tests pass. css-overflow not run.
- **Blink.** core/layout/inline/line_truncator.cc `LineTruncator::SetupEllipsis` :63 / :109, `PlaceEllipsisNextTo` :98 / :144; platform/text/bidi_paragraph.cc `BidiParagraph::GetVisualRuns` :130 / :131.
- **Files.** `layout/line_truncator.go`. **Blocked by** nothing; T14 and S2 in the plan are not real. **Size** S. **Risk** low.

### css-sizing/intrinsic-percent-replaced-006 (C20)
- **Cause.** The page is in quirks mode. Two quirks are missing: percentage heights resolve against an auto-height ancestor chain, and a line with no text of its own does not take the block's line height. With only the first, 400 pixels differ.
- **Evidence.** `c20-quirks.patch`: 0 pixels. 18 quirks-mode tests: no new failure, this one fixed; 31 more with quirks references or frames: no change. Unit tests of html, layout, js, render, resource, css pass. PR 1 without the line hunk: no change in the 49.
- **Blink.** layout/length_utils.cc `AdjustChildPercentageSize` :1794 / :1800; layout/block_node.cc `UseParentPercentageResolutionBlockSizeForChildren` :1253 / :1280; layout/inline/inline_box_state.cc `OnBeginPlaceItems` :320, :350 / :307, :339; html/parser/html_construction_site.cc `SetCompatibilityModeFromDoctype` :666 / :547.
- **Files.** PR 1 `html/{tokenizer,parser,dom}.go`, `layout/{block_layout,length_utils}.go`, one function in `grid_layout_utils.go`. PR 2 `layout/{inline_box_state,inline_layout}.go`. **Blocked by** PR 2: LOU-1436. C10 and C19 are not real. **Size** M. **Risk** every page without a doctype; css2 files are in standards mode by my scan.

### css-inline/vertical-align-length-001 (P9)
- **Cause.** The background of an inline box is as high as the line instead of the font when `line-height` is larger and `vertical-align` is not set. The test was written for louis14: there is no Chrome result for it.
- **Evidence.** `p9-full.patch`. 213 highlight and first-line tests: one new failure, css-pseudo/first-letter-001, which Chrome fails as well. 218 background tests: no change. The inline box change alone breaks 16 tests; the render change alone breaks 10. It cannot be cut there.
- **Blink.** layout/inline/inline_box_state.cc `InlineBoxState::ComputeTextMetrics` :109 / :109; paint/highlight_painter.cc `HighlightPainter::ComputeBackgroundRect` :829 / :850; layout/inline/caret_rect.cc `ComputeNextCharacterLogicalRect` :89 / :89.
- **Files.** `layout/inline_layout.go`, `render/{render,frame_caret,selection_paint}.go`. **Blocked by** LOU-1436. S3 is not real. **Size** M. **Risk** medium: it touches every inline background; four unit tests assert the old rule.

### css-ui/caret-shape-block-002 (P9 PR 2)
- **Cause.** Focus on a `<textarea>` sets no selection, so there is no caret. After that the caret is too high (LOU-960).
- **Evidence.** `p9-plus-caret-textarea.patch` passes; 39 focus and textarea tests: no new failure. `caret-textarea.patch` alone leaves 91 pixels.
- **Blink.** html/forms/html_text_area_element.cc `HTMLTextAreaElement::UpdateSelectionOnFocus` :399 / :402; html/forms/text_control_element.cc `TextControlElement::RestoreCachedSelection` :870 / :923.
- **Files.** `html/{editing,text_control_element}.go`, `render/frame_caret.go`. **Blocked by** P9 PR 1. **Size** S. **Risk** low.

### css-sizing/dynamic-available-size-iframe (new ticket)
- **Cause.** The `width` and `height` attributes of `<iframe>` do not become style, and the IDL attributes are not reflected.
- **Evidence.** `iframe-size-attrs.patch`: 14 iframe tests, no new failure, this one fixed.
- **Blink.** html/html_iframe_element.cc `HTMLIFrameElement::IsPresentationAttribute` :137 / :173, `CollectStyleForPresentationAttribute` :146 / :182. It also maps `align` and `frameborder`.
- **Files.** `css/cascade.go` `applyPresentationalAttributes`, `js/dom.go` (attribute setters, `interfaceMember`). **Blocked by** LOU-449 PR 3; in `js/dom.go` LOU-616 borrows only the img parts. **Size** S. **Risk** low.

### css-contain/contain-paint-cell-001 (C16)
- **Cause.** `display: table-column` and `table-column-group` work only for `<col>` and `<colgroup>`. On another element they are not known.
- **Evidence.** `c16-table-column.patch`: 34 tests with columns, no new failure, this one fixed. A first version broke 5 `<col>` tests: a missing-parent table must not be built below a column group. css2 was not run and has table tests: put it in the gate.
- **Blink.** layout/layout_object.cc `LayoutObject::CreateObject` :342 / :414 (columns :404-406 / :476-478); layout/table/layout_table_column_visitor.h `VisitLayoutTableColumn` :34 / :34.
- **Files.** `css/{style,cascade}.go`, `layout/layout_tree_builder.go` (`isProperTableChild`, `isTablePartDisplay`, `generateMissingTableParents`), `layout/table_layout.go` (`collectRowsAndCaptions`). **Blocked by** LOU-449 PR 3 and the reservation of `style.go`. C7 and T14 are not real. **Size** S-M. **Risk** medium: `<col>` now takes its display from the UA sheet.

### mediaqueries/prefers-color-scheme-svg-image, -normal-with-meta-dark (P13)
- **Cause.** An SVG image is always styled with the light scheme. The scheme of the element that uses it must reach the media values of the image's document, and be part of the image's cache key.
- **Evidence.** `p13-svg-image-color-scheme.patch`: both pass, with 6 prefers-color-scheme and 4 css-color tests. `<meta name=color-scheme>` is ignored by louis14; the second test passes without it, so do not claim support.
- **Blink.** css/style_engine.cc `StyleEngine::ResolveColorSchemeForEmbedding` :4643 / :4802; svg/graphics/svg_image.cc `SVGImage::SetPreferredColorScheme` :306 / :333; its call in svg_image_for_container.cc :103 / :138.
- **Files.** `css/{media_values,cascade,stylesheet,scoped_style_resolver,style}.go`, `render/{svg_image,render,svg_image_element_painter,nine_piece_image_painter}.go`. The prototype changed only 7 of them: `stylesheet.go` and `scoped_style_resolver.go` matter if every caller of `RuleMediaApplies` is to agree. **Blocked by** LOU-449 PR 3 (`cascade.go`), LOU-616 (image calls in `render`). **Size** M. **Risk** low to medium: the media values are read in several places.

### selectors/first-line-bidi-001, -002 (S3)
- **Cause.** The Arabic glyphs are missing. The order is right.
- **Evidence.** `arabic-row.patch` (one row in the fallback table): both pass. The row alone makes 13 tests fail, 11 of which Chrome passes: font-variant-ligatures-11.optional, ruby-bidi-004, text-transform-shaping-001 to -003, boundary-shaping-010 and five caret-shape-block-001-rtl ones. Chrome also fails hyphens-i18n-auto-005 and letter-spacing-cursive-002.
- **Blink.** None needed for the cause; it is a table of louis14. The reason the row is withheld is glyph painting (LOU-1292) and spacing (LOU-1293).
- **Files.** `text/font_fallback_iterator.go`, after S3 and S4. **Blocked by** S3, S4. **Size** one line then. **Risk** as listed.
- `S3.md` does not list these two tests and `S4.md` says not to add the row. **Someone must own the row**: add it to the last PR of S3 or S4.

### css-ruby/ruby-dynamic-removal-003 (S4)
- **Cause.** Letter spacing is left out after the last character of every item; `x` and `y` in two items lose the space between them.
- **Evidence.** `letter-spacing-trailing.patch` (`rc-1` to `rc`): passes, but 6 others fail. Chrome passes 3 of these (selection-intercharacter-011, -012, letter-spacing-ligatures-005) and fails letter-spacing-200, -bidi-002, -end-of-line-001.
- **Blink.** See `S4.md`; I did not open those lines.
- **Files.** those of S4; `layout/line_breaker.go` is held by LOU-1436. `S4.md` lists the test. **Size** with S4.

### selectors/remove-hovered-element (C23)
- **Cause.** The click never arrives. `resources/testdriver-vendor.js` is empty, so `test_driver.click` throws in `action_sequence`.
- **Evidence.** `c23-click.patch` (a native click and a small `action_sequence`): passes. **This shows the cause, not a fix**: it passes because `:hover` never matches in louis14 (`css/matcher.go`). A click without hover would be a false pass of what the test is for.
- **Blink.** dom/document.cc `Document::UpdateHoverActiveState` :8880 / :9081, `HoveredElementDetached` :5785 / :5940; input/event_handler.cc `EventHandler::HitTestResultAtLocation` :399 / :397.
- **Files.** `css/matcher.go`, `js/event_target.go`, `js/dom.go`, the vendor script, new hit testing (there is none in `pkg/`), and an `Event` constructor for scripts. **Blocked by** C21. **Size** L. **Risk** 4 tests use `:hover`.

## Causes that are not proven

| Test | What I saw | What I think is missing | Blink (pin / 159) | Files, blocker |
|---|---|---|---|---|
| css-inline/empty-span-size-001 | 1594 px differ | `<input type=button value="">` is about 174px wide, as a text field; a button is as wide as its text | html/forms/base_button_input_type.cc `BaseButtonInputType::CreateShadowSubtree` :56 / :56 | C19: `layout/intrinsic_sizing.go` (LOU-616), `layout_tree_builder.go` |
| css-pseudo/selection-input-011 | 5565 px | `<input>` paints no value: no inner editor | html/forms/text_field_input_type.cc `TextFieldInputType::CreateShadowSubtree` :464 / :471 | C19: as above, `html/text_control_element.go`, `js/dom.go` |
| css-sizing/range-percent-intrinsic-size-1 | 11969 px | range inputs: 129px track, and a percentage width counts as 0 in the min-content size | layout/layout_box.cc `SliderIntrinsicInlineSize` :302 / :307; layout/block_node.cc `ContentMinimumInlineSize` :269 / :271 | C19: `intrinsic_sizing.go` (LOU-616), `min_max_sizing.go` (LOU-1436, LOU-1434) |
| css-backgrounds/background-image-shared-stylesheet | all 480000 px; `URL is not defined` | `URL` (LOU-616 adds it), then scripts across frames | frame/local_dom_window.cc `LocalDOMWindow::DispatchPostMessage` :1347 / :1348 | C22: `js/{child_frame,engine,event_loop}.go`, `layout/engine.go` |
| css-values/vh-update-and-transition-in-subframe | 8800 px; `parent is not defined` | `parent`, `postMessage`, one event loop for all frames | the same | C22 |
| css-position/replaced-object-backdrop | `showPopover` is missing | the popover API, then top layer and `::backdrop` | dom/document.cc `Document::AddToTopLayer` :8549 / :8749 | C21, then P14: `layout_tree_builder.go`, `render/paint_layer.go` |
| css-overflow/column-style-change-triggers-relayout | 4900 px | `scrollLeft = 51` must snap to 100 at a `::column` that a class change made a snap area | page/scrolling/snap_coordinator.cc `SnapCoordinator::UpdateSnapContainerData` :74 / :81; dom/column_pseudo_element.cc `ColumnPseudoElement::AttachLayoutTree` :120 / :121 | C24: new snap coordinator, `css/style.go`, `js/dom.go` |
| css-transforms/transform-box/view-box-mutation-003 | all 40000 px | the content of `foreignObject` is not laid out; then a new `width` of the svg must change `transform-box: view-box` | layout/svg/layout_svg_foreign_object.cc `LayoutSVGForeignObject::UpdateSVGLayout` :96 / :97 | P12 |
| filter-effects/backdrop-filter-svg-foreignObject | 10000 px | an empty `foreignObject`, 100x100 by CSS, with `backdrop-filter`: it needs a box and a layer | the same file, `LayerTypeRequired` :83 / :84 | P12: `layout_tree_builder.go`, svg container files, `render/paint_layer.go` |

A second fault may sit behind each of these. For the two C22 tests only the first script error is known.

## Where the plan is wrong
1. **P8**: T14 and S2 are not needed. S2, S3 and S4 list `line_truncator.go`, so P8 should go before them.
2. **C20**: C10 and C19 are not needed. The plan has one quirk; the test needs two, and the second is in `inline_layout.go`. `constraint_space.go` is not needed; the tokenizer is (the doctype's public and system ids).
3. **C16**: C7 and T14 are not needed, nor `contain.go` and `inline_item.go`.
4. **P9**: S3 is not needed. `inline_layout_ruby.go` was not needed by the prototype. LOU-888 is a different subject (`background-attachment`).
5. **caret-shape-block-002** is not a test of C19: no inner editor is needed. It goes with P9.
6. **dynamic-available-size-iframe** is not a C19 test either; it needs two attributes and no form control.
7. **P13**: S3 is not needed; `layout/svg/svg_image.go` is not. first-line-bidi-001 and -002, on the same ticket LOU-710, belong to S3/S4.
8. **C23**: `js/dom.go`, the testdriver vendor script and an `Event` constructor are missing from the file list, and there is no hit testing to build on.
9. **P14 after P12**: I see no reason for it in the test; both only share `layout_tree_builder.go` and `paint_layer.go`.

## Not established
- The nine tests above without a prototype.
- css2 was not run with any patch, css-overflow not with P8; no whole section was run at all, as instructed.
- The patches were not applied to `51e28a52`; I checked only that the tests still fail there and that the named functions exist.
- Whether css/scoped_style_resolver.go and css/stylesheet.go must change for P13.

## One mistake to report
At 16:45 UTC on 2026-12-24 my download script used relative paths and wrote 8 fetched Blink files to a new untracked folder `/home/ubuntu/louis14/core/`, although the main tree was read-only for this task. I moved the files to `b159-triage/`, removed the empty folders, and corrected the script. `git status` was clean afterwards and is clean now. I also ran `git fetch` there twice. A lane that listed untracked files in the main tree around that time may have seen the folder.
