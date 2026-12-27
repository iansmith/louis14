**Not ready to merge.** The last review found cases that are right on master and wrong here; see "Open" below.

`<input type=range>` was laid out as a text field. It now has Chrome's size, min-content size and shadow tree. Ticket: LOU-1568.

## What changed

**The slider** (Blink's `RangeInputType`)
- It is a flex container whatever its computed display, with container, track and thumb in its user-agent shadow tree (`range_input_type.cc:273-296 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b`, `html.css:843-899 @ a9f50e52`).
- It is 129px wide (`SliderIntrinsicInlineSize`, `layout_box.cc:302-305 @ a9f50e52`, `:307-310 @ feb46ee808abee961e9321277b70b55697d3f8ad`) and 16px high from its thumb (`LayoutTheme::AdjustSliderThumbSize`, `layout_theme.cc:582-598 @ a9f50e52`).
- Under a percentage width its min-content size is zero (`ContentMinimumInlineSize`, `block_node.cc:269-315 @ a9f50e52`, `:271-317 @ feb46ee8`).
- Track and thumb show with plain backgrounds. Drawing them as Chrome's theme does is a follow-up.

**Gaps in every box that the slider exposed**
- A grid item's stretched or shrink-to-fit inline size now leaves out its margins.
- A percentage min or max inline size no longer resolves when an item contributes to its container's size.
- A flex container under size containment has its contain-intrinsic block size.
- A flex item that `contain`, `container-type` or `content-visibility: hidden` contains has no automatic minimum from its contents, and a content keyword in its block limits names its contain-intrinsic size, 0 without one (`FlexLayoutAlgorithm::ShouldApplyAutoMinSize`, `flex_layout_algorithm.cc:422-441 @ a9f50e52`; `ComputedStyle::EffectiveContainment`, `computed_style.h:1674-1701 @ a9f50e52`).
- `min-height: min-content` on an item of a column is the size of its content, not the automatic minimum. Keyword cross limits of an item with an aspect ratio go through the ratio.
- Math percentages count in a flex item's minimum.
- Percentage block sizes of a grid item, `min-height` and `max-height` included, resolve against its whole grid area. The margins were taken off, and an item that does not stretch ignored the area for its limits (`GridLayoutAlgorithm::CreateConstraintSpace`, `grid_layout_algorithm.cc:1395 @ a9f50e52`, `:1442 @ feb46ee8`).
- Flex layout follows the order of `FlexLayoutAlgorithm::LayoutInternal` (`flex_layout_algorithm.cc @ a9f50e52`): lines get their final cross size, and `align-content` its space, before the items are stretched, limited and aligned in them. Before, a row with `min-height`, or under size containment, used the height of its contents.
- `space-around` and `space-evenly` without free space, `unsafe center` and `wrap-reverse` start lines and items where Blink does.
- A grid item's percentage margins, as `getComputedStyle` reports them, are the ones the grid resolved against the item's area.
- A form control in a disabled fieldset takes no focus from `select()`, except in the fieldset's first legend.
- `::before` and `::after` are blockified by their element's computed display, not by the box the element makes.

## Tests
- WPT fixed: `css-sizing/range-percent-intrinsic-size-1.html`.
- Generated pages against Chrome 159: 245 of 259 range cases match (0 before), and 631 of 670 plain-box cases.
- One older expectation changed: `TestSizeContainedMulticolEntryPoints` wanted 40px for a `contain: size` flex item. Chrome 159 has 10px. The 40px is still tested with `contain: inline-size` and with `min-width: min-content`.
- The second RED commit corrects some expectations of the first (the `appearance:none` value and the origins of block-level ranges), re-measured in Chrome 159.

The 14 range cases that still differ: the `stretch` keyword ignoring margins, zoom, `display:contents`, a popover, `appearance:slider-vertical`, and overflow cases where headless Chrome reserves no scrollbar space.

### Comparison with master
Generated boxes, laid out by the merge-base `59a7823c`, by this branch at `28f1d17f` and by Chrome 159. They cover rows, columns, wrapped lines, vertical writing modes, rtl, percentage and keyword sizes, aspect ratios and contained boxes, with plain boxes and with ranges.

| | cases | right on both | fixed | broken | still different |
|---|---|---|---|---|---|
| flex | 66,570 | 35,279 | 21,769 | **0** | 9,522 |
| grid | 42,048 | 22,254 | 9,140 | **0** | 10,654 |
| block and controls | 4,895 | 1,050 | 711 | **0** | 3,134 |

The cases still different are wrong on master too. Most are boxes that `container-type: size` contains and layout does not treat as contained, `contain-intrinsic-height` on grid and block containers, and `stretch`. All range cases of these pages in flex containers match. In grids 734 of 3,840 do not, and plain blocks in the same place are wrong in the same way.

### Known to be worse than master: `stretch` on grid items with block margins
38 generated cases are right on master and wrong on this branch. All are grid items with margins in the block axis and `stretch` or `-webkit-fill-available` as `height`, `min-height` or `max-height`:

```html
<div style="display:grid;grid-template-rows:60px"><div style="margin:5px 0 0;height:stretch"></div></div>
```

The item's height is 55px in Chrome 159, 55px on master and 60px here. The parser stores these keywords as `100%`, and a grid item's percentages now resolve against its whole area, as in Chrome. The cases come from a separate page of 1,080 `stretch`, `-webkit-fill-available` and `100%` cases, of which this branch fixes 331; they are not in the table above.

In flex containers, 112 cases of the pages above with `100%` or `stretch` were right at an earlier head of this branch (`830e560e`) and have master's wrong value again.

Both need `stretch` as a length type of its own, which gets its own ticket.

### Open: found by the last review
Checked against Chrome 159, master (`59a7823c`) and the earlier head `830e560e`. The table above has no such cases: its pages have no taller item in the same line, no row that is itself an item of a column, and no canvas with padding.

| Case | Chrome | master | `830e560e` | here |
|---|---|---|---|---|
| Item with `height:50%;max-height:100%` beside a 60px item in an auto-height row | 10 | 10 | 10 | 30 |
| Item with `height:stretch` beside a 60px item in a wrapping row, or in a row with `contain:size;min-height:100px` | 60, 100 | 60, 100 | 60, 100 | 10, 10 |
| Row with `max-height:min-content` as an item of a column, its own item `height:50%` | 10 | 10 | 10 | 5 |
| Row `height:100px;min-height:min-content` with a canvas that has `padding:4px` | 100 | 100 | 100 | 108 |
| Range with `content-visibility:hidden` or `container-type:size` in a 70px row: width | 70 | 70 | 129 | 129 |

The first three also give a range input or its container a wrong size.

## Gate
Head `28f1d17f`, merge-base `59a7823c`. Four groups, all exit 0, no new failures, one test fixed:
1. css-writing-modes, css-sizing, css-position, css-align, css-pseudo, css-display, css-ruby
2. css-flexbox, css-ui, css-overflow, css-backgrounds, css-lists, css-box, css-text
3. css-transforms, css-contain, css-grid, css-color, css2, css-logical, css-inline, css-text-decor
4. css-multicol, css-images, css-tables, css-values, selectors, css-break, css-cascade, mediaqueries

`go test` passes for `pkg/css`, `pkg/html`, `pkg/js`, `pkg/layout`, `pkg/render` and `pkg/resource`.

## Review
Before the rebase, three rounds of `/code-review high`; after it, four more, the last one on `830e560e..28f1d17f`. The findings of the earlier rounds that this branch caused are fixed. The last round's are listed under "Open" and are not fixed.

Not changed here, wrong on master too:
- The track's fill and accent colour, author backgrounds and borders of a range, and the white box behind the slider on a coloured page. Drawing is a follow-up; master painted a larger white box with a border there.
- `input.value` of a range is not sanitised, and a value set by script becomes its own step base (`pkg/js/dom.go`).
- A `datalist` is not hidden by the user-agent style sheet.
- `:disabled` and `:enabled` ignore fieldsets.
- Grid items: an aspect ratio with a percentage `max-height`, and percentage heights in a row of 0px.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
