# LOU-1568 (C19, range part): `<input type=range>` has Chrome's size

Branch `feat/LOU-1568-range-input-size`. Target: `css-sizing/range-percent-intrinsic-size-1` (Chrome 159 passes; it fails `-2` and `-2a`, no need to pass those). From reading, 2026-12-27: check every claim. Text inputs (inner editor) and the drawing of the slider are not part of this.

## What is wrong
* louis14 sizes a range input as a text field: css/cascade.go, `case "input"`, `default:` arm (about :463) gives it width 173px, height 19px, a border, a padding, a white background; layout/intrinsic_sizing.go (about :86) gives 165x11.
* `cascade.go:649` already lists what an author value turns off for `range`, and `contentMinimumInlineSize` (layout/min_max_sizing.go) already names range inputs; check whether a replaced box reaches it.
* The test's reference has range inputs too, so what counts is their boxes: `min-width: min-content` with a percentage width or max-width, `min-width: auto` in grid tracks, a flex item, and `-webkit-appearance: none`.

## Blink (under `core/`; lines @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, @ feb46ee808abee961e9321277b70b55697d3f8ad where known; port the 159 form)
* `html/resources/html.css:845-900`: `appearance: auto; padding: initial; border: initial; margin: 2px; cursor: default; color: light-dark(#101010, #fff)`; disabled `color: #c5c5c5`; the container, track and thumb boxes.
* `layout/layout_box.cc` `SliderIntrinsicInlineSize` :302 / :307 (129 times the zoom; the inline axis, so the block axis of the page in a vertical writing mode).
* `layout/block_node.cc` `ContentMinimumInlineSize` :269 / :271.
* `html/forms/range_input_type.cc` (`CreateShadowSubtree`, `CreateLayoutObject`, `AdjustStyle` if there is one), `slider_thumb_element.cc`, `slider_track_element.cc`; the thumb's size comes from the theme (fetch `layout_theme*.cc` and the web theme engine if you need the source; else measure).

## To decide by measuring Chrome 159
Border box and baseline of: the default; `appearance: none`; explicit width, height, both; padding and border; `zoom`; vertical writing modes and `direction`; as a flex, grid and absolutely positioned item with both insets; percentage width and max-width in shrink-to-fit parents, with `min-width` auto, 0, min-content; `disabled`; with a `list` attribute that names a datalist (min block size 22px).

## Approach
Choose the smallest form that gives those numbers without a stand-in constant that Blink does not have. If the thickness needs the thumb's box, prefer Blink's structure (container, track, thumb in the UA shadow root: `html/shadow_root.go`, and `html/base_button_input_type.go` of #824 as a pattern, which does not leak into the DOM) when it stays reviewable. Otherwise natural size through `intrinsic_sizing.go`, as checkbox and radio do, and say in the PR what the structure would add. If you build the boxes, painting them is a follow-up, but nothing visible today may get worse.

## Files
Yours: `css/{cascade,layout_theme}.go`, `html/{shadow_root,text_control_element,dom}.go`, new files in `pkg/html`, `layout/{intrinsic_sizing,min_max_sizing,layout_tree_builder,layout_input_node,block_layout_algorithm_utils,out_of_flow_layout,flex_layout,grid_layout}.go`, tests. In `css/cascade.go` leave the text field arm as it is for the other types.
Not to touch: lane 2 `css/matcher.go`, `js/{engine,event_loop,event_target,element_from_point,dom_animation}.go`, `visualtest/helpers.go`, `resource/renderer.go`, `render/hit_testing.go`; lane 3 `layout/{line_breaker,inline_item_result,inline_node,ruby_utils,inline_layout_ruby,font_orientation_segments,line_truncator,line_breaker_ruby}.go`, `text/{shaping_line_breaker,shape_result_view}.go`; lane 4 `layout/{text_fit_utils,inline_layout,block_layout,inline_child_layout_context,inline_box_state,line_info,types}.go`, `render/{render,paint_layer,shape_result_bloberizer,text_decoration_info,selection_paint}.go`, `text/measure.go`. Another file: ask first.

## Proof
* RED first: unit tests of the boxes above with Chrome 159's numbers; the target reftest.
* Many css-ui tests (`appearance-*`, `compute-kind-widget-*`) and `css-flexbox/flex-item-compressible-00{1,2}`, `css-position/position-absolute-semi-replaced-stretch-input` hold range inputs and pass today; they must keep passing.
* A page of generated cases against Chrome 159: numbers before and after in the PR.
* Gate: css-sizing css-ui css-align css-flexbox css-grid css-position css-pseudo css-transforms css-writing-modes css-overflow css-contain css-backgrounds css-color css2 selectors.
