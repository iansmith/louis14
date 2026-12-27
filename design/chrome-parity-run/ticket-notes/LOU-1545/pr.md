An inline box was as high as its line when the line was higher than its font, so its background, border and outline were too: 24px and not 12px for 12px Ahem at `line-height: 2`. The background of `::first-line` had the same height. They are now as high as the font, plus borders and padding, and sit on the baseline.

Blink: `InlineLayoutStateStack::AddBoxFragmentPlaceholder` (core/layout/inline/inline_box_state.cc:503-544) for inline boxes, `InlineBoxFragmentPainterBase` (core/paint/inline_box_fragment_painter.cc:244-262) for the `::first-line` box, both @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

- **Lines** (`createLineBoxEx`): the choice between the font's height and the line's (`spanFontBox`, from 08b6fc83d, LOU-897) is gone.
- **Ruby bases** (`emitInlineBox`): the same, with the `boxBandTop` and `boxBandHeight` fields that carried the line's height.
- **`::first-line`:** its background no longer reaches the inline boxes on the line, which do not inherit it (`LayoutObject::FirstLineStyleWithoutFallback`, core/layout/layout_object.cc:4384-4407 @ the same SHA). A box higher than the line's own font painted it a second time.
- **`background: inherit` under `::first-line`:** a box that declares it does take the background of its parent's first-line style. Blink resolves the box's style again against that style (`kPseudoIdFirstLineInherited`, core/dom/element.cc:11252-11265 and core/layout/layout_object.cc:4389-4408 @ the same SHA). Here `Style.InheritsExplicitly` reads the keyword that the cascade recorded, and `resolvePseudoInheritKeyword` now records it for pseudo-elements too. An animated background stays as it is.

Two things were as high as the line too, and WPT compares them with inline boxes, so they change here as well:

- **`::highlight()` and `::target-text` backgrounds** (`backgroundRect`): now as high as their text, and they no longer reach over a soft line break. Only `::selection` uses the line's height in Blink (`PaintHighlightOverlays`, core/paint/highlight_painter.cc @ the same SHA).
- **The caret in a text** (`caretAtTextOffset`): now as high as its text, or as the next text for a block or underscore caret before one (`cursor_block_size`, core/layout/inline/caret_rect.cc:101, :134 and :189 @ the same SHA). It took its height from the inline box around the text, or from the block at `line-height: normal`. This is the fix LOU-960 describes.

## Compared with Chrome 159

54 small boxes, compared pixel by pixel: line heights 0 to 3 and `normal`, all writing modes, borders, padding, outlines, nested and larger or smaller fonts, ruby, `::first-line`, `::first-letter`. Exact on master: 12. Exact here: 51. The other three have the right height and differ in width:

- 2 in `font-family: serif`, where Chrome here uses another font than louis14
- 1 is a span inside `<rt>`: Chrome's box is as wide as the annotation's column, louis14's as wide as the text. Not changed here.

## Tests

The first RED commit has 17 cases with Chrome 159's rectangles, the second has 9 for `background: inherit`: 5 of them were red, and 4 guard what must not change (a parent with no background or `background: none`, an animated box). 18 small boxes with `background: inherit` match Chrome pixel by pixel.

The first commit also changes one case of `TestInlineBackgroundFragment_HeightFromFontMetrics`, which asserted that the box grows to the line at `line-height: 2em`. That is the bug; the case now asserts the font's height.

`TestHighlightRangeRect_OnlySelectionIsAsHighAsTheLine` has 4 cases for each of the three highlight kinds, over a partial range: a higher line, a lower line, vertical-lr and a soft line break.

`TestFrameCaret_BlockSizeIsTheTexts` has 12 carets at Chrome 159's places; 9 were red. It replaces the five `TestCaretBlockExtent_*` unit tests, which called the removed function and locked the old rule "until LOU-960". Their scenarios are kept, through the real path, now with the text's own height:

| Old test | Cases now |
|---|---|
| `UsesSiblingBackgroundFragment` | bar in a box with a background; block in a box with a border |
| `NoSiblingBackgroundFallsBackToOwnBox` | in a higher line, in a lower line (no box around the text) |
| `LineHeightNormalFallsBackToBlockAncestor` | bar, block, underscore at normal line height; vertical-rl, vertical-lr |
| `ExplicitLineHeightDoesNotUseBlockAncestor` | in a higher line, in a lower line |
| `NilBox` | with no text after it: the next box is nil. The caret's own box is checked for nil before use, and no caret function takes a box any more |

`scripts/wpt-gate.py` at 6f80e1184, merge-base 7e7d0ed43, passes on 22 sections: css2, css-ui, css-values, css-color, css-text, css-inline, css-fonts, css-ruby, css-lists, css-text-decor, css-writing-modes, css-pseudo, css-transitions, css-multicol, css-overflow, css-flexbox, css-grid, css-tables, css-transforms, css-break, css-position, css-backgrounds. Fixed: css-text/text-fit/background-image.html and css-inline/vertical-align-length-001.html. No test that Chrome passes fails newly.

## Tests that fail now, and fail in Chrome

Chrome fails these five on wpt.fyi too. All compare an inline box with something as high as the line, at `line-height: normal` in a font with a line gap. The pixel counts are with louis14's Liberation Serif.

- **css2/box-display/block-in-inline-001.xht:** lines 1 and 3 have an inline box's background, in the reference a block's. 82 pixels differ, and 82 in Chrome 159.
- **css2/box-display/box-generation-001.xht:** the orange span is a table cell in the reference. 65 pixels, 64 in Chrome 159.
- **css2/box-display/box-generation-002.xht:** the same with the blue span. 65 pixels, 64 in Chrome 159.
- **css2/linebox/inline-formatting-context-002.xht:** the black inline `div` is a float in the reference. 167 pixels, 165 in Chrome 159.
- **css-pseudo/first-letter-001.html:** a white span has to cover a red block. Chrome 159 paints the same 26 red pixels as louis14, one row above the span and one below.

LOU-1545

🤖 Generated with [Claude Code](https://claude.com/claude-code)
