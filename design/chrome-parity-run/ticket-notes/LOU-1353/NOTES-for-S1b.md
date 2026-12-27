# S1a notes for S1b (LOU-1353 -> LOU-1303)

Blink lines are of Chrome 159, feb46ee808abee961e9321277b70b55697d3f8ad, unless a pin is named.

## What there is now in pkg/text

| New | Call | Takes the place of |
|---|---|---|
| `RunSegmenter` | `NewRunSegmenter(text, css.FontOrientation)`, `Consume() (RunSegmenterRange, bool)` | the one whole-range `shapeSegment` call of the shaper: Blink's Shape makes one call per range (harfbuzz_shaper.cc:1091, the loop at :1113-1133) |
| `SmallCapsIterator` | `NewSmallCapsIterator(text)`, `Consume()` | nothing in `shapeSegment` ("Not ported: small-caps splitting"). Blink: SplitUntilNextCaseChange, harfbuzz_shaper.cc:770-799. Paint synthesizes the caps today: `render.drawTextSmallCaps` |
| `FontFallbackPriority` | `RunSegmenterRange.FontFallbackPriority` | nothing: `FontFallbackIterator` has no emoji priority yet |
| `RunSegmenterRange.Script` | go-text `language.Script` | HarfBuzz's guess of the script (and direction) in mazzy's shaper; see `glyphsBackward` |
| `RunSegmenterRange.RenderOrientation` | | `OrientationRuns`: callers are `layout/font_orientation_segments.go` and `layout/line_breaker.go` |

All offsets are byte offsets into UTF-8. An invalid byte is one U+FFFD of width 1.

## Traps

1. **8-bit text is not segmented in Blink** (harfbuzz_shaper.cc:1102-1109): a string with only characters up to U+00FF is one
   range, script Latin, upright (Keep), Text priority. `RunSegmenter` alone gives such text other answers: "123" is Common, not Latin; "©\uFE0F" is
   not 8-bit, but "©" is. The shaper needs this test before it makes a segmenter. Note that Blink's Is8Bit is a property of the
   whole String that is shaped (the text of the inline formatting context), not of the range.
2. **Segment the whole text, not start..end.** Blink runs the segmenter over all of the text and skips the ranges outside the
   window (:1111-1133). A closing bracket or a combining mark gets its script from text before the window.
3. **`OrientationRuns` still has the old rules** (no EmojiZWJVerticalOrientation, Grapheme_Extend of Go's Unicode 15), so that S1a changes no rendering.
   `NewOrientationIterator` and `RunSegmenter` have the 159 rule and Unicode 17. When the shaper cuts with RunSegmenter, layout must cut at the same
   places: remove the field `emojiZWJVerticalOrientation`, `newOrientationIterator`, `isGraphemeExtendedForLayout`, the test
   `TestOrientationRunsOfLayout` and the subtest `EmojiZwjSequenceKillSwitch` together.
4. **Two sources of script.** `font_fallback_iterator.go` (`scriptOf`, `isCommonOrInheritedScript`, `hasLikelyScript`) uses the names and
   tables of Go's `unicode`, Unicode 15; the segmenter uses go-text's, Unicode 17. They can disagree about newer characters.
5. Katakana comes out as Hiragana (one script in OpenType), as in Blink.
6. A `ScriptRunIterator` must not be copied: its sets are slices of its own storage. `RunSegmenter` holds one, so keep the pointer.
7. `SymbolsIterator` never gives `FontFallbackPriorityEmojiText`; Blink's neither. font-variant-emoji overrides the priority later, in Blink's
   ShapeSegment; it is not a parameter of the iterators in 159.

## Speed

Measured at 5c73628e, with the gate running beside it: 123 MB/s for Latin, 38 for CJK, 18 for mixed vertical CJK; one allocation a segmenter (two with orientation, one more at the first bracket).
The first run of each script builds a bitset once, about 70 microseconds.

## Tables

`go run gen_run_segmenter_tables.go DIR`, in pkg/text; the header lists the files to download. Unicode 17.0.0 and ICU 78.1 (order of the scripts).
