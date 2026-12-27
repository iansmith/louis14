# `stretch` and `-webkit-fill-available` need a length type of their own

**Problem.** `normalizeVendorPrefixedValue` (`pkg/css/style.go:2484`) stores `stretch`, `-webkit-fill-available`, `-moz-available` and `-webkit-stretch` as `100%`. The two are different in three ways: `stretch` leaves out the box's margins, it is the border-box size whatever `box-sizing` is, and it needs an available size, where `100%` needs a percentage base.

**Blink** (@ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). `StyleBuilderConverter::ConvertLengthSizing` keeps the keyword as `Length::Stretch()` (`style_builder_converter.cc:2144-2146`). `ResolveInlineLengthInternal` (`length_utils.cc:46-65`) and `ResolveBlockLengthInternal` (`length_utils.cc:178-199`) take the available size less the margins. With an indefinite available size a block size is the content size, and a limit does not apply.

**Start with this test.** `~/.claude/ticket-LOU-1568/stretch-grid.html`: 1,080 grid items with `stretch`, `-webkit-fill-available` or `100%`. Beside it: Chrome 159's result (`stretch-grid.chrome159.html`), master 59a7823c (`.master.txt`), #828 at 28f1d17f (`.head.txt`), the comparison (`.compare.txt`), the layout runner (`.runner_test.go.txt`, copy it into `pkg/layout` as a `_test.go`, set `R4_PAGE` and `R4_OUT`) and the comparing script (`.cmp.py`).

- 38 cases are right on master 59a7823c and wrong since #828: grid items with block-axis margins and one of these keywords as height, min-height or max-height. `<div style="display:grid;grid-template-rows:60px"><div style="margin:5px 0 0;height:stretch">`: Chrome 55, master 55, #828 60. Select them with `grep -F '| ok | 0' stretch-grid.compare.txt`.
- 356 more cases of the page are wrong on both.

**Other cases it fixes**
- Range input with `width:stretch` in a shrink-to-fit container: Chrome a 129px slider in a 133px container, here 4px.
- `max-height:stretch` on a grid item with margins: Chrome 60, master 200, #828 70.
- Flex: 112 generated cases with `100%` or `stretch`.

- Flex, right on master and wrong on #828 at 28f1d17f: `<div style="display:flex;flex-wrap:wrap;width:200px"><div style="height:60px;width:20px"></div><div style="height:stretch"><p style="width:30px;height:10px;margin:0"></p></div></div>`: Chrome 60, master 60, #828 10. With `min-height:100px;contain:size` instead of the wrapping: 100, 100, 10. In `review4.html`, keys starting with `2`.

**Then also**
- `lineIsPercentageBase` in `pkg/layout/flex_layout.go` tells `100%` from other percentages only because of this alias; it can go.
- `TestFlexLayout_RowMaxHeightClampsLineForPercentResolution` expects the alias's result; Chrome gives 9999.
- In rows with an auto height `100%` is indefinite in Chrome. It is not here, for the same reason.

**Risk.** Every box with one of these keywords or `100%` is reached. Gate css-sizing, css-flexbox, css-grid, css-position, css-tables, css-writing-modes, css-align, css-contain, css-images, css-multicol, css-ui.
