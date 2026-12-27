# LOU-865 reader audit (re-plan 2)

Louis14 paths are under `pkg/`, at the head of `fix/LOU-865-interpolate-math-lengths`.
Blink paths are under `third_party/blink/renderer/` @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

## Rule

A property keeps a blended math expression only when every reader does one of:

- (a) evaluates it against the right percentage basis;
- (b) reads the same number as from merge-base 3f282ce9's output;
- (c) treats it exactly as Blink treats a calculated length there, "unset" included.

## Verdict

**Listed: `width` and `height`, min()/max()/clamp() form only** (logical `inline-size` /
`block-size` keyframes are renamed to these, css/animation.go
setLogicalPropertyResolutionContext).

Forms that stay as at the merge-base for them too: a calc() with px and % as an
endpoint (discrete); a comparison with a px/% sum inside, such as
`min(100% - 20px, 500px)` (parseLengthPair cannot read it: still flips; follow-up);
a blend the text evaluator cannot read; a px/% mix past an
endpoint (held). A comparison past an endpoint is held as well, unlike Blink,
so the (b) readers read the merge-base number there.

**Every other property, custom properties included: not listed** (default deny). Their
output and the transition gate are the merge-base's.

## What the listed blend looks like

`max(0px, calc(A * (1-t) + B * t))`, inside (0,1) only.
A/B: the comparison with its relative lengths resolved, a percentage, or px.
The max() is Blink's non-negative range, and it keeps a blend with no pixels from
being read as a percentage by a table cell. Where one endpoint is a nonzero plain
percentage, the merge-base output was `calc(px + %)`; both it and the new text are
unreadable by GetLength.

## Readers of width / height

| Reader | What it does with the blend | Class |
|---|---|---|
| layout/grid_layout.go:190, relayout of a grid item once its row is sized | **failed in review round 2** (asked GetPercentage: a math-% block size was 0 in a 200px row). Fixed in d74a9ea2 with propertyHasPercent, as Length::HasPercent (platform/geometry/length.cc:290-295; :337-342 @ feb46ee808). Pinned by TestGridItemMathPercentBlockSize. It also fixes the static `height: min(50%, 300px)` | (a) |
| layout/fragment_geometry.go:479 ResolveInlineSize (math-% branch ~:504) | evaluates against the inline percentage basis | (a) |
| layout/fragment_geometry.go:690 ResolveBlockSize (~:703) | evaluates against the block basis | (a) |
| layout/fragment_geometry.go:239 isAutoSizeValue; layout/out_of_flow_layout.go:884 isAutoSizeInDirection | GetLength reads it, or it is a math-% string: not auto, as before | (b) |
| layout/length_utils.go:125 classifyReplacedLength (:232) | math-% kind, resolved by the Resolve functions | (a) |
| layout/svg/svg_shape.go:416 geometryLength (:229-230; svg_image.go) | evaluates against the viewport axis | (a) |
| layout/flex_layout.go:3692-3699 specifiedSuggestion | ResolveInlineSize / ResolveBlockSize | (a) |
| layout/flex_layout.go:3776 lineIsPercentageBase, :3791 hasExplicitPercentCrossSize | string test for a math function with %, like Blink's HasPercent | (a) |
| layout/grid_track_sizing_algorithm.go:1070 gridItemIsAutoLike, layout/min_max_sizing.go:1378-1385 propertyHasPercent/valueHasPercent | string test for % | (a) |
| layout/grid_track_sizing_algorithm.go:931 `fixed` | gridItemHasPercentageSize (string test for a math function with %) returns true first (:922-934), so the blend is percentage-sized there; the merge-base px was fixed | (a) |
| layout/min_max_sizing.go:855 contentMinimumInlineSize | percentage basis 0, as ContentMinimumInlineSize (core/layout/block_node.cc:269-315) | (c) |
| layout/block_layout.go:178 computeReplacedChildPercentageBlockSize (table cell) | min()/max() blends render as the merge-base px (probed by rendering); calc(px+%) is indefinite, as CalculateReplacedChildPercentageSize (core/layout/length_utils.cc ~:1857) | (b)/(c) |
| layout/table_layout.go:1526 specifiedBlockSize (:915, :1689) | GetLength: the merge-base number | (b) |
| layout/table_layout.go:2305-2322 row block size | GetPercentage/GetLength: the merge-base number. Blink's row block size handles only IsPercent and IsFixed (core/layout/table/table_layout_utils.cc:307-311), so it ignores a min()/max() with %: follow-up | (b) |
| layout/table_layout.go:1718 cellFixedLength | math with % is unset; Blink ignores a calculated cell width | (c) |
| layout/table_layout_utils.go:121 calcPercentWithZeroPixels | takes only text starting `calc(`, so the max() blend is no percentage, as InlineSizesFromStyle reads none from a min()/max() (core/layout/table/table_layout_algorithm_types.cc:62-74); the cell then reads the estimate, the merge-base number | (b)/(c) |
| css/html_image_fallback_helper.go:57 fixedPixels, :101 computedLength | a "%" string is not fixed, as ImageSmallerThanAltImage uses IsFixed (core/html/html_image_fallback_helper.cc:34-48) | (c) |
| css/cascade.go:1941 rootDeclaredSizeAgainstViewport | parses with viewport-width basis: the merge-base number | (b) |
| css/cascade.go:4118 evaluateContainerQueryLevel | **failed before this change** (ParseLength read the blend as 0). Now estimates a math-% width with GetLengthForVal: the merge-base number. Blink queries the laid-out size (core/css/container_query_evaluator.cc:362-377, core/layout/block_node.cc:501-505) | (b) |
| js/computed_style.go:192 resolve, element with no box | returns the property text, here the blend (merge-base: px). Blink serializes a box-less element's calculated width or height as the math function too (Width:: / Height::CSSValueFromComputedStyleInternal, core/css/properties/longhands/longhands_custom.cc:12366, :5283; ComputedStyleUtils::ZoomAdjustedPixelValueForLength, core/css/properties/computed_style_utils.cc:131-138). With a box, the used value is returned (:176-181) | (c) |

Tests: css/animation_interpolate_math_length_test.go
(SizeReaders: (a)/(b); TableRowCalc; TestContainerQueryMathWidth; AsAtMergeBase),
layout/table_cell_calc_width_test.go (a blend with no pixels is no percentage).
layout/grid_item_math_percent_test.go (the grid relayout).

## Measured: every "is it a plain %?" reader (head d74a9ea2 against merge-base 3f282ce9)

Direct calls, 800x600 viewport, percentage basis 400 (inline) / 200 (block),
value half way from min(50%, 10000px) to 100px. The merge-base blend is
`250px` (the viewport estimate).

| Reader | head, blend | head, `50%` | merge-base, blend | Class |
|---|---|---|---|---|
| fragment_geometry.go:243 isAutoSizeValue (width, height) | false | false | false | (a) |
| fragment_geometry.go:518 ResolveInlineSize | 150 | 200 | 250 | (a) |
| fragment_geometry.go:556 ResolveMinInlineSize | 250 (`250px`) | 200 | 250 | (b) min-* is not listed |
| fragment_geometry.go:604 ResolveMaxInlineSize | 250 (`250px`) | 200 | 250 | (b) max-* is not listed |
| fragment_geometry.go:638 ResolveMinBlockSize | 250 (`250px`) | 100 | 250 | (b) |
| fragment_geometry.go:677 ResolveMaxBlockSize | 250 (`250px`) | 100 | 250 | (b) |
| fragment_geometry.go:718 ResolveBlockSize | 100 | 100 | 250 | (a) |
| out_of_flow_layout.go:894 isAutoSizeInDirection | false | false | false | (a) |
| flex_layout.go:3777 lineIsPercentageBase | false | false | true | (a) |
| flex_layout.go:3793 hasExplicitPercentCrossSize | true | true | false | (a) |
| table_layout.go:2311 row percent, then GetLength | percent no, length 250 | percent 50 | length 250 | (b) |
| table_layout_utils.go:105 cellPercentageInlineSize | none | 50 | none | (b)/(c) |
| table_layout_utils.go:112 max-width cap (width 80%) | 80 (`250px`, no cap) | 50 | 80 | (b) max-width is not listed |

flex_layout.go:1856/:1892 read flex-basis, which is not listed.

Found while measuring, not caused by the blend (same at the merge-base), and not
in this ticket: grid_layout.go asks only the block size itself, so a grid item's
percentage min-height/max-height is not laid out against its row
(grid-template:200px/200px, align-items:start: `min-height:50%` gives 0, want
100; `height:100px; max-height:25%` gives 100, want 50).
grid_track_sizing_algorithm.go:875-876 still says "plain percentage"
(file not lent to this lane).

## One output off the list that differs from the merge-base

css/math_expression.go extractNestedMathCall: a calc() around nested comparisons,
such as `calc(min(10px, max(1px, 2px)) + 1px)`, did not parse at 3f282ce9 and
does now, so it interpolates instead of flipping, authored or blended. Pinned by
TestKeyframeMathLength_NestedComparisonInCalcParses.

css/cascade.go formatPx: a length of 1000000px or more is now written in full
instead of in exponent form, on every property (e.g. border-spacing:1000000px).

## Off-list: readers known to fail on math text

For a later ticket that teaches them math; the list grows as they are fixed.

- stroke-width, stroke-dashoffset, stroke-dasharray (css/svg_style.go:221, :315, :342)
- background-size (css/style.go:11365)
- grid-template tracks (css/style.go:9864)

Every other off-list property is off because it was not shown to be safe, not
because a failing reader is on record.
