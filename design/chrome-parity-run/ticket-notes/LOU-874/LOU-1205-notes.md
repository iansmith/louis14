# LOU-1205: empty inline with a paint layer gets no box fragment (notes only, no code)

Blink opened at the pin `a9f50e522efa9005e6ec765a9a785c74f5c2c86b` ("pin") and at Chrome 159
`feb46ee808abee961e9321277b70b55697d3f8ad` ("159"). Paths are under `third_party/blink/renderer/core/layout/`.
`inline/` line numbers were found by grep and read on 2026-12-23; re-check before citing in code.

## What Blink does for a line with only out-of-flow items

1. `LineBreaker::NextLine` marks the line empty when `ShouldCreateLineBox(item_results)` is false:
   `line_info->SetIsEmptyLine()`, inline/line_breaker.cc:972 @ pin, :987 @ 159 (:911 / :915 is the parallel-flow case).
   The line and its item results still go on to `CreateLine`.
2. `box_states_->SetIsEmptyLine(...)`: inline/logical_line_builder.cc:126 @ pin, :133 @ 159.
3. `OnOpenTag` still sets `needs_box_fragment = item.ShouldCreateBoxFragment()` and adds a placeholder:
   inline/inline_box_state.cc:385-387 @ pin, :374 @ 159. For an empty line the placeholder has block offset and
   block size 0 (`if (!is_empty_line_)`, :514 @ pin, :506 @ 159): no font height, no border or padding.
4. `ShouldCreateBoxFragment` is true for `HasSelfPaintingLayer() || CanContainAbsolutePositionObjects()`, box
   decoration, padding or margin, paint or layout containment, and more: layout_inline.cc:179-227 @ pin, :185 on @ 159.
   So `position: relative`, `opacity` and `will-change` spans all get one.
5. `PlaceOutOfFlowObjects` gives the static position with an empty `FontHeight()`: inline/inline_layout_algorithm.cc:760
   (called :520, metrics :768) @ pin, :769 (called :529, metrics :777) @ 159. Inline-level: the item's inline offset, block offset 0.
   Block-level: start of the "next" line, moved down only after in-flow content (none here).
6. `ApplyRelativePositioning`, then `CreateBoxFragments` (:558 @ pin, :567 @ 159). Both come BEFORE the empty-line exit
   (:572 @ pin, :581 @ 159), so the inline's box fragments exist, with zero block size.
7. `Layout` ends with `SetIsSelfCollapsing()` and `SetIsEmptyLineBox()` (:1487-1492 @ pin, :1500-1505 @ 159). Block size
   is 0 and no BFC block offset is set, so margins collapse through the line.
8. Users of `IsEmptyLineBox()`:
   - baselines skip it: block_layout_algorithm.cc:3701 @ pin
   - it does not count for widows: block_layout_algorithm.cc:3253 @ pin
   - an inline's END rect does not move to a later empty line, but an empty line can be its START:
     inline/inline_containing_block_utils.cc:105 @ pin, :124 @ 159
   - also fragment_builder.cc:490 and inline/fragment_items.cc:337 @ pin (not read in full)

So Blink keeps the line, with zero height, and its inline boxes produce fragments. The abspos child's containing block is the span's
zero-height rect at the line's position.

## What louis14 does

- `layoutInlineChildren` (pkg/layout/inline_layout.go:766-787): when `lineHasOnlyOutOfFlow` is true it records the OOF candidates,
  places floats and continues. No line box, no inline boxes.
- `OutOfFlowLayoutPart.LayoutCandidates` (pkg/layout/out_of_flow_layout.go:246-265): `inlineContainingBlockPart` finds no fragments,
  so it clears `InlineContainer` and an enclosing containing block resolves the box. Reduced case: y 0, should be 300.
- `ComputeInlineContainerGeometry` (inline_containing_block.go) only needs a line-box fragment; `addLine` takes an empty-line flag.
- The code comment "matches Blink's behavior where a trailing line ... collapses away" is right about size, wrong about the box.

## Direction (to confirm when the ticket starts)

Emit an empty line box (block size 0, `IsEmptyLineBox`) with zero-height boxes for the inlines that should have a fragment. Then check each
reader of line boxes: baselines, margin collapsing and self-collapsing blocks, line counts (orphans, widows, line-clamp), scrollable overflow,
paint, `getClientRects`. The fallback in `LayoutCandidates` should then be unreachable for this case; check before removing it.
Files: inline_layout.go, out_of_flow_layout.go, probably the fragment type and block_layout.go. All need the orchestrator's go-ahead.

## RED tests I would write

1. `<div style="height:300px"></div><span style="position:relative"><a style="position:absolute;top:0"></a></span>`: `a` at y 300 (now 0).
   This is `css-inline/empty-span-scroll` reduced.
2. The same span nested in an outer inline, between block-in-inline siblings: `a` at the line's y.
3. `top:0; left:0` after a `text-indent` or in `text-align: center`: the inline offset is the empty span's.
4. An empty inline with `opacity` or `will-change: opacity` holding only an abspos child gets one box fragment of zero height, and the child
   paints inside its layer (`css-will-change/will-change-stacking-context-opacity-2`).
5. Guards, green before and after: the line adds no height; the inline-block baseline still comes from the last non-empty line; margins
   collapse through a block holding only such a line; a trailing `<br><span abspos>` adds no line; `wpt-css2/linebox/empty-inline-002`.
6. A span whose first line is empty and later line is not (START may be the empty line), and the reverse (END is not).

WPT: `css-inline/empty-span-scroll`, `css-will-change/will-change-stacking-context-opacity-2`. Gate: css-inline, css-will-change, css-position,
css2, css-display, css-multicol, css-break, css-text, css-overflow.
