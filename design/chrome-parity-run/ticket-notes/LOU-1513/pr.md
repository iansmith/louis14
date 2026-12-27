The line breaker, the min/max sizes, the truncator and the text fragments read the shape results that #795 gave the inline items. Nothing measures a string while it breaks a line any more. This is the second PR of LOU-1292; LOU-1403 (a first line whose text differs) follows on its own branch.

## What was wrong

The line breaker shaped the text it measured itself, piece by piece, with its own rules for what is shaped together. A tag inside a word cost the kerning, the ligature or the joined letters in some places and not in others, sizing and layout could disagree about the same text, and the fragment got a third shaping for paint.

## What it does

Blink lines are of `core/layout/inline/line_breaker.cc` @ `a9f50e522efa9005e6ec765a9a785c74f5c2c86b` / @ `feb46ee808abee961e9321277b70b55697d3f8ad` unless said.

- **An item result has a `ShapeResultView`** (`InlineItemResult::shape_result`), and its inline size is the snapped width of it (:1481-1497/:1517-1533, `BreakText` :1703/:1744), in sizing too.
- **An edge of a line that is not safe to break at is shaped again** (`ShapingLineBreaker::ShapeLineAt`, `FirstSafeOffset`): the start only at the start of a wrapped line, the end always. S5 replaces this with the port of `ShapingLineBreaker`.
- **Min-content and max-content sizes** come from items prepared and shaped in the same way as the lines (`prepareInlineSizing`). The first line is sized in the `::first-line` style, as in Chrome, and so is every line after it: Blink measures all lines with one `LineBreaker`, which keeps the first line's items (`items_data_`, :485/:491).
- **Text is shaped with its bidi controls**, which join or part Arabic letters, also where layout has taken them out of the text. The text is shaped in one go over the controls typed in it, which are then taken out of the result (`CopyMappedOffsets`), so Latin kerning and ligatures hold over them too.
- **Letter-spaced text has no ligatures** (`GetFontFeatures`, font_features.cc:52-87 @ a9f50e52): `liga`, `clig` and `calt` are off for any letter-spacing other than 0, whatever `font-variant-ligatures` says; `font-feature-settings` still comes after. Before, the breaker split such ligatures by accident; reading the item's result, min-content would have kept them whole. The boxes of hyphens and ellipses do the same.
- **Letter-spacing before a break opportunity:** a line that ends at a soft hyphen, a tab or `<wbr>` has the spacing after its last letter in sizing as in layout, also behind the end of an isolating box.
- **The truncator** cuts at the clusters of the fragment's own result.
- **A fragment's result** is the part of the item's for the fragment's text, soft hyphens left out, made in layout. Paint does not fall back to drawing the string: `TestShapeResultToDraw_LayoutFragments` counts the fragments of 15 pages (a line's first, middle and last item, after a tag, soft hyphens, ligatures over tags, ellipsis, ruby, first line). Before and after this change, 44 of 44 are drawn from their result and none as a string.
- **Collapsible spaces at the start of a paragraph are shaped apart** (`endOfLeadingSpaces`). Blink takes them out of the text before it shapes; ours keeps them, and shaped with the text they parted an Arabic letter from the joiner before it.
- **A line that ends inside a ligature** goes on past an opportunity that does not fit while the position of a later one still fits (S5 replaces this).
- **Punctuation with no other script around it is Latin**, as in Blink's 8-bit and ORC checks (`IsNonOrc16BitCharacter`, inline_items_builder.cc:218 @ feb46ee8).
- Letter-spacing and word-spacing are still added to the width by arithmetic (S4 replaces this).

Gone, with no alias: `measureTextContent`, `measureItemText`, `applyCrossSpanKerning`, `canMergeShapingContext`, `hasUprightCharacter`, `lineBroken`, `segmentItemsFontOrientation`, the lazy `ensureItemsShaped`.

**What still shapes a string during line breaking:** an unsafe line edge, an ellipsis, a hyphen, the space that tab stops are counted in, tabs of a fragment, and the case of the next paragraph.

**A first line whose text differs** (`text-transform` in `::first-line`): the block's text is shaped in the first line's style (`onBlockText` in `inline_node.go`, marked `LOU-1403 replaces this`), and the paint stopgap stays. This is what was measured before.

## In `pkg/text/shape_result.go`

- `CopyAdjustedOffset`, a port of the Blink function (shape_result.cc:2021 @ feb46ee8), with a test.
- `CopyMappedOffsets`, for the text without the controls typed in it. It has no Blink analog: Blink keeps the controls in its text.
- `nextSafeToBreakOffset` and `previousSafeToBreakOffset` search for the offset instead of walking there from the end of the run. The breaker asks at every opportunity, and right-to-left text has no table for it, so a long Hebrew paragraph took quadratic time. Same results; the existing tests cover both directions.

## Tests

- RED first (`efd884f2`): `TestLineBreaker_ItemShapeResults` and `TestFirstLineShapeResults_Boxes`, with widths measured in Chrome 159: kerning, ligatures and Arabic over tags, soft hyphens, line edges inside joined letters, shrink-to-fit that must hold its text on one line, `::first-line` with another font around a float, an atomic inline and a positioned box.
- Added since: 7 cases of bidi controls inside joined letters, 32 cases of an ellipsis inside a ligature or kerned text (kept text read from Chrome 159's picture).
- A second RED commit (`9fc65163`): leading spaces before a joiner (also after `<wbr>`, in an isolate and in ruby), ligatures over a space, lone punctuation (`TestLineBreaker_PunctuationIsLatin`), each measured in Chrome 159.
- Three more RED commits from the review: letter-spaced ligatures and soft hyphens (`b6290680`), typed bidi controls (`2cfad229`), every line measured in the `::first-line` style (`cc38021f`), all with Chrome 159's widths.
- **Three expectations of the RED commit were corrected**: the "Arabic over tags" cases had the right widths in logical order, and the test lists them in visual order.
- `shape_text_agreement_test.go` is removed. It compared the item results with the line breaker's own measuring, which no longer exists. Its three known differences: line edges inside joined shaping and Arabic over a tag at a level other than 0 are tested now, the first line with another text is LOU-1403.
- The other tests that called the removed functions set their lines up through `prepareInlineLayout` or read the shape results. No assertion was narrowed.

## Widths that change

I laid out 1395 combinations of content, style and width before and after, and compared each block size that changed with Chrome 159 (same font files, subpixel positions). 1327 are the same. Of the 68 that change, 9 were wrong and are right, 20 were and are within rounding of Chrome, 39 were wrong and still are, and **none that was right is wrong**. The changes:

| What | Before | After | Chrome 159 |
|---|---|---|---|
| min-content of `word-break: break-all`, `overflow-wrap: anywhere`, `line-break: anywhere` | 15.109 | 13.828 | 13.813 |
| shrink-to-fit with a larger `::first-line` font or letter-spacing | wraps | one line | one line |
| `" fox, AVATAR T"` before an ellipsis | 105.484 | 104.375 | 104.297 |
| `WA`, uppercase | 24.906 | 24.031 | 24.000 |
| `" ABC"` after Arabic, uppercase | 36.031 | 36.906 | 36.906 |
| soft hyphens in letter-spaced text | spaced | not spaced | not spaced |
| max-content of letter-spaced Hebrew/Arabic | 308.7 | 296.7 | 317.7 |

In the last row neither is right: the size is now the same sum as the lines, and the rest is the letter-spacing over tags of S4.

Two more comparisons after the review's fixes:

- 3456 combinations of letter-spacing, ligatures, soft hyphens and break modes: 3254 the same, 44 became right, none that was right is wrong but 4 (soft hyphen with `hyphens: none`, min-content), which agreed only because the soft hyphen itself was spaced too. The rest differ from Chrome before and after, by whole letter-spacings (S4) except 13 in small capitals.
- 30,000 random texts with typed bidi controls, tags and soft hyphens: boxes that wrap or are narrower than their text fell from 2110 to 496. 44 of the 496 were right before: 40 letter-spaced (the box was too wide before; S4), 4 with Arabic forced left-to-right beside an isolate. This ran before the last cleanup of that fix and was not repeated.

## Speed

Wall time, best of 3 alternating runs of the old and new `l14render-file` at `bcc5cde2` and `ded8feec`; the pictures of the 21 pages are identical.

| | before | after | |
|---|---|---|---|
| 21 `perf-pages`, sum | 11.18 s | 9.76 s | −13% (per page −31% to +1%) |
| Hebrew, 4000 words | 0.29 s | 0.15 s | −48% |
| Arabic, 2000 words | 1.58 s | 0.71 s | −55% |
| Latin, `break-all`, 4000 words | 0.19 s | 0.13 s | −32% |
| **Arabic, `break-all`, 1000 words in 100px** | 1.11 s | 1.93 s | **+74%** |

The last row: nearly every end the breaker tries is inside joined letters, so each is shaped again, where the old code measured from a cache. `ShapingLineBreaker` (S5) looks the end up in the item's result and shapes it once.

## Known gaps

- Fragments that paint draws as strings anyway (shadow, right-to-left, vertical, spacing, highlights) of an item cut inside a ligature or joined letters still draw their own string, at the new positions. S3.
- `A<span>V</span>` with 10px letter-spacing is 260, Chrome 280, as before. S4.
- A space beside a typed bidi control at the edge of a line (`&#x2066; AB`) is taken off the line but counted in the block's width, as before; Chrome keeps it on the line.
- `A&shy;<bdi>i</bdi>` in a font whose hyphen is wider than what follows breaks at the soft hyphen although all fits, as before.

## Gate

`scripts/wpt-gate.py` on `ded8feec`, merge-base `2c99ef17`, in four parts, each with exit code 0.

| Part | Sections (failing before → after) | Exit |
|---|---|---|
| a | css-text 340 → 327, css-ruby 11 → 11, css-hyphens 0 → 0 | 0 |
| b | css-writing-modes 2 → 2, css-inline 2 → 2 | 0 |
| c | css2 1 → 1 | 0 |
| d | css-multicol 5 → 5, css-fonts 18 → 18, css-text-decor 32 → 32, css-pseudo 9 → 9, css-overflow 10 → 10 | 0 |

**Fixed (17):** css-text `boundary-shaping-001` to `-006`; `shaping-001`, `-002`, `-003`, `-008`, `-014`, `-016`, `-017`, `-018`, `-023`, `-024`; `text-transform-full-size-kana-007`.

**New failures, all on tests Chrome fails too (4):**

- `css-text/shaping/shaping-009`, `-010`, `-011`: Arabic letters over a span with a margin, padding or border. Chrome joins them where the reference has them apart. Our widths are now the joined ones, so the boxes differ from the reference as in Chrome. (The letters are still painted unjoined, as before this change: S3.)
- `css-text/white-space/white-space-vs-joiners-002`: our lines are now the same as those of Chrome 159 ("This is / a / simple / test").

`css-text-decor/text-emphasis-style-property-011`, `-011a` and `-011b`, which failed in an earlier gate of this PR, pass with the Japanese face of Noto Sans CJK from #802.

Merged with master `b8cfdbf3` in a scratch tree: no conflicts; build, vet and the tests of `pkg/layout`, `pkg/text` and `pkg/render` pass.

## Review

Three rounds of `/code-review high`, the last one at `830943e4`.

| Round | Found | Outcome |
|---|---|---|
| 1 | ligatures in letter-spaced min-content; soft hyphen at the end of letter-spaced text; citations without a SHA | fixed |
| 1 | stale comment at `pkg/render/render.go:4840` | left: `pkg/render` is not changed here |
| 2 | kerning lost over typed bidi controls; `<bdi>V</bdi><wbr>A` with letter-spacing | fixed |
| 2 | the first line's items are shaped without the controls if it has another `text-transform` | left for LOU-1403; nothing but tests reads them until then |
| 3 | only the first measured line had the `::first-line` style | fixed in `ded8feec`, with no review round after it |
| 3 | the space beside a typed control at a line edge (above); `text-indent` on text after a block child | left: both are the same at the merge-base |

🤖 Generated with [Claude Code](https://claude.com/claude-code)
