## What was wrong

A box that takes its inline or block size from its `aspect-ratio` has an automatic minimum size: it is not smaller than its content along that axis, unless its min size is set or it scrolls there ([css-sizing-4 #aspect-ratio-minimum](https://drafts.csswg.org/css-sizing-4/#aspect-ratio-minimum)). louis14 gave such a box the ratio's size alone, so `aspect-ratio: 1; width: 5px` around 20px of content was 5x5 where Chrome 159 makes it 5x20.

## Blink reference

`core/layout` @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b (Chrome 159 is feb46ee808abee961e9321277b70b55697d3f8ad; same code, shifted lines):

- inline: `apply_automatic_min_size`, length_utils.cc:572-590
- block: `ComputeBlockSizeForFragmentInternal`, length_utils.cc:845-896; a size the parent fixes comes first, `ComputeBlockSizeForFragment`, :909-916
- out-of-flow inline: `ComputeOofInlineDimensions`, absolute_utils.cc:679-694
- broken over fragmentainers: block_layout_algorithm.cc:1401-1407, and the known-to-fit probe fragmentation_utils.cc:466-486
- flex main size: `MainAxisContentExtent`, flex/flex_layout_algorithm.cc:338-373
- omitted flex-basis: css/properties/shorthands/shorthands_custom.cc; new formatting context: `LayoutBlockFlow::CreatesNewFormattingContext`, layout_block_flow_hot.cc:18-31

## What changed

- `CalculateInitialFragmentGeometry` resolves the inline minimum and marks a geometry whose block size is the ratio's (`hasAutomaticMinBlockSize`). The size before layout stays the ratio's; the final size grows to the content. `min-content`, `max-content` and `fit-content` limits of a ratio box name the ratio's size in the block axis and the content's in the inline axis. A block size the parent fixes (a stretched or flexed item) is kept.
- The content counts floats, an end margin trapped by the minimum, and all edges of the box, also when it is broken over columns (`finishFragmentation`, `maxBlockSizeForFragment`).
- Contained boxes (`contain: size`, `container-type`, `content-visibility`) take the minimum from their contain-intrinsic size.
- Flex containers with a ratio size their main size and line cross size from the content before clamping. Flex items get the ratio's minimum in rows and columns. Grid items with a ratio take the grid's stretch or give way to the ratio as in Blink, and clamp max before min.
- **`flex: 1` has basis `0%`, not `0`** (`expandFlexProperty`): in a column of indefinite height the item is then sized by its content.
- **`overflow: clip` does not make a new formatting context** (`createsFormattingContext` asks `IsScrollContainer()`): floats and margins pass through such a box.

## Existing tests with a changed expectation

Both expected this bug. Each has a new `min-width: 0` twin that keeps the old number.

- `TestCalculateInitialFragmentGeometry_MayApplyAspectRatio_LOU504`: the ratio's 50px around an 80px child is 80 in Chrome 159 (two cases).
- `TestMinMax_PercentHeightAspectRatioAgainstDefiniteZeroBase`: 0 around a 50px child is 50 in Chrome 159 (length_utils.cc:428-433).

## Tests

- `TestAspectRatioAutomaticMinSize` (64), `TestAspectRatioAutomaticMinSizeFragmented` (18), `TestAspectRatioAutomaticMinSizeAround` (42), `TestFlexShorthandOmittedBasis` (6), `TestFlexBasisOmittedInColumn` (5), `TestOverflowClip_NoNewFormattingContext` (7). The sizes were measured in Chrome 159. On master's sources 91 of the new and changed cases fail; the others are guards.
- `./pkg/layout`, `./pkg/css`, `./pkg/js` and `./pkg/html` pass.

**Gate** at head 4f152fb3c, merge-base c1a2a722c, exit 0 in all four groups, no new failure and none fixed: css-sizing, css-position, css-align, css-writing-modes, css-cascade / css-flexbox, css-ui, css-overflow, css-display, css-tables / css-grid, css-contain, css2, mediaqueries / css-multicol, css-images, css-break, css-values, css-pseudo. (There is no css-page section in the test data.)

## Review

Three rounds of `/code-review high`. The commits d020508b5 and 4f152fb3c came after the third and were not reviewed again: they fix six of its seven findings, plus `flex: 1` and the implicit grid stretch, found with random pages. The seventh, a duplicated containment lookup, is a follow-up in files outside this change. One claim of an earlier round was refuted by measurement: a fragmented ratio fieldset does not miss its minimum.

## Comparison with Chrome 159 over generated pages

| Pages | Equal before and now | Newly equal | Still differ | Newly wrong |
|---|---|---|---|---|
| 16,416 (18 layout contexts, 3 writing modes, sizes, limits, overflow, box-sizing, 3 kinds of content) | 9,640 | **6,099** | 677 | 0 |
| 1,764 (floats, end margins, edges; 1,721 equal now) | | | 43, all without a ratio | 0 |
| 18,000 random pages with ratios | 12,663 | 4,019 | 1,317 | 1 |
| 6,000 random pages without a ratio | 5,505 | 53 | 442 | 0 |
| 16 subgrid pages (`computeGridGeometryWithSubgrids`) | | all 16 equal | 0 | 0 |

The one newly wrong page has `width: fit-content(12px)`, which louis14 accepts and Chrome 159 does not.

The 677, all wrong before too and none made by this PR's code. 24 of them moved from one wrong size to another (14 column flex items, 10 grid items); the others give the size they gave before.

| Cases | Where | Cause |
|---|---|---|
| 380 | tables with a ratio | `table_layout.go` sizes a ratio table on its own |
| 124 | stretched grid items | vertical items; percentage-sized content |
| 58 + 12 | column flex items | `min-height: min-content` in the main axis is not the ratio's; size containment; percentage height of vertical items |
| 24 + 18 | row flex items | `max-height: min-content` with a width; percentage-sized content of vertical items |
| 29 | broken boxes | not a difference: Chrome's `getBoundingClientRect` is the union over the columns, the probe reads the first fragment |
| 16 | all block-level contexts | `max-height: 10px` is not transferred to a stretching inline size (LOU-827) |
| 16 | vertical multicol, `border-box` with padding | `multicol_layout.go` makes the columns 0 high where the ratio leaves no content box |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
