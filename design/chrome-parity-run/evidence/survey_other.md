# Survey: 67 failing tests outside css-text / css-fonts / css-text-decor / css-ruby

## 0. Basis
- louis14 `master` de13d8c9 (read in, and experimented on, a private clone `$SP/tri/other/louis14`; nothing is kept there as a fix).
- Blink vetting log: every Blink path below was opened at Chromium @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b on 2026-12-22. Paths are relative to `third_party/blink/renderer/` unless they start with `ui/`.
- Certainty: **V** = verified (a prototype turned the test green, or a reduced page isolates the mechanism). **R** = read in the code and consistent with the picture or log, no fix tried. **H** = hypothesis.
- "Chrome" = local headless Chrome 159.0.8154.113 on macOS, used for pictures; `final_scope.json` is the authority for "Chrome passes".
- Only sections named in a row were swept. A sweep "n=n" is failing tests before = after. Prototype patches: `$SP/tri/other/p_ruby_paintgroup.patch`, `p_trunc.patch`, `p_grid.patch`, `p_1.patch`.

## 1. Causes and counts (sum 67)

| # | Cause / work item | Tests | n | Cert. | Size | Who | Group |
|---|---|---|---|---|---|---|---|
| 1 | Grid row contribution measured against a definite % basis | css-nesting/nesting-basic | 1 | V, passes | S | Sonnet | B |
| 2 | Ruby sub-line fragments carry no PaintGroup (LOU-1211) | css-contain/contain-layout-017, contain-paint-021 | 2 | V, passes | S | Sonnet | B |
| 3 | Lengths rounded, not truncated, to LayoutUnit | css-values/calc-rounding-003 | 1 | V, passes | S | Sonnet | A |
| 4 | Computed border-width not floored | css-backgrounds/background-position-subpixel-at-border.tentative | 1 | V (1px border gives Chrome's pixels) | S | Sonnet | A |
| 5 | border-image of an SVG with no natural size uses the viewBox size | css-backgrounds/border-image-image-type-001 | 1 | R + Chrome picture | S | Sonnet | B |
| 6 | background-size does not parse calc() | css-values/calc-background-size-1 | 1 | R | S | Sonnet | A |
| 7 | var() in some shorthands not deferred | css-variables/variable-reference-visited | 1 | V, passes | S | Sonnet | A |
| 8a | Range.selectNode missing | css-color/system-color-hightlights-vs-getSelection-001, -002 | 2 | V (0 px with an equivalent range) | S | Sonnet | A |
| 8b | canvas createLinearGradient missing (used by the REF) | css-backgrounds/bg-color-with-gradient | 1 | R (JS error) | S | Sonnet | A |
| 8c | input.checked / checkedness missing | selectors/has-display-none-checked | 1 | V mechanism | S | Sonnet | A |
| 8d | iframe width/height attributes and IDL ignored | css-sizing/dynamic-available-size-iframe | 1 | V (CSS width instead passes) | S | Sonnet | A |
| 9 | :nth-of-type compares prefixed tag name | selectors/of-type-selectors.xhtml | 1 | R | S | Sonnet | A |
| 10 | Abspos `align-self: baseline` stretched; corpus copy stale | css-grid/alignment/grid-baseline-align-001 | 1 | V with upstream copy | S | Sonnet | B |
| 11 | No quirks mode: percentage-height quirk | css-sizing/intrinsic-percent-replaced-006 | 1 | R | M | Opus | A |
| 12 | min()/max()/calc() endpoints do not interpolate | css-values/min-max-percentage-length-interpolation | 1 | R | S/M | Sonnet | A |
| 13 | `<base href>` unsupported | css-values/inline-cache-base-uri-cssom | 1 | R | S/M | Sonnet | A |
| 14 | Child frames load no external stylesheets + harness URL space | css-values/inline-cache-base-uri | 1 | V (first half) | S/M | Sonnet | A |
| 15 | Declaration whose value is a {} block parsed as a nested rule | css-variables/variable-reference-18 | 1 | R | S/M | Opus | A |
| 16 | Custom properties inherited unresolved; no cascade-wide cycles | css-variables/variable-declaration-51, -52 | 2 | R | M/L | Opus | A |
| 17 | Generic monospace has a line gap | css-contain/contain-content-004, contain-layout-cell-001, -002 | 3 | V, passes | S | Ian decides, then Sonnet | A |
| 18 | No display: table-column(-group) (LOU-1212) | css-contain/contain-paint-cell-001 | 1 | V mechanism | M | Opus | A |
| 19 | No scroll into view (scrollIntoView, focus) | css-contain/contain-body-overflow-002, css-overflow/scrollbar-gutter-scroll-into-view | 2 | R (JS error / code) | M | Opus | A |
| 20 | `<picture>`/`<source srcset>` selection (LOU-1213) | css-contain/contain-size-replaced-006 | 1 | R | S/M | Sonnet | A |
| 21 | Form controls: no inner editor, no button text, range is a text field | css-pseudo/selection-input-011, css-ui/caret-shape-block-002, css-inline/empty-span-size-001, css-sizing/range-percent-intrinsic-size-1 | 4 | V mechanisms | L | Opus | A |
| 22 | Highlight geometry is logical, text is visual (REF side) | css-ui/caret-shape-block-001-rtl, -rtl-vlr, -rtl-vrl, -rtl-sideways-rl, -sideways-lr | 5 | R | M | Opus | B |
| 23 | text-overflow string has no bidi split | css-ui/text-overflow-string-006, -007 (007's REF also needs 24) | 2 | R + Chrome | S/M | Opus | B |
| 24 | Bidi controls stripped; inline boxes not rebuilt after reorder | selectors/first-line-bidi-001, -002 (REF side) | 2 | V mechanism | L | Opus | B |
| 25 | Inline box background fills the line band | css-inline/vertical-align-length-001 | 1 | V, passes, but regresses 16 | M/L | Opus | B |
| 26 | No grid block fragmentation (LOU-1163) | css-grid/alignment/grid-item-mixed-baseline-004, css-multicol/balance-grid-container | 2 | R | L | Opus | B |
| 27 | No subgrid (LOU-692) | css-grid/subgrid/item-percentage-height-001 | 1 | R | L | Opus | B |
| 28 | Popover API, :popover-open, top layer, ::backdrop | selectors/popover-open-with-has-sibling-selector, css-position/replaced-object-backdrop | 2 | R (JS error) | M/L | Opus | A then stage 2 |
| 29 | Hover + testdriver actions | selectors/remove-hovered-element | 1 | R | M/L | Opus | A |
| 30 | SVG foreignObject (LOU-629) | css-transforms/transform-box/view-box-mutation-003, filter-effects/backdrop-filter-svg-foreignObject | 2 | R | M/L | Opus | stage 2 |
| 31 | SVG images ignore the embedder's color scheme | mediaqueries/prefers-color-scheme-svg-image, -normal-with-meta-dark | 2 | R | S/M | Sonnet | stage 2 |
| 32a | Out-of-flow children vs an opacity group (LOU-1206) | css-color/clip-opacity-out-of-flow | 1 | V (two bugs isolated) | M | Opus | B |
| 32b | Inline stacking context with only an out-of-flow child gets no layer (LOU-1205) | css-will-change/will-change-stacking-context-opacity-2 | 1 | V mechanism, fix untried | S/M | Opus | B |
| 33 | No CSS scroll snap / ::column (LOU-880) | css-overflow/column-style-change-triggers-relayout | 1 | R | M/L | Opus | A |
| 34 | Classic scrollbar 17px, Chrome 15px | css-overflow/scrollbar-gutter-root-both-edges | 1 | V, passes | S | Sonnet | A |
| 35 | **No work**: Chrome with classic scrollbars fails it the same way | css-overflow/overflow-clip-003 | 1 | V | - | - | - |
| 36 | Frame scripting: window.parent, postMessage, shared event loop, navigation (LOU-1192/1193) | css-values/vh-update-and-transition-in-subframe, css-backgrounds/background-image-shared-stylesheet | 2 | R (first JS error only) | L | Opus | A |
| 37a | Cross-origin images must ignore image-orientation: none; `URL` class; canvas | css-images/image-orientation/image-orientation-none-cross-origin{,-svg,-canvas,-canvas-pattern,-border-image.sub,-canvas-css-image-value.sub} | 6 | R (JS errors, origin lost in harness) | M | Opus | A |
| 37b | ImageDocument in iframe | css-images/image-orientation/image-orientation-none-image-document | 1 | R | M | Sonnet | A |
| - | **Unexplained** | none | 0 | | | | |
| | **Total** | | **67** | | | | |

Group A 41, group B 20, stage 2 5, excluded 1. (Item 28 counts 1 in A, 1 in stage 2.)

## 2. Work items

### Small, largely proven
**1. Row contribution.** louis14: `layoutRowContribution` pkg/layout/grid_track_sizing_algorithm.go:874-890 re-measures only when the item itself has a percentage size; a percentage on a descendant is missed. Port `CreateConstraintSpaceForMeasure` core/layout/grid/grid_layout_algorithm.cc:1460. V: re-measuring whenever `hasExplicitBlock` passes; css-grid 9=9. Risk: css-grid.

**2. Ruby PaintGroup.** louis14: `emitTextItem`/`addText`/`emitInlineBox` pkg/layout/inline_layout_ruby.go:447-592 set no `PaintGroup`. Text takes `r.Item.EnclosingPaintGroup`; a box takes its own item if `IsInlinePaintGroup`, else the enclosing one. Mirrors `LayoutObject::PaintingLayer` core/layout/layout_object.cc:1211 and `LayoutInline::LayerTypeRequired` core/layout/layout_inline.cc:760. V: css-ruby 12=12. The css-ruby lane may own this file: coordinate.

**3. Truncation.** louis14: 18 `FromFloat64Round(applyBoxSizing…)` calls in pkg/layout/fragment_geometry.go:466-677. Its comment (:429) rounds because float64 gives 409.9999 for 8.2*50; Blink avoids that with float32. Port: convert through float32, then truncate, as `MinimumValueForLengthInternal` platform/geometry/length_functions.cc:60 does (kPercent and kCalculated both construct `LayoutUnit(float)`) and `FixedPoint(float)` platform/geometry/layout_unit.h:127-128. V: `FromFloat64Trunc(float64(float32(v)))` passes; css-values 9 to 8, and css-sizing 7=7, css-grid 9=9, css-flexbox, css-position, css-backgrounds, css-transforms, css-multicol, css-tables, css-align, css-ui all unchanged.

**4. Border width.** louis14: `(*Style).borderWidth` pkg/css/style.go:1769-1779 returns 1.25px as 1.25. Port `StyleBuilderConverter::ClampLineWidth` core/css/resolver/style_builder_converter.cc:1964-1971 (0<w<1 becomes 1, else floor), called by `ConvertBorderWidth` :1973-2001. getComputedStyle must also return it. Same rule for outline-width and column-rule-width: check their converters first. Risk: css-backgrounds, css-tables, css-ui (outline), css-multicol.

**5. Border-image size.** louis14: pkg/render/nine_piece_image_painter.go:140-150. Port `NinePieceImagePainter::Paint` core/paint/nine_piece_image_painter.cc:184-243: `default_object_size` is the border-image area (:217), the image size comes from it (:218-219), and slices are in that size (:233-235). Here the area is 200x200, louis14 slices as 100x100. Chrome's picture equals our REF. Risk: css-backgrounds.

**6. background-size.** louis14: `parseBackgroundSizeComponents` pkg/css/style.go:10885 splits with `strings.Fields`, so `calc(50px + 50%)` breaks; percentages are stored negated in a float (:10732-10742), which cannot hold px+%. Store a Length (as `PositionX` already does, `MinimumValueForLength`) and resolve in `resolveFillSizeLength` pkg/render/background_image_geometry.go:382. Negative results clamp to 0 (`#two`). Blink: `CalculateFillTileSize` core/paint/background_image_geometry.cc:406-523.

**7. Shorthand deferral.** Not `:visited`. louis14: `isVarDeferredShorthand` (map, pkg/css/cascade.go:3553, used :795) lacks text-decoration and column-rule. V: adding both passes. Do it for every shorthand in css_properties.go. Blink: `StyleCascade::ResolvePendingSubstitution` core/css/resolver/style_cascade.cc:1444; core/css/css_pending_substitution_value.h.

**8a. selectNode.** pkg/js/dom_selection.go:81 has only selectNodeContents. Port `Range::selectNode` core/dom/range.cc:1213-1248.
**8b. createLinearGradient.** pkg/js/canvas_rendering_context_2d.go. Blink `Canvas2DRecorderContext::createLinearGradient` modules/canvas/canvas2d/canvas_2d_recorder_context.cc:2357. Test is fuzzy 0-3; 0-6909.
**8c. Checkedness.** Setting `checked` from script creates an expando; `:checked` (pkg/css/matcher.go:657) reads the attribute. Add checkedness + dirty flag to html.Node. Blink `HTMLInputElement::SetChecked` core/html/forms/html_input_element.cc:1191-1196, attribute :937-946; `kPseudoChecked` core/css/selector_checker.cc:2838.
**8d. iframe hints.** `applyPresentationalAttributes` pkg/css/cascade.go:4141 has no iframe case: `width=200` still lays out 300 wide. Port `HTMLIFrameElement::CollectStyleForPresentationAttribute` core/html/html_iframe_element.cc:146-175 (width, height, align, frameborder) and reflect width/height in pkg/js/dom.go.

**9. of-type.** `nthOfTypeIndex` / `countOfType` pkg/css/matcher.go:1617-1640 compare `TagName`, which includes the prefix. Compare local name + namespace: `NthIndexData::NthOfTypeIndex` core/dom/nth_index_cache.cc:315-322 (`HasTagName(TagQName())`).

**10. Abspos baseline.** The corpus copy keeps an `align-content: baseline` half that upstream removed and that local Chrome fails. Sync test and REF from upstream, then fix: pkg/layout/out_of_flow_layout.go:533-575 stretches for any alignment when both insets are set. Port the `auto_size_behavior` lambda core/layout/out_of_flow_layout_part.cc:2458-2478: only kStretch and kNormal stretch. Remove the line in pkg/visualtest/expected_failures.txt. Risk: css-position, css-align, css-grid.

**13. base.** No code reads `<base>`. Port `Document::UpdateBaseURL` core/dom/document.cc:4985, `ProcessBaseElement` :5099; inserted rules resolve against the sheet's context, `CSSStyleSheet::insertRule` core/css/css_style_sheet.cc:423-464. louis14: pkg/html/parser.go, `sheetBaseDir` pkg/css/cascade.go:2083, `InsertRule` pkg/css/css_style_sheet.go:142.

**14. Frame stylesheets.** `openFrameOwnerURL` pkg/layout/engine.go:389 passes a nil CSS fetcher to `html.ParseDocument`, so **no `<link>` or `@import` loads in any child frame**. V: passing one makes both load. The URI reaching the fetcher is already completed for `@import`; do not complete it twice. Harness half: see section 3. Risk: any test with iframes that link CSS; expect flips both ways.

**17. Monospace.** pkg/text/measure.go `DefaultFontConfig` :307 uses Atkinson Hyperlegible Mono, 19px line against 17px. V: Liberation Mono (openly licensed) passes all three. Existing tickets LOU-939 / LOU-1210. Wide: every monospace test, so gate on css-text, css-contain, css-inline, css-writing-modes.

**34. Scrollbar 15px.** The 17 is written twice: pkg/layout/fragment_geometry.go:191 and pkg/css/cascade.go:1837; make it one definition. Blink: `NativeThemeBase::GetVerticalScrollbarButtonSize` ui/native_theme/native_theme_base.cc:269-271 returns 15x14. V: 15 passes; css-overflow 13 to 12, css-scrollbars gains one failure, scrollbar-color-custom-001, whose louis14-written REF hard-codes 17. Unit tests also hard-code 17 (layout_view_auto_scrollbars_test.go, grid_orthogonal_row_auto_scrollbar_test.go). Wide: gate every section with scrollers.

### CSS values and cascade
**12. Interpolation.** `parseLengthPair` / `interpolateLengthPair` pkg/css/animation.go (:1028, :1049) accept only px or %, not even calc(). Port the expression branch of `InterpolableLength::Interpolate` core/animation/interpolable_length.cc:651-685 with `AsExpression` :540: emit `calc((from) * (1-p) + (to) * p)`. Risk: css-animations, css-transitions.

**15. {} values.** `splitBodySegments` pkg/css/stylesheet.go:760 and `separateDeclsAndNested` :817 split at any depth-0 `{`. Port `ConsumeBlockContents` core/css/parser/css_parser_impl.cc:3035: for an ident, try `ConsumeDeclaration` (:3308) up to `;`, then restore and retry as a nested rule (`ConsumeNestedRule` :3261). The "positioned braces" rule is `ConsumeUnparsedValue` core/css/parser/css_variable_parser.cc:530. Risk: css-nesting, css-syntax.

**16. Custom properties.** `resolveVarsWithStatus` pkg/css/style.go:682 and `substitutionLookup` pkg/css/cascade.go:3633 inherit raw text and re-resolve it in the child; cycles across several properties are missed. Port `StyleCascade::ResolveCustomProperty` core/css/resolver/style_cascade.cc:1349, `ResolveVarInto` :1737, `CascadeResolver::DetectCycle` / `InCycle` / `AutoLock` core/css/resolver/cascade_resolver.cc:31, :41, :56. Do before 7 is generalised. Risk: css-variables, css-properties-values-api, every section using var().

**11. Quirks.** The parser drops the doctype. Add Document compat mode in pkg/html/parser.go, then `AdjustChildPercentageSize` core/layout/length_utils.cc:1794-1808 and `BlockNode::UseParentPercentageResolutionBlockSizeForChildren` core/layout/block_node.cc:1253. Port only this quirk, but note that many corpus tests have no doctype: gate widely (CSS2, css-sizing, css-flexbox).

### Layout
**18. Table columns.** Columns are found by tag in `collectRowsAndCaptions` pkg/layout/table_layout.go:1196-1280; `display: table-column` on a div is not known (style.go display values, layout_tree_builder.go:787, css/contain.go:132). Port `VisitLayoutTableColumn` core/layout/table/layout_table_column_visitor.h:34, `ColumnConstraintsBuilder` core/layout/table/table_layout_utils.cc:336 (used :389, :1434), `CreateObject` core/layout/layout_object.cc:404, blockification exceptions core/css/resolver/style_adjuster.cc:291, :829. Risk: css-tables, CSS2.

**19. Scroll into view.** pkg/js/dom.go has scrollTo/scrollLeft (:957-1002) but no scrollIntoView, and `focus` (:1021) does not scroll. New file pkg/js/scroll_into_view.go mirroring core/scroll/scroll_into_view_util.cc: `GetScrollOffsetToExpose` :646, `CalculateScrollAlignment` :363, `PerformBubblingScrollIntoViewWithResult` :163, `ScrollRectToVisible` :419; callers `Element::scrollIntoViewWithOptions` core/dom/element.cc:2270, `Focus` :8304, `UpdateSelectionOnFocus` :8559. Also a precondition of empty-span-size-001. Risk: tests calling focus() in scrollers (css-ui, css-contain, css-overflow).

**20. Picture.** `FindBestFitImageFromPictureParent` core/html/html_image_element.cc:475, `PickBestImageCandidate` core/html/parser/html_srcset_parser.cc:439, `BestFitSourceForImageAttributes` :500. The test side also shows a broken-image box under `contain: size`; once the source loads this may vanish (H).

**21. Form controls.** pkg/layout/intrinsic_sizing.go:81-95 gives every non-checkbox input 165x11 as if replaced; there is no inner editor (pkg/html/text_control_element.go). Sub-steps:
 1. Range (alone makes range-percent-intrinsic-size-1 reachable): 129px track, `SliderIntrinsicInlineSize` core/layout/layout_box.cc:302, `DefaultIntrinsicContentInlineSize` :1339-1364; percentage widths compress to zero in `ContentMinimumInlineSize` core/layout/block_node.cc:269-309.
 2. Button inputs: text child from `BaseButtonInputType::CreateShadowSubtree` core/html/forms/base_button_input_type.cc:56; shrink-to-fit, so `value=""` is 0 wide.
 3. Inner editor: `TextFieldInputType::CreateShadowSubtree` core/html/forms/text_field_input_type.cc:464, `HTMLTextAreaElement::DidAddUserAgentShadowRoot` core/html/forms/html_text_area_element.cc:160, `TextControlElement::SetSelectionRange` core/html/forms/text_control_element.cc:575; sizes `TextFieldIntrinsicInlineSize` layout_box.cc:182.
 Step 3 renders input values corpus-wide: gate css-ui, css-pseudo, css-flexbox, css-grid, css-sizing and html form tests; expect false passes to be exposed.

**24. Bidi.** `StripBidiControls` pkg/layout/bidi.go:757 removes isolates, so an isolate merges with its neighbour at reorder; `createLineBoxEx` pkg/layout/inline_layout.go:2364 then builds boxes from tag order. Port kBidiControl items core/layout/inline/inline_items_builder.cc:1193, `LogicalLineBuilder::BidiReorder` core/layout/inline/logical_line_builder.cc:688, `InlineLayoutStateStack::UpdateAfterReorder` core/layout/inline/inline_box_state.cc:690, `UpdateBoxDataFragmentRange` :724, `UpdateFragmentedBoxDataEdges` :782, `ComputeInlinePositions` :843, `CreateBoxFragments` :986. Risk: css-text, css-writing-modes, css-inline, CSS2/bidi-text.

**25. Inline box extent.** Always using the font box (`spanFontBox`, inline_layout.go about :2775) passes, but regresses css-pseudo by 11 (first-line/first-letter backgrounds, target-text) and css-ui by 5 (caret-shape-block-color*, -zoom); css-text, css-text-decor, css-backgrounds, css-writing-modes, css-overflow, css-break, selectors unchanged. Do it with LOU-888, LOU-960, LOU-963: ::selection alone takes the line box, `ComputeBackgroundRectForSelection` core/paint/highlight_painter.cc:836, :883-889; the caret takes the text fragment; ::first-line background is painted by the line box.

**23. Ellipsis.** `SetupEllipsis` pkg/layout/line_truncator.go:74 shapes one run. Port the BidiParagraph branch core/layout/inline/line_truncator.cc:63-~112. Corpus copies are older than upstream; sync.

**26/27. Grid.** 26: `PlaceGridItemsForFragmentation` core/layout/grid/grid_layout_algorithm.cc:1967, `SetupSpaceBuilderForFragmentation` call :1404, core/layout/grid/grid_break_token_data.h. 27: core/layout/grid/grid_sizing_tree.h, grid_subtree.h, `CreateConstraintSpaceForLayout` :1410. Run 26 before 27; both rewrite pkg/layout/grid_layout.go.

**33. Scroll snap.** No scroll-snap code exists. `SnapCoordinator::UpdateSnapContainerData` core/page/scrolling/snap_coordinator.cc:74, `CalculateSnapAreaData` :294, `ColumnPseudoElement` core/dom/column_pseudo_element.cc:46. One test; low value.

### Paint
**22. Highlights.** The caret is right; the REF's `::highlight` is wrong. `computeSelectionSegments` pkg/render/selection_paint.go:571 and `fragmentRangeLayer` pkg/render/render.go:5091 use logical offsets on `box.Text`, which is in visual order for RTL, and place sideways-lr segments top to bottom. Port `FragmentItem::LocalRect` core/layout/inline/fragment_item.cc:1201, `LineRelativeLocalRect` core/paint/highlight_painter.cc:50, `LocalRectInWritingModeSpace` :1063. Risk: css-highlight-api, css-pseudo, css-ui.

**32a. Opacity group.** Two bugs. (i) `reparentZList` pkg/render/paint_layer.go:595 skips fixed boxes, so a fixed child of an opacity element under a transform escapes the group. V: including fixed gives Chrome's colour in the reduced page; not swept. (ii) the group's own clip is entered (render.go:871) before `PushGroup` (:1908), so it also cuts out-of-flow children that escape it. Port `EffectCanUseCurrentClipAsOutputClip` core/paint/paint_property_tree_builder.cc:1856-1892, used :2023. Risk: css-color, css-masking, filter-effects, compositing.
**32b.** `reparentZOrderByAncestorSC` finds the stacking context through layers built from fragments; an inline with no in-flow content has none (adding one letter fixes the reduced page). Create the layer from the inline's item (`ensureInlinePaintGroup` :1648), as Blink's layer hangs on the LayoutInline (layout_inline.cc:760).

**30. foreignObject.** `LayoutSVGForeignObject::UpdateSVGLayout` core/layout/svg/layout_svg_foreign_object.cc:96-176 (viewport, fixed-size BlockNode layout), `LayerTypeRequired` :83. louis14: pkg/layout/svg/svg_node.go, svg_container.go, pkg/render/svg_container_painter.go, layout_tree_builder.go, paint_layer.go.

**31. Color scheme.** `LayoutImageResource::GetImage` core/layout/layout_image_resource.cc:227-234, core/style/style_fetched_image.cc:245, `StyleEngine::ResolveColorSchemeForEmbedding` core/css/style_engine.cc:4643, `SVGImageForContainer` core/svg/graphics/svg_image_for_container.cc:96-104. louis14 hard-codes light (pkg/css/media_values.go:167); thread the scheme through pkg/render/svg_image.go and pkg/layout/svg/svg_image.go, and into the SVG image cache key.

**28. Popover.** `HTMLElement::ShowPopoverInternal` core/html/html_element.cc:1808; UA rules core/html/resources/html.css:1850-1905; `kPseudoPopoverOpen` core/css/selector_checker.cc:3003; `Document::AddToTopLayer` core/dom/document.cc:8549. Step 1 (A): API, UA display:none, `:popover-open`; enough for the :has() test. Step 2 (stage 2): top layer order in paint_layer.go and ::backdrop box in layout_tree_builder.go.

### Frames, images, input
**36. Frames.** pkg/js/child_frame.go lists the gaps. vh-update stops at `parent is not defined`; background-image-shared-stylesheet stops at `URL is not defined`. Later needs seen in the source: postMessage, one event loop for frames and their timers/transitions, srcdoc load on insertion, window.location navigation, load events, `?pipe=trickle`. Only the first failure of each is observed.

**37a. Orientation.** louis14 maps every WPT host to one file tree (`stripWPTHost` pkg/visualtest/wpt_sub.go:92), so the engine cannot know an image is cross-origin. Port `ImageResourceContent::ForceOrientationIfNecessary` core/loader/resource/image_resource_content.cc:347-353 in the one choke point, `LoadImageForOrientation` pkg/images/loader.go:109, with layout using the same answer at pkg/layout/intrinsic_sizing.go:220. Keep the painters' callers unchanged. Also: `URL` (core/url/dom_url.cc:42), the `crossorigin` attribute, blob: and data: as same-origin, canvas createPattern, `computedStyleMap` (core/css/cssom/computed_style_property_map.cc:93). Canvas rule: `RespectImageOrientationInternal` modules/canvas/canvas2d/canvas_2d_recorder_context.cc:855-863; pkg/js/canvas_rendering_context_2d.go:277 always orients today. **Open:** at the pin that rule covers only ImageBitmap and image elements, not CSSImageValue, although Chrome 159 passes the css-image-value test; re-check on newer Blink.

**37b. Image documents.** `ImageDocument::CreateDocumentStructure` core/html/image_document.cc:233: html/body with height 100%, body margin 0 and rgb(14,14,14) background when shrinking to fit, then an img. Synthesize it in `openFrameOwnerURL` when the MIME type is image/*. The harness must return the real MIME type.

**29. Hover.** `:hover` is always false (pkg/css/matcher.go:487). `Document::UpdateHoverActiveState` core/dom/document.cc:8880, `HoveredElementDetached` :5785, `EventHandler::HitTestResultAtLocation` core/input/event_handler.cc:399, `HandleMousePressEvent` :844. Needs hit testing over the box tree.

## 3. Harness needs

| Tests | What Chrome's runner supplies | Honest way here |
|---|---|---|
| 37a (6) | wptserve on several hosts and ports; `.sub.` substitution, including get-host-info.sub.js; `?pipe=header(Access-Control-Allow-Origin,*)` | Keep each resource's origin when mapping it to a file; return a response record (bytes, MIME, final origin, ACAO header) from the fetcher; implement `pipe=header` generically. Substitute any `.sub.` file fetched, not only documents |
| 37b (1) | Content-Type image/jpeg | MIME from extension in the document fetcher |
| 14 (1) | Real URL space: page at /css/css-values/, `../../images/` is /images/, and /css/images/ is 404 | The corpus is flattened: `filesystemPath` (pkg/visualtest/wpt_filesystem_path.go) joins relative URLs onto the directory, so `../../images` leaves the corpus. Resolve in URL space first, then map mounts; `/css/` must not serve root-only directories (images, common, media) |
| 29 (1) | testdriver-vendor.js backed by WebDriver actions | Implement `test_driver_internal.action_sequence` over the engine's real input path. testdriver-vendor.js is empty upstream by design |
| 36 (1 of 2) | `?pipe=trickle(d1)` | Generic trickle delay in virtual time |
| 10, 23 (3) | Current upstream copies | Sync the files |
| 35 (1) | - | Mark as Chrome-fails: with classic scrollbars the 50px child overflows the narrowed box, so a horizontal bar appears; the file is not in upstream WPT |

No redirects were found in these 67. None of the above names a test.

## 4. File-touch matrix
**Bold** = hot file. `+` = new file likely.

| Item | Files |
|---|---|
| 1 | pkg/layout/grid_track_sizing_algorithm.go |
| 2 | pkg/layout/inline_layout_ruby.go |
| 3 | pkg/layout/fragment_geometry.go |
| 4 | **pkg/css/style.go**, pkg/js/computed_style.go |
| 5 | pkg/render/nine_piece_image_painter.go |
| 6 | **pkg/css/style.go**, pkg/render/background_image_geometry.go |
| 7 | **pkg/css/cascade.go** |
| 8a-d | pkg/js/dom_selection.go; pkg/js/canvas_rendering_context_2d.go; pkg/js/dom.go, pkg/html/dom.go, pkg/css/matcher.go; **pkg/css/cascade.go** |
| 9 | pkg/css/matcher.go |
| 10 | pkg/layout/out_of_flow_layout.go, corpus, expected_failures.txt |
| 11 | pkg/html/parser.go, pkg/html/dom.go, pkg/layout/length_utils.go, block_layout.go, constraint_space.go |
| 12 | pkg/css/animation.go |
| 13 | pkg/html/parser.go, **pkg/css/cascade.go**, pkg/css/css_style_sheet.go |
| 14 | pkg/layout/engine.go, pkg/visualtest/wpt_filesystem_path.go, helpers.go |
| 15 | **pkg/css/stylesheet.go** |
| 16 | **pkg/css/style.go**, **pkg/css/cascade.go**, +cascade_resolver.go |
| 17 | pkg/text/measure.go |
| 18 | pkg/layout/table_layout.go, **layout_tree_builder.go**, inline_item.go, pkg/css/contain.go, **style.go**, **cascade.go** |
| 19 | pkg/js/dom.go, +pkg/js/scroll_into_view.go |
| 20 | pkg/js/html_image_element.go, pkg/layout/intrinsic_sizing.go, +pkg/html srcset parser |
| 21 | pkg/html/text_control_element.go, pkg/js/dom.go, pkg/layout/intrinsic_sizing.go, length_utils.go, min_max_sizing.go, **layout_tree_builder.go**, **cascade.go** |
| 22 | pkg/render/selection_paint.go, **render.go** |
| 23 | pkg/layout/line_truncator.go |
| 24 | pkg/layout/bidi.go, inline_item.go, **inline_layout.go**, **line_breaker.go** |
| 25 | **inline_layout.go**, inline_layout_ruby.go, pkg/render/selection_paint.go, frame_caret.go, **render.go** |
| 26, 27 | pkg/layout/grid_*.go |
| 28 step 1 | pkg/js/dom.go, pkg/css/matcher.go, **cascade.go** |
| 28 step 2 | **layout_tree_builder.go**, **paint_layer.go** |
| 29 | pkg/css/matcher.go, pkg/js/event_target.go, +hit test, pkg/visualtest |
| 30 | pkg/layout/svg/*, **layout_tree_builder.go**, pkg/render/svg_container_painter.go, **paint_layer.go** |
| 31 | pkg/css/media_values.go, **cascade.go**, pkg/layout/svg/svg_image.go, pkg/render/svg_image.go, **render.go** |
| 32 | **paint_layer.go**, **render.go**, clip_paint_property_node.go |
| 33 | **style.go**, pkg/js/dom.go, +snap_coordinator.go |
| 34 | fragment_geometry.go, **cascade.go**, css-scrollbars REF, unit tests |
| 36 | pkg/js/child_frame.go, engine.go, event_loop.go, dom_location.go, pkg/layout/engine.go |
| 37 | pkg/images/loader.go, pkg/layout/intrinsic_sizing.go, pkg/js/{canvas_rendering_context_2d,dom}.go, +dom_url.go, pkg/layout/engine.go, pkg/visualtest/* |

One real collision between A and B: `inline_item.go` (18 changes a comment/predicate near :1077, 24 adds a kind). Give the file to B and have A skip that comment.

## 5. Two parallel groups

**Group A - CSS, script, forms, frames, harness.** Owns pkg/css/*, pkg/js/*, pkg/html/*, pkg/images/*, pkg/text/measure.go, pkg/visualtest/*, and in pkg/layout: layout_tree_builder.go, fragment_geometry.go, length_utils.go, min_max_sizing.go, intrinsic_sizing.go, table_layout.go, block_layout.go, constraint_space.go, engine.go; in pkg/render only background_image_geometry.go.
Order: 3, 7, 8a-d, 9, 4, 6, 12, 14, 13, 15, 16, 34, 19, 18, 20, 37a, 37b, 21, 11, 28 step 1, 36, 29, 33. Item 17 when Ian has chosen the font.

**Group B - inline, grid, paint.** Owns inline_layout.go, line_breaker.go, line_truncator.go, bidi.go, inline_item.go, inline_box_state.go, inline_layout_ruby.go, grid_*.go, out_of_flow_layout.go and all of pkg/render except background_image_geometry.go.
Order: 1, 2, 5, 10, 32a, 32b, 22, 23, 24, 25, 26, 27.

**Stage 2 (after both, one at a time):** 28 step 2, 30, 31; each needs files from both groups.

Cautions
- Another survey area (css-text, css-ruby, css-text-decor) will also want inline_layout.go, line_breaker.go, inline_layout_ruby.go and render.go. Group B must be the same lane as that work, or run after it.
- If 26 needs block_layout.go for break propagation, it must borrow the file from A after item 11.
- 21 step 3 should need no edit in frame_caret.go (group B): the caret should follow from a real text node. That is an expectation, not tested.
- 34, 17, 21 and 11 change defaults for many tests. Merge them alone, each with a wide gate.
