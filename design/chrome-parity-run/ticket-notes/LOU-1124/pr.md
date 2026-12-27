Adds the three missing rows of the system-fallback table (Arabic, Tibetan, Khmer), and puts ruby lines in visual order, which the Arabic row needs. **Ordinary lines change too**: see "What changes outside ruby". Covers LOU-1124, LOU-1129 (except `text-decoration-inset-011`, see below), LOU-1380 and the Khmer row of LOU-1596.

## Known defects: not ready to merge

Review round 3 and the checks after it found two regressions of this PR. Both are about empty inline boxes, and neither is fixed on this head. In 4,320 new pages with small nests of empty boxes, 1,809 matched Chrome 159 on master and 3,474 do here, but 114 that matched on master do not.

1. **An empty box is split around text that is not in it** (64 of the 114 pages, 32 of them ordinary lines without ruby). Example: `X<span style="padding:0 3px 0 4px"><b><bdi></bdi></b></span>אב`. The 3 px of padding land after the Hebrew text, and the text is 3 px too far left. Cause: `placeInlineBoxTags` takes the lowest and the highest place of all tags in the empty box. The `</b>` comes after a bidi control, so it takes the level of the Hebrew text and is reordered to its far side. Since 0c976d667.
2. **The background of a box covers its margin** (50 pages, all with ruby). Example: an annotation `א<span style="margin:0 3px 0 4px;padding-left:2px"><bdi></bdi><b style="padding:0 3px 0 4px"></b></span>XX`. Cause: the box's open tag goes next to its first content, and an empty box without edges before that content is left outside it. `visualRuns` then does not find the open tag at the end of the run, and does not take the margin off. On this head since c5beeb03a.

## Two font files are needed on every machine

`fonts/` is gitignored, so these do not come with the PR:

- `fonts/DejaVuSans.ttf` and `fonts/DejaVuSans-Bold.ttf`, from the official DejaVu 2.37 release
- their two lines in `fonts/fonts.csv`

They are installed on the cloud box, with their licence and a SOURCE note. On a machine without them nothing crashes: the row is skipped, the text goes to the next font that has the character, as on master, and the missing file is logged once. The Arabic WPT tests fail there, and `TestSystemFallbackHasDejaVuSans` says the file is missing. `TestSystemFallbackWithoutDejaVuSans` checks this case on every machine.

## The rows

| script | font | languages |
|---|---|---|
| Khmer | Noto Sans Khmer | km |
| Tibetan | Noto Serif Tibetan | bo, dz |
| Arabic | DejaVu Sans | ar, fa, pes, prs, ug, ota, sd, ckb |
| (Arabic) | Noto Kufi Arabic | ur, lah |

**Why DejaVu Sans.** The table's comment named Noto Kufi Arabic, but the wpt.fyi runners do not draw Arabic with it. I compared their Chrome 159 screenshots with a local Chrome 159 that has our fonts and DejaVu Sans. The Arabic of `boundary-shaping-009`, the Canadian syllables of `hyphens-i18n-auto-006` and the Ogham of `trailing-ogham-001` are the same pixel by pixel. With Kufi, `font-variant-ligatures-11.optional`, which Chrome passes, would fail. Urdu and Lahnda have two letters DejaVu Sans lacks, so they keep Kufi.

**It serves other characters too.** The DejaVu Sans row comes after every older one, so it takes no character from another bundled text font. 3,176 characters change: 3,032 had no font, and 144 came from Noto Color Emoji.

- Local Chrome 159 picks the same font for all of them: DejaVu Sans for the 1,559 letters and marks and for 1,513 of the 1,613 symbols, colour emoji for the other 100.
- Local Chrome lacks the Symbols and Math fonts of fonts-noto. That the runners sort DejaVu Sans before those follows from their fontconfig rules; I did not measure it.
- Georgian, compared with a runner screenshot of `counters-004`, differs in 58 of 3,223 ink pixels. All 58 are in the Latin full stops of the counters; the Georgian letters are identical.

**Pages that name `DejaVu Sans`** get it now, as on the runners. In the corpus that changes `css-fonts/font-size-adjust-003.xht`, which has no reference and is not run. Its letters now have Chrome's shapes and places.

## Ruby lines in visual order (LOU-1380)

`ruby-bidi-004` passed only because its Arabic digits were blank. With glyphs it failed: annotation lines were never reordered, and neither was a base with an inline box in it. Both now go through `reorderRubyLine`, as in Blink (`logical_line_builder.cc:550-635`, `:665-666`, `:183-186` @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

A second defect was in the way. The empty column after the last `</rt>` was removed together with the character that ends the bidi context of an `<rt dir>`, so what followed the ruby stayed in that context. `closeOrStripRubyColumn` now has Blink's exact rule (`inline_items_builder.cc:1653-1671`, same SHA). It also keeps an empty inline box after the last `<rt>`, as Chrome does. A kept column adds no width or height where Chrome adds none (compared on generated pages, below).

**Inline boxes that the order splits.** A span whose edge is inside a run of the other direction now gets one fragment per visual part, as in Blink (`inline_box_state.cc:736-792`, `:837-853` @ feb46ee808abee961e9321277b70b55697d3f8ad): the part at the start has the start edge, the part at the end the end edge. Before, the letters were in the right order but the background was one rectangle from tag to tag. The parts are computed by `lineInlineBox.visualRuns` in `bidi.go`, which knows nothing of ruby.

**Where a base ends.** Tags at the end of a base take the bidi level of what follows them. That is Blink's `kRubyLinePlaceholder` between base and annotation (`inline_items_builder.cc:1600`, same SHA), not the paragraph. It matters for an empty box at the end of a base. The level is in one new unexported field, `rubyLinePlaceholderLevel`.

This meets both conditions of LOU-1380. The rows of the new ruby test with `unicode-bidi: embed` or `bidi-override` on the `<rt>` also pass without the fix; they guard against a regression.

One commit is a pure refactor (`placeInlineBoxTags` taken out of `placeInlineBoxEdges`).

## What changes outside ruby

Two shared pieces of code changed, so ordinary bidi lines change as well:

1. **The containing block of an absolutely positioned box in an inline box.** The rectangle around the inline box's pieces now leaves out empty pieces (`PhysicalRect.Unite`). An empty piece used to stretch it.
2. **One rule for the pieces of a box.** `createLineBoxEx` had its own copy of the splitting loop. It now uses `visualRuns` like the ruby lines.

On 4,354 generated pages without ruby, 3,772 matched Chrome 159 before and 3,888 do now. None of these that matched stopped matching, but the set has no nested empty boxes: see "Known defects".

## Tests fixed (all at 0% diff)

- css-text: `word-break-break-all-004`, `word-break-break-all-005`, `word-break-normal-bo-000`
- selectors: `first-line-bidi-001`, `first-line-bidi-002`. The boxes for missing glyphs were wider than the letters, so a word wrapped to a second line and lost its `::first-line` colour. With the glyphs, line breaks and order are Chrome 159's.

`text-decoration-inset-008` and `ruby-bidi-001` to `-004` still pass, now with real glyphs. `text-decoration-inset-011` still fails: that is LOU-662 (Chrome rounds glyph advances to whole pixels, louis14 does not).

## Gate

`scripts/wpt-gate.py` on head 8cb013f14 against merge-base 7d2326611: exit 0 for all 18 sections.

| section | failing before | after |
|---|---|---|
| css-text | 237 | 238 (3 fixed, 4 new) |
| selectors | 4 | 2 |
| css-text-decor | 29 | 29 |
| css-fonts | 18 | 18 |
| css-lists | 12 | 12 |
| css-ruby | 10 | 10 |
| css-overflow | 9 | 9 |
| css-pseudo | 9 | 9 |
| css2 | 5 | 5 |
| css-variables | 3 | 3 |
| css-writing-modes | 2 | 2 |
| css-backgrounds | 2 | 2 |
| css-ui | 2 | 2 |
| css-values | 2 | 2 |
| css-contain | 1 | 1 |
| css-inline, css-position, css-counter-styles | 0 | 0 |

No test in our css2 corpus has bidi in its name, and there is no css-highlight-api section.

**Four new failures, all of which Chrome fails too.** They passed because test and reference were both blank boxes. Now the test and the reference of each look the same as in a local Chrome 159:

- `boundary-shaping-009`: letters still join across a padding or margin; the reference has them apart.
- `letter-spacing-cursive-002`: letter-spacing breaks the lam-alef ligature. Edge passes this one.
- `hyphens-i18n-auto-005`: there is no automatic hyphenation for Uyghur.
- `hyphens-i18n-auto-006`: there is none for Cree.

## Compared with Chrome 159 on generated pages

**Script pages**, measured on the first version of this PR (278b3454c before the rebase): 15 properties (break and spacing properties, underlines, justify, selection, highlights, bold, serif, `lang`) in both directions. A page matches if all ink is within 2 px both ways.

| pages | match before | after |
|---|---|---|
| Arabic | 0 of 30 | 26 |
| Tibetan | 0 of 30 | 28 |
| Khmer | 0 of 30 | 28 |
| mixed scripts | 0 of 30 | 28 |
| ruby | 0 of 26 | 22 |
| Latin (control) | 30 of 30 | 30 |

Of the 14 that do not match, 10 are bold: Chrome makes a fallback font bold itself, while louis14 uses the font's bold face, as in all older rows. The other 4 differ by 2 to 6 pixels, from rounding.

**Bidi and ruby pages**, measured on head 8cb013f14 and on its merge-base. A page matches if every letter and every piece of a box is where Chrome has it, within 0.6 px (widths of boxes 0.25 px). In all, 5,843 of 14,491 matched before and 8,928 do now.

| pages | total | match before | after |
|---|---|---|---|
| ordinary lines, no ruby | 4354 | 3772 | 3888 |
| Hebrew and Latin ruby, flat | 600 | 115 | 187 |
| Hebrew ruby, nested boxes | 1000 | 81 | 161 |
| ruby, mixed directions | 1000 | 126 | 188 |
| ruby, no rtl text | 1000 | 260 | 260 |
| what follows the last `<rt>` | 896 | 653 | 729 |
| ruby cases written by hand | 841 | 353 | 673 |
| ruby, crossing spans, no edges | 400 | 51 | 294 |
| with padding, border and margin | 400 | 33 | 266 |
| relatively positioned | 400 | 49 | 250 |
| with an atomic inline | 400 | 36 | 233 |
| with a ruby inside | 400 | 44 | 288 |
| all of these mixed | 1600 | 142 | 687 |
| the same in vertical writing modes | 1200 | 128 | 824 |

**In these sets, two pages are worse than master** (`mix1` 20 and 32). Both are the bracket defect LOU-1481, see the follow-ups. They looked right only because the line was not reordered.

These counts are lower than in earlier versions of this text because the comparison is stricter: two touching pieces of a box in Chrome no longer count as one. 5,563 pages still do not match. In 2,878 of them all letters are in place and only pieces of boxes differ. The causes I found are in the follow-ups; I did not trace every page.

**Decorations on reordered ruby lines**, with #850's decorating boxes: 112 rows of underline, offset underline, line-through and `text-decoration-inset`, on spans in the base and the annotation, nested, on the ruby and around it, in ltr and rtl. Pieces within 1 px of Chrome 159: 32 rows on master, 84 here. No row that is right on master is wrong here. Of the other 28, 25 are inset rows (the extent is not joined across pieces or through ruby, LOU-1152) and 3 are 1 px off in height.

## Cost of layout

Head 8cb013f14 against its merge-base, shortest of 5 runs on a shared machine: Latin +0.8%, CJK +0.6%, Hebrew −0.1%, Latin with boxes +0.9%, ruby +1.2%, ruby with boxes +1.2%. Allocations: equal for plain Latin, CJK and Hebrew, +0.2% for Latin with boxes and for ruby, +0.7% for ruby with boxes. The first character no font covers opens four more fonts, about 43 ms once.

## Follow-ups, not filed

- Fallback fonts in bold: synthetic bold as in Chrome, for all rows.
- `monospace` should fall back to DejaVu Sans Mono first (LOU-939).
- A row's language is matched without its region, so `ps-AF` and `pa-PK` do not get their font.
- Brackets in rtl text (LOU-1481, no rule N0): `XY (X)` in an rtl ruby base or annotation now shows its last bracket on the wrong side, as plain rtl text does. It looked right before only because the line was not reordered.
- Ruby: Chrome gives no end overhang where a bidi control follows the ruby.
- Ruby: in an rtl paragraph with an isolated `<rt>`, Chrome's annotation is 5 px higher and the base is at the other edge.
- Ruby: a `<br>` after the last `<rt>` inside `<ruby>` differs.
- Ruby: where an rtl ruby line starts with a box that has an edge, Chrome starts the annotation past or before that edge.
- After reordering, Chrome moves an outer box's rect with a relatively positioned box at its left edge, on every line. louis14 does not, on master too.
- Ruby lines do not break inside a ruby, `<br>` included; Chrome's do.
- A box on a ruby line has no border and no block-axis padding of its own (also on master).
- Unequal margins of an atomic inline are on the wrong sides on rtl lines, with and without ruby (also on master).
- `<hr>` is not drawn at all (also on master).
- A selection over several nodes is painted only in the first and the last one.
- Decorations: an overline on a base with an annotation is 2 px higher than Chrome's (also on master).
- Decorations: `text-decoration-inset` over split pieces and through ruby (LOU-1152).
- A 30 px span in 20 px rtl text gives a line 1 px off in height (also on master).
- An inline box without edges and content has a zero-width fragment in Blink and none in louis14. An empty inline at the end of a box that has content also moves that box's edge in Chrome.
- Chrome splits nested boxes into touching pieces in places where louis14 has one piece.
- An absolutely positioned box or a float before an empty inline, in a box that is otherwise empty, differs.
- Room that `ruby-align` puts at the ends of annotation lines with empty boxes differs.
- The end level of a base belongs on its `LineInfo`, as in Blink (`line_info.go`, `line_breaker_ruby.go`), and `SplitItemsAtLevelBoundaries` drops the resolved level of the ruby column items. With both done, `rubyLinePlaceholderLevel` can go.
- `IsEmptyLine` for ruby lines should be set in the line breaker, as in Blink.
- `addPlaceholder` (`justification_utils.go`) gives its result no `logicalIndex`.
- `openIsLeft` and `expandEmptyBoxLine` could go if every line had its open tags at the left.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
