# LOU-1424: port HandleOverflow, RewindOverflow, RetryAfterOverflow, Rewind

## Blink vetting log
Vetted on 2026-12-24 against Chromium 159 @ feb46ee8 (the form ported) and the pin @ a9f50e52.
All in core/layout/inline/line_breaker.cc unless named.

| louis14 | Blink | lines @ a9f50e52 / @ feb46ee8 |
|---|---|---|
| handleOverflow | LineBreaker::HandleOverflow | 4069 / 4138 |
| retryAfterOverflow | LineBreaker::RetryAfterOverflow | 4297 / 4366 |
| rewindOverflow | LineBreaker::RewindOverflow | 4324 / 4393 |
| rewind | LineBreaker::Rewind | 4422 / 4491 |
| handleText | LineBreaker::HandleText | - / 1358 |
| breakText | LineBreaker::BreakText | - / 1639 |
| breakTextAtPreviousBreakOpportunity | same name | - / 1838 |
| shapeLine | ShapingLineBreaker::ShapeLine (platform/fonts/shaping/shaping_line_breaker.cc) | - / 270 |
| addHyphen/removeHyphen | AddHyphen / RemoveHyphen / RestoreLastHyphen | - / 736-806 |
| handleOverflowIfNeeded | same name | - / 623 |

## Shape
- Handlers add, then the next item (or the end) asks HandleOverflowIfNeeded, as BreakLine does (1024).
- handleOverflow walks back once; the two retries (phrase, override) are inside it, not in NextLine.
- Results carry mayBreakInside and breakAnywhereIfOverflow (AddItem 582-597).
- Stand-ins to go: handleOverflowIfNeeded's look-ahead, rewindToBreakOpportunity, rewindUnbreakableTail,
  endLineBeforeItem, endLineBeforeText, breakTextAtPreviousOpportunity, breakAnywhere(Waits)*, callsHandleOverflow,
  handleOverflowItemAfter, breakTypeItemAtOverflow, breakTypeAfterItem, fitsAfter* as far as they go.
- Stay: canBreakAfterOf (lazy can_break_after), control characters stripped from the text (T3 d), addMinContentWords.
- Carried-in items: one RED test each, numbers from Chrome 159.

## Check
Fuzz pages (content and min-content) against Chrome 159 and the merge-base build; no row right at the
merge-base may turn wrong. Then the three-part gate.
