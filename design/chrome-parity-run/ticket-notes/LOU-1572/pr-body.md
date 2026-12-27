Fixes LOU-1572. LOU-1568 (`<input type=range>`) needs it: a range is aligned by its border box.

## What was wrong

On a central baseline (upright vertical text) the block margins of an atomic inline without a baseline of its own were left out of the line: the box was centred without them, whether it is aligned by its margin box (an empty inline-block, a canvas), its content box (a button) or its border box. With `margin: 0 9px 0 4px` on a 20px box, the line in Chrome is 33px wide.

Chrome comparisons of the fix showed five errors in the same code:

- A box above the line's block-start was held at 0 (`max(…, 0)`, in lines and in ruby bases). Blink has no such limit.
- In a ruby base or annotation in `vertical-lr`, `vertical-align: <length>` moved the box toward line-under instead of line-over.
- That length was missing from the height of a ruby base's line.
- A `display: inline` button was not aligned by its baseline, because the code asked for the box's `display` first.
- Half of a size was not a LayoutUnit division.

## The change

`atomicInlineBaselineMetrics` is now a port of `LogicalBoxFragment::BaselineMetrics` (core/layout/logical_box_fragment.cc:14-83 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b; the same lines at feb46ee808abee961e9321277b70b55697d3f8ad, Chrome 159). Both the line's height and the box's place come from it, as in `LogicalLineBuilder::PlaceLayoutResult` (inline/logical_line_builder.cc:506-528 @ a9f50e52). The length in ruby lines follows `InlineLayoutStateStack::ApplyBaselineShift` (inline/inline_box_state.cc:1306-1314, :1349-1352 @ a9f50e52), and its direction in flipped lines follows `FragmentItemsBuilder::ConvertToPhysical` (inline/fragment_items_builder.cc:377-419 @ a9f50e52).

## Tests

`TestAtomicInlineMarginsAroundBaseline`: 75 cases with Chrome 159's numbers. 59 fail before the change; the other 16 are guards.

Generated cases, each compared with Chrome 159 before and after the change:

| Set | Cases | Right before and after | Fixed | Still wrong | Newly wrong |
|---|---|---|---|---|---|
| Boxes, margins and alignments in one line | 1632 | 1118 | 356 | 158 | 0 |
| Buttons, scrollbars, borders and padding | 2448 | 2118 | 304 | 26 | 0 |
| Ruby bases and annotations | 1224 | 919 | 194 | 111 | 0 |
| Ruby, `vertical-align` with negative margins | 1440 | 810 | 249 | 373 | 8 |
| Form controls with `display: inline` | 972 | 400 | 225 | 345 | 2 |

The 10 newly wrong cases were right only because two errors cancelled out:

- **8 ruby annotations**, in `vertical-lr` and `vertical-rl`, each with and without text after the ruby: `vertical-align: top; margin: 0 0 -30px -30px` and `vertical-align: bottom; margin: -30px -30px 0 0`. The line is 30px in Chrome, 38px and 37px here. `vertical-align: top` and `bottom` are not applied in annotations at all; that is a separate gap.
- **2 `<select style="display:inline">`** without text beside them: `vertical-lr` with `margin: 0 0 -4px -7px` and `vertical-rl` with `margin: -3px -6px 0 0`. The line is 20px in Chrome, 13px and 14px here. Chrome's select exports a baseline of its own, ours does not; also a separate gap.

Most of the "still wrong" cases have causes outside this change: the border-box edge of radio buttons and ranges (ranges are LOU-1568), `vertical-align` keywords in ruby, baselines of `<select>` and text inputs, and a horizontal box narrower than its scrollbar.

## Gate

Head 632faa5b8, merge-base 7e7d0ed43. Exit 0 in all four groups, no new failure and none fixed:

1. css-writing-modes, css-inline, css-ruby, css-display, css-lists
2. css-text, css-text-decor, css-fonts, css-pseudo
3. css-flexbox, css-ui, css-align, css-tables, css-sizing, css-values
4. css2, css-grid, css-overflow, css-backgrounds, css-images, css-contain

html/rendering was not swept: there is no baseline for it. No WPT test in these sections covers the fixed cases, so the fix rests on the Chrome comparison above. `./pkg/layout`, `./pkg/js`, `./pkg/render`, `./pkg/css`, `./pkg/html` and `./pkg/text` pass.

## Review

One round of `/code-review high` on 632faa5b8. It led to no code change:

- Two findings are the 10 newly wrong cases listed above.
- Two are real but older, with the same numbers before and after this change: in a ruby base, `vertical-align: super`, `sub`, `text-top`, `text-bottom` and `middle` are not applied as in Chrome, and an inline-block in a top-aligned span is placed too low (37px instead of 5px).
- One is refuted: a top-aligned box in a ruby inside a superscript is where Chrome 159 puts it.
- One is a leftover duplicate: `ApplyBaselineShift` (inline_box_state.go:592) could call the new `verticalAlignLengthShift`. That file belongs to parallel work, so it is left for a follow-up.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
