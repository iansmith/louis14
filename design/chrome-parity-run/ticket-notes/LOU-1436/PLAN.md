# LOU-1436 (T3 part d): wbr and tabs as control items, generated break opportunities

## Blink vetting log
Vetted 2026-12-24 against Chromium feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159, the form ported)
and a9f50e522efa9005e6ec765a9a785c74f5c2c86b. Lines: a9f / feb.

1. `<wbr>`: InlineItemsBuilder::AppendBreakOpportunity, inline_items_builder.cc:1228 / :1233; from AppendText :610 / :613.
2. AppendGeneratedBreakOpportunity :329 / :334. Callers: AppendCollapseWhitespace :881 / :885;
   InsertBreakOpportunityAfterLeadingPreservedSpaces :1033 / :1038 (condition :1006 / :1011). Item is opaque to
   collapsing, IsGeneratedForLineBreak (inline_item.h:239), makes no line box (HandleControlItem, line_breaker.cc:2944 / :2980).
3. Tab run: one kControl/kFlowControl item, AppendPreserveWhitespace :1058 / :1063, kNotCollapsible; HandleControlItem
   passes it to HandleText. Width stays louis14's measureTextWithTabs (Font::TabWidth and paint: T6).
4. LineTruncator::TruncateChild/TruncateText, line_truncator.cc:582-632 @ feb46ee8 (lent by the orchestrator).
5. #775 left-overs: citation of NextBreakablePosition, comments naming removed helpers.

Per site: tab = has a shape result, like text (hasTextFragment); ZWSP (`<wbr>`, generated) = no fragment, opaque to
collapsing and to trailing-space searches; LF = forced break.
Removed stand-ins: generatesBreakOpportunityAt, shapedTextEnd, joinLeadingPreservedSpaces.
Not here: CR/FF as control items (zero width, HandleEmptyText), paint of tabs (T6), letter-spacing lost at a span's end.
