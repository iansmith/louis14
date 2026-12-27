## What was wrong
louis14 had no top layer. An open popover painted as the fixed-position box its style makes it, at its place in the tree, so an ancestor could contain, clip, transform or cover it. `::backdrop` never had a box.

## What this does
Ports Blink's top layer. Line references are to Chrome 159 (`feb46ee808abee961e9321277b70b55697d3f8ad`) or, marked "pin", to `a9f50e522efa9005e6ec765a9a785c74f5c2c86b`.

- **List** (`html/top_layer.go`): `Document::AddToTopLayer`, `ScheduleForTopLayerRemoval`, `RemoveFinishedTopLayerElements` and `RemoveFromTopLayerImmediately` (core/dom/document.cc:8749-8885). A `::backdrop` is in the list right before its element. A hidden popover leaves at the style update that computes its `overlay` to `none`, not in `hidePopover()`.
- **Style**: the `overlay` property and its UA rules, `getComputedStyle(el).overlay`, the UA rules of a popover's `::backdrop`, and the top-layer part of `StyleAdjuster::AdjustComputedStyle` (core/css/resolver/style_adjuster.cc:1135-1172).
- **Layout**: a top-layer box is a child of the LayoutView, in list order (core/dom/layout_tree_builder.cc:70-88, pin), laid out after all others against the view (`OutOfFlowLayoutPart::Run`, core/layout/out_of_flow_layout_part.cc:640-675, pin).
- **Paint**: the view collects the document element, then each top-layer box (`PaintLayerStackingNode::RebuildZOrderLists`, core/paint/paint_layer_stacking_node.cc:311-323, pin). Clips, transforms and groups of `<html>` do not apply to them.
- **The document element** in the top layer keeps its position and display, as in Blink, but has `overlay: auto` and a `::backdrop`, which paints above it.

louis14 has no box for the LayoutView; the document element's node stands in for it. `LayoutInputNode.HoldsForLayoutView` tells the view's top-layer boxes from the element's own, and layout overflow and paint both use it.

## Tests
- Fixed: `css-position/replaced-object-backdrop.html`.
- New: `TestTopLayer*`, `TestBackdrop*` and `TestRootElementGroup_CanvasBackground` in `pkg/visualtest`, `TestTopLayer` and `TestTopLayer_Removal` in `pkg/js`. Expected pixels and values were measured in Chrome 159. The exception is the scrolled page: Chrome's screenshot of one is blank, so its pixels are derived from the boxes Chrome reports.

## Gate
`wpt-gate.py` on 3e193b36, merge-base 74d49ee5: exit 0 for all 15 sections (css-position, css-pseudo, css-ui, css-animations, css-transitions, css-values, selectors, css-display, css-overflow, css-scrollbars, filter-effects, compositing, css-contain, css-transforms, css-cascade). 1 fixed, no new failure.

## The canvas background of a short `<html>`
Came out of review round 3 and **was not reviewed by another round**: commits 715e04cb (RED) and 3e193b36.

With a `mix-blend-mode` descendant, the document element is an isolated group and paints into a buffer. The canvas background belongs in that group (`ViewPainter::PaintBoxDecorationBackground`, core/paint/view_painter.cc:170-188, pin), but the buffer covered only the element, so the canvas below a short `<html>` was lost. master has this too. On this branch it had also begun to show below a popover that covers the viewport, which used to enlarge the buffer. `paintLayerIsolated` now unites the buffer's extent with the view's background rect when the view has a background. The extent has no Blink analog: Blink's save layer has no bounds.

Checked against Chrome 159, all equal to within one colour step: with and without a popover, in frames, scrolled frames, scrollbar gutters, and `transform` or `opacity` on `<html>`. With `opacity` on `<html>` louis14 is one step off, also without blending, so that case is not in the test. For a scrolled main page only the canvas could be compared, because Chrome's screenshot leaves out the contents.

One page gets further from Chrome: `clip-path` on `<html>` does not clip the canvas background in louis14, on master too. With a blended descendant the small buffer used to hide most of that error (17600 px wrong, now 417600 at 800x600, the same as without blending).

## Files outside the ticket's list
Needed because the boxes hang off the document element's node and fragment:
- `render/render.go` (only the buffer extent in `paintLayerIsolated` and its comments), `render/view_painter.go`, `render/clip_paint_property_node.go`, `render/transform_paint_property_node.go`, `html/pseudo_element.go`
- `layout/layout_box_model_object.go`, `layout/layout_view.go`, `layout/engine.go` (only `shiftViewFixedBoxes` and its two calls)
- `layout/scrollable_overflow_calculator.go`, `layout/positioned_root.go`, `layout/out_of_flow_layout.go`, `layout/fragment_builder.go`, `layout/layout_input_node.go`, `css/css_properties.go`, `js/computed_style.go`

`shiftViewFixedBoxes` now also keeps a fixed popover in place when `<html>` has a `transform` and the page is scrolled, and a fixed box in a frame whose `<html>` is relatively positioned.

## Walks to the root
A box in the top layer has no layout parent, so a walk up `parent` ends there and not at the document element. Every such walk, and every `parent == nil` test, in `pkg/layout`, `pkg/render` and `pkg/js` was checked.
- Fixed: `DocumentElement()` (and so its callers in `layout_text.go`, `paint_layer_scrollable_area.go`, `selection_paint.go`, `scroll_into_view.go`), `layoutObjectFor`, `HoldsForLayoutView`, `shiftViewFixedBoxes`, `assignDOMIndices`.
- Not affected, because they use the DOM parent: `nodeDocument`, `IsDocumentElement`, `isInHiddenContents`, `hidesContents`.
- Not affected, because they stay inside the subtree or Blink also ends at the LayoutView: `AllowColumnPercentages`, the intrinsic-width walk in `paint_layer_scrollable_area.go`, the fragmentation walk in `out_of_flow_layout.go`, the text walks in `layout_text.go`, the ancestor walks in `paint_layer.go`, `offsetParent`, `scrollParent`, `isFixedToFrame`, and the `parent == nil` tests in `block_layout.go`, `table_painters.go` and `layout_input_node.go`.
- `layoutParentBox` (`render.go`) falls back to the DOM parent; perspective, the case where that would matter, is skipped for top-layer boxes.

## Not in this PR
- `dialog.showModal()` and the fullscreen API do not exist in louis14; only popovers enter the top layer. Light dismiss, invokers and focus are LOU-1532.
- `transition-behavior: allow-discrete` is not implemented, so a transition of `overlay` cannot hold an element in the top layer. That entry was taken out of the test scenario and is kept for its own ticket.
- A popover inside a closed `<details>` or `content-visibility: hidden` is painted, because louis14 implements neither kind of hiding. That is so on master too, but its `::backdrop` now covers the whole page as well.
- CSS `zoom` is not implemented, so it does not scale these boxes either.
- A fixed `<html>` with `width: fit-content` and auto margins is stretched to the viewport's width, with or without a popover.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
