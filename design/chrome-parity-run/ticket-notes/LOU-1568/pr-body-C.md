`<input type=range>` was laid out as a text field. It now has Chrome's size, min-content size and shadow tree, and the WPT test `css-sizing/range-percent-intrinsic-size-1.html` passes. Ticket: LOU-1568.

This is the first of the parts that #828 is split into. It holds the range input and only the general fixes that the range input needs. The rest of the flex and grid work stays on the branch of #828 for a later PR.

Blink citations are at `a9f50e522efa9005e6ec765a9a785c74f5c2c86b`; Chrome numbers are from Chrome 159.

## What changed

**The slider** (Blink's `RangeInputType`)
- It is a flex container whatever its computed display, with container, track and thumb in its user-agent shadow tree (`range_input_type.cc:273-296`, `html.css:843-899`).
- It is 129px wide (`SliderIntrinsicInlineSize`, `layout_box.cc:302-305`) and 16px high from its thumb (`LayoutTheme::AdjustSliderThumbSize`, `layout_theme.cc:582-598`), and has no baseline (`flex_layout_algorithm.cc:2030-2034`).
- Under a percentage width its min-content size is zero (`ContentMinimumInlineSize`, `block_node.cc:269-315`).
- It is no longer a replaced box, so it stretches as a flex or grid item.
- A range that `contain: size`, `container-type: size` or `content-visibility: hidden` contains has no automatic minimum in a flex container (`ShouldApplyAutoMinSize`, `flex_layout_algorithm.cc:422-440`). Blink's rule is for every item. Here it is for ranges only, because for all items it breaks 24 comparison cases that have an `aspect-ratio`; the general rule comes with the flex and grid part.

**General fixes that a range as an item needs**
- A grid item's stretched or shrink-to-fit inline size leaves out its margins, and its percentage margins, as `getComputedStyle` reports them, are those of its grid area.
- A percentage min or max inline size counts as none when a box contributes to its container's size.
- A flex item's minimum main size resolves in the same space as its maximum, also with a percentage in `calc()`, `min()`, `max()` or `clamp()` (`flex_layout_algorithm.cc:1149-1157`). Before, only a contribution that counted such a minimum by mistake gave the item its size. One case keeps the old behaviour until the flex and grid part: an orthogonal item in a column of automatic height, whose percentage Blink takes of the viewport's height.
- A flex container under size containment has its contain-intrinsic block size (`length_utils.cc:1943-1947`).
- A form control in a disabled fieldset takes no focus from `select()`.
- `::before` and `::after` are blockified by their element's computed display, not by the box the element makes.

The message of commit `1d89ea06` has one of these the wrong way round: it says a percentage `max-width` resolves in a contribution. It does not, as described here.

## Comparison with master
Generated boxes, laid out by master (`b5b5417e`), by this branch (`708c2c57`) and by Chrome 159. "Broken" is right on master and wrong here.

| | cases | right on both | fixed | broken | wrong on both |
|---|---|---|---|---|---|
| range in flex | 4,608 | 0 | 3,616 | **0** | 992 |
| range in grid | 3,840 | 0 | 1,702 | **0** | 2,138 |
| range or box beside a taller item, in a row inside a column, beside a padded canvas | 2,704 | 1,144 | 1,144 | **0** | 416 |
| other boxes in flex | 61,962 | 35,317 | 3,969 | **0** | 22,676 |
| other boxes in grid | 38,208 | 22,270 | 3,048 | **0** | 12,890 |
| `stretch` on grid items | 1,080 | 393 | 240 | **0** | 447 |
| cases from the last review of #828 | 103 | 48 | 33 | **0** | 22 |
| blocks and controls | 4,895 | 1,050 | 15 | **0** | 3,830 |
| math functions with a percentage as limits of flex items | 11,088 | 6,313 | 3,466 | **0** | 1,309 |
| `overflow` of ranges, boxes and controls | 6,500 | 3,544 | 1,182 | **0** | 1,774 |
| older errors from review round 1 | 6 | 0 | 0 | **0** | 6 |
| **total** | **134,994** | **70,079** | **18,415** | **0** | **46,500** |

## Still wrong until the flex and grid part
The size or place that the container gives the range is wrong here. Plain boxes in the same place have the same errors, and all of these cases are wrong on master.
- 992 of 4,608 flex cases: mostly lines that do not get the final height of a container that has size containment or `min-height`.
- 2,138 of 3,840 grid cases: percentage heights with block margins, `contain-intrinsic-height`, contained grids.
- 416 of the 2,704 cases with a sibling or an outer column: `height: 50%` in a row of automatic height, and the wrapping line again.
- A box that `container-type: size` or `content-visibility: hidden` contains keeps the height of its contents: 16px for a range, 0 in Chrome.

## Tests
- New tests for the box, thumb, computed style and shadow tree of a range, and for the general fixes with plain boxes. All numbers were measured in Chrome 159.
- `TestFlexRowItemsInFinalBlockSize` of #828 is not here. It tests the flex line sizes that move to the flex and grid part, and goes there whole.
- `go test` passes for `pkg/css`, `pkg/html`, `pkg/js`, `pkg/layout`, `pkg/render` and `pkg/resource`.
- `range-percent-intrinsic-size-2` and `-2a` fail as before; Chrome fails them too.

## Gate
Head `708c2c57`, merge-base `b5b5417e`: four groups, all exit 0, no new failure in 30 sections, `css-sizing/range-percent-intrinsic-size-1.html` fixed.
1. css-writing-modes, css-sizing, css-position, css-align, css-pseudo, css-display, css-ruby
2. css-flexbox, css-ui, css-overflow, css-backgrounds, css-lists, css-box, css-text
3. css-transforms, css-contain, css-grid, css-color, css2, css-logical, css-inline, css-text-decor
4. css-multicol, css-images, css-tables, css-values, selectors, css-break, css-cascade, mediaqueries

## Follow-ups
For the flex and grid part:
- Lines get their final cross size before items are stretched and aligned; `TestFlexRowItemsInFinalBlockSize`.
- No automatic minimum for any contained flex item. `TestSizeContainedMulticolEntryPoints` then expects 10px, not 40px.
- Percentages of a grid item resolve against its whole area, after `stretch` is a length type of its own (LOU-1351).
- The findings of the last review of #828: one percentage base for height, min-height and max-height of an item; `height: stretch` beside a taller item in a wrapping or contained row; keyword limits of a row inside a column; a padded canvas in a row with `min-height: min-content`.
- Found by the reviews of this PR, all wrong on master too: an orthogonal grid item is squeezed to a definite grid height; a contained block ignores its `contain-intrinsic-size` height as a grid or flex item; a percentage minimum of an orthogonal item in a column of automatic height; the cross-size limits of a column item that is not stretched ignore a percentage in a math function; a flex item with auto cross margins that is larger than its line sticks out at its start.
- `HasSizeContainment` covers `container-type` and `content-visibility: hidden`; `contain-intrinsic-height` on grid and block containers.

For the `stretch` part (LOU-1351): `width: stretch` ignores margins.

Other:
- `appearance: slider-vertical` makes a horizontal slider (129x16, Chrome 129x129).
- The text colour of an enabled range is `#101010` from `html.css:858`. Chrome on Linux has `#9d968e` from `linux.css:45`.
- The fixed part of a `calc()` padding or margin with a percentage is lost in a shrink-to-fit container's size.
- Drawing: the track's fill and accent colour, author backgrounds and borders of a range. Track and thumb have plain backgrounds now.
- `input.value` of a range is not sanitised, and a value set by script becomes its own step base (`pkg/js/dom.go`).
- A `datalist` is not hidden by the user-agent style sheet; `:disabled` and `:enabled` ignore fieldsets.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
