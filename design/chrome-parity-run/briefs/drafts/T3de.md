# T3 parts (d) and (e): control items, and the split of inline_layout.go
Tickets: (d) is **LOU-1436, running** since 2026-12-24 16:50 UTC (branch `refactor/LOU-1436-control-items`). (e) is **LOU-1437**, not started. Parents: LOU-1287, LOU-1288, LOU-1284.
Checked on master `51e28a52`. `pkg/layout/{line_breaker,inline_layout,inline_item,min_max_sizing,bidi}.go` are the same there as after #775 (`6fce4fe5`). Line numbers are from that commit and move with (d): find functions by name.
Blink: "pin" is `a9f50e522efa9005e6ec765a9a785c74f5c2c86b`, "159" is `feb46ee808abee961e9321277b70b55697d3f8ad`.

**Order for the items that follow (d), by tests per slot:** T6 (13), T7 (6), T12 PR 2 (10), T9 (5), (e), T10 (6 of 9). T12 PR 1 touches `pkg/text` only and can run now, beside (d) or any of the others. All the others edit `line_breaker.go` or `inline_layout.go`: one after the other.

# Part (d): what its lane has to know beyond briefs/T3.md
The scope in the last section of `briefs/T3.md` holds. These points correct or add to it.
## State of the code
- `<wbr>` is already a control item: `InlineItemControl` with `TextItemFlowControl`, made with `appendOpaque(text, zeroWidthSpace)` (`inline_item.go`, near :433), handled in `LineBreaker.handleControl` (:2630). Scope point 1 is a check against Blink, not a port. Compare the flags.
- A tab is text. `collectTextNode` (`inline_item.go`, near :834) splits preserved text at "\n" only. Its collapsing branch has no generated break opportunity.
- `lastNonEmptyItem` (near :729) skips every `TextItemFlowControl` item. A tab must not be skipped there; a generated break opportunity must be.
- `createLineBoxEx` (`inline_layout.go` :2549) has `case InlineItemControl:` which only does `continue`: no advance of `inlinePos`, no fragment. A tab item needs its own case. Put its characters in a text fragment, as today, so that paint and selection do not change until T6.
- `joinLeadingPreservedSpaces` (`line_breaker.go`, near :3276) makes up for the missing break opportunity after leading preserved spaces. It should go when `InsertBreakOpportunityAfterLeadingPreservedSpaces` exists.
- In `inline_item.go`, `removeTrailingCollapsibleSpace` (:772), `appendForcedBreak` (:1161) and `appendForcedBreakCollapseWhitespace` (:1177) already have Blink's names.

## Blink, `core/layout/inline/inline_items_builder.cc`
| What | pin | 159 |
|---|---|---|
| generated item, `AppendGeneratedBreakOpportunity`: `IsGeneratedForLineBreak`, opaque to collapsing; none in SVG text | :329, :335-337 | :334, :340-342 |
| `AppendCollapseWhitespace` | :802 | :806 |
| in it: break opportunity where a `nowrap` space meets text that wraps | :864-883 | :868-887 |
| `ShouldInsertBreakOpportunityAfterLeadingPreservedSpaces` | :1005-1029 | :1010-1034 |
| `InsertBreakOpportunityAfterLeadingPreservedSpaces` | :1032-1051 | :1037-1056 |
| `AppendPreserveWhitespace` | :1058-1153 | :1063-1158 |
| in it: a run of tabs is **one** control item | :1115-1128 | :1120-1133 |
| in it: ZWNJ; other control characters | :1129-1135; :1136-1142 | :1134-1140; :1141-1147 |
| `AppendBreakOpportunity` | :1228 | :1233 |
| `LogicalLineBuilder::PlaceControlItem` (`logical_line_builder.cc`): no fragment for a generated item | :404-445, test at :419-421 | :409-450, test at :424-426 |

- A run of tabs is one item, not one per tab. T6's shape result needs that.
- A preserved "\n" in a ruby column or in combined text becomes a space **text** item (pin :1101-1106, 159 :1106-1111). louis14 does this already (`collectTextNode`); keep it.
- 159 also sets `is_score_line_break_disabled_` for a tab (:1126 pin, :1131 159). T10 needs a flag for it on the items data. Adding it here is cheap; if you do not, T10 will.
- The breaker handles a tab through the text path after `HandleControlItem`: `HandleText`, `BreakText`, `HandleTrailingSpaces` (a tab is a trailing space, pin :2429-2434, 159 :2464-2469). `CanBreakAfter` is at pin :1210, 159 :1225-1237: after a control item it asks the break iterator only.

## Test
`css-text/white-space/white-space-wrap-after-nowrap-001`. Only its last case fails: `<div class="nowrap"><span class="normal"><span class="nowrap">12345 </span> </span>67890</div>`. The collapsed space takes the `nowrap` style of the first one, so louis14 has no break opportunity. Blink puts a generated one there (pin :864-883, 159 :868-887). The rest of (d) is a base for T6.

# Part (e): LOU-1437, the split
Pure moves. No behaviour change. It fixes no test; it lowers the number of items that hold the same file.
## When
After (d) has merged: (d) holds `inline_layout.go`. Nothing in T6, T7, T9 or T12 needs it. T8 (justification), T14 PR 2 (bidi), T10 (balance) and X2 (text-fit) are easier after it. S2 also holds `inline_layout.go`. Take (e) in the first gap where no lane holds `inline_layout.go`, `line_info.go` or `bidi.go`. A move that waits in a branch while others edit these files cannot be rebased by hand safely: do it in one short sitting.

## The moves, one commit each
None of the target files exists today.
1. `justification_utils.go` (Blink `justification_utils.cc`). From `inline_layout.go`: `textExpansion` (:3858), `LineInfo.justify` (:3878), `lineJustification` and its methods (:3905-4003), `InlineItemResult.isJustifiedRubyColumn` (:4005), `justificationContext` and `countOpportunities` (:4013-4040), `textPiece` (:4041), `InlineItemResult.textPieces` (:4054), `LineInfo.cutJustifiedText` (:4136), `countJustifyOpportunities` (:4175).
   Blink's functions there: `SetupJustificationOpportunity`, `GetTextJustify`, `SetupItemJustificationOpportunity`, `JustifyResults`, `ApplyLeftAndRightExpansion`, `ApplyJustificationInternal`, `ApplyJustification`, `ComputeRubyBaseInset` (pin :22-328, 159 :23-329). Do not rename to them: T8 does that with the behaviour.
2. `paragraph_line_breaker.go` (Blink `paragraph_line_breaker.cc`). From `inline_layout.go`: `countLinesForWidth` (:24-49) and the balance block of `layoutInlineChildren` (:657-681), as a function that returns the width. This one is an extraction, not a plain move. **Keep its bug**: the width is overwritten on every line (T10). If T10's PR 1 has run before (e), this commit is empty: skip it.
3. `logical_line_builder.go` (Blink `logical_line_builder.cc`). From `inline_layout.go`: `createLineBox` (:2523), `createLineBoxEx` (:2549-3299), `propagateAtomicInlineOOFCandidates` (:3364; `inline_layout_ruby.go` calls it too). Leave `atomicInlineLineTop` (:3316), which only the ruby emitter uses. From `bidi.go`: `ReorderLineVisual` (:1150). In Blink these are `CreateLine`, `HandleItemResults`, `PlaceControlItem`, `PlaceHyphen`, `PlaceAtomicInline`, `PlaceRubyColumn`, `BidiReorder` (pin :109-790, 159 :109-795).
   Do **not** cut `createLineBoxEx` into Blink's functions in this ticket. T6, T7 and T14 each take one piece out with its behaviour.
Leave in `inline_layout.go`: the line loop, opportunities, floats, fragmentation, `computeTextAlignOffset` (Blink has it in `line_info.cc` and `inline_layout_algorithm.cc`), line metrics (`computeLineMetricsEx`, `growLineForAnnotations`), first-line styles.

## Proof
- `git diff --color-moved=dimmed-zebra origin/master` shows moved blocks only, apart from commit 2, imports and file comments.
- Unit tests that sit in a file named after a moved function move with it, unchanged.
- The gate must give the same fail lists as the baseline, in both directions: no new failure and **no new pass**.
- Fix comments that name the old file. Search for `inline_layout.go` in `pkg/`.

## "Also yours" of briefs/T3.md: where each one goes
Do none of them in (e): a move must stay a move.
| Finding | Where |
|---|---|
| text-indent truncation in `inline_layout.go` and `min_max_sizing.go` | T9 PR 1 |
| `::first-line`: own first line resolves `em` spacing against the `::first-line` font; same-string value (LOU-1329) | own ticket, `mergeFirstLineStyleExcept` (:2179) |
| LOU-1386: `canMergeShapingContext`, `firstLineAllowedProperties` | first half goes away with S2; the property list stays a ticket |
| LOU-1379: `SetStartOffset` per line, `breakContext = 4` | open; read `newBreakIterator` first, #775 changed it |
| ruby annotation left-over (LOU-1356) | with T8 or its own ticket |

## Files, gate, model
(e): `pkg/layout/{inline_layout,bidi}.go`, new `pkg/layout/{justification_utils,paragraph_line_breaker,logical_line_builder}.go`, their tests.
Gate: css-text css-inline css-ruby css-writing-modes css-text-decor css-multicol css-break css-pseudo css2.
One ticket, one PR. Model: claude-sonnet-5-6. Risk: low in content, high in conflicts.
Out of scope: renames, new signatures, splitting `createLineBoxEx`, `inline_layout_ruby.go`.
