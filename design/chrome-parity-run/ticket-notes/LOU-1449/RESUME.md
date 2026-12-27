# LOU-1449: paused 2026-12-26 (orchestrator message: "Ian asks to pause")

## State

- Branch: `fix/LOU-1449-skip-spaces-line-edges`; PR https://github.com/iansmith/louis14/pull/782
- Worktree: `/home/ubuntu/.t3/worktrees/louis14/t3-26f233d6-99deb3cb30fd6b67`
- Head (local = origin): `8f7644aa46dee860bd9493509fd932886ce02c43`; merge-base = origin/master = `1902243f4a89b7f38440da0e1e65c12cfcaded9b` (fetched at pause time)
- Tree clean. **No file changed since the re-plan was accepted**, so there is no WIP commit.
- 8f7644aa builds, `go vet ./pkg/render/` and `go test ./pkg/render/` pass (checked before the re-plan; not re-run at pause).
- Background processes: none started in this phase, none stopped. No gate, sweep or test run was under way. The earlier scratch-merge worktree is already removed.

## Done

- Phase 1 (PR #782 as it stands): three review rounds; two bugs left open.
- Re-plan accepted by the orchestrator (its message stays valid): layout decides first/last text on line, painter only reads it; up to 3 new review rounds; files lent: new pkg/layout file + test, createLineBoxEx in inline_layout.go, inline_layout_ruby.go, PhysicalFragment (layout_result.go), Box (types.go), engine.go copy, render.go.
- Design study for the re-plan (below). Not started: RED tests, implementation, bug 2 investigation, gate, scratch merge, review, PR text.

## Design (not yet written as code)

New file `pkg/layout/inline_cursor.go` (+ test), mirroring the walk of `TextFragmentPainter::Paint`
(core/paint/text_fragment_painter.cc:548-590 @ a9f50e52) over `InlineCursor::MoveToPreviousInlineLeaf` /
`MoveToNextInlineLeaf` (inline_cursor.cc:1174, `IsInlineLeaf` :303).

- Fields `IsFirstTextOnLine` / `IsLastTextOnLine` on PhysicalFragment and Box, copied in engine.go fragmentToBox next to AppliedTextDecorations.
- One transient unexported field on PhysicalFragment, `itemResult *InlineItemResult`, set where createLineBoxEx makes a text or atomic fragment (emitSegment, the atomic case) and in the ruby emitter (emitTextItem must then take `*InlineItemResult`: `&subLine.Results[i]`, not a copy; placeAtomicInline). Cleared by the walk. A truncated or hidden copy of a fragment carries the field along, which is why it is on the fragment and not in a side map.
- ONE call in createLineBoxEx before the `AddChildWithRelativeOffset` loop (after TruncateLine).
- The call builds the leaf list from `line.Results` (visual order) in Blink's item order: the line's items (ruby base items in place), then each annotation line as a list of its own (recursively for nested ruby). Per result: visible stamped fragments (not IsHiddenForPaint) are leaves, atomic = non-text, text = all-skip test on its TextContent (and not all-skip if the source `TextContent[TextStart:TextEnd]` holds U+00AD). A result with no stamped fragment at all and non-empty text that is not all skip spaces is a stopper (a `<wbr>`; a lone soft hyphen). On #778 a generated break opportunity (ZWSP control whose Node is not a `<wbr>` element, `isGeneratedForLineBreak`) must NOT be a leaf; check how to tell on master+#778 (`appendBreakOpportunity` is also called for a non-generated case at inline_item.go:448 @ ab63f6bb). Fragments of one result are taken in InlineOffset order.
- Ellipsis, box and ::first-line band fragments are not stamped, so they are no leaves.
- Walk from a text leaf: a line-list leaf continues "next" into the annotation lists; an annotation leaf stays in its own list. Stop at the first non-skip leaf j; if none, true.
- Scope (inline box's `CursorForDescendants`): if j found, walk the DOM ancestors of p (html.LayoutTreeBuilderTraversalParent) that have an open tag on this line (line.Results, ruby sub-lines, enteringSpanStack) and do not contain every leaf from p to j (an annotation leaf is in none of the line's boxes). If any such box has a fragment, return true, else false.
- A box has a fragment if `inlineBoxPaintsOrContains(style, node)` or Blink's rule, now computed from the items (the open tag has no LayoutNode): margin or padding; directly in it an AtomicInline or BlockInInline item, or a child OpenTag with margin, vertical-align != baseline or another primary font height (`(&LayoutView{fonts: fonts}).PrimaryFontHeight`, which reuses the one definition). Scan from `r.ItemIndex` (check `Items[idx] == r.Item`); compute lazily and memoise, since a map of all nodes per line was quadratic before. `hasMargin` / `hasPadding` move from render.go to layout.
- render.go then keeps only the width measuring: remove spaceSkipLineEnds, spaceSkipScope, inlineElementNodes + Renderer.inlineNodesBelow (reset in beginPaintPass), hasBoxFragmentInBlink, hasMargin, hasPadding (check other users), isFirstLineBand; keep containingLineBox if still used.
- Unchecked edge: an inside list marker is not a leaf in Blink (`IsListMarker`); see how louis14 represents it (render.go today treats its text as ordinary text).

## Measured (Chrome 159, underline x extents, Ahem 20px, skip `start end`, head = 8f7644aa)

- Bug 1, `XXX   <wbr>XXXXX`, 100px pre, line 1: Chrome [0,120), head [0,60), master [0,120); line 2 all [0,100). Regression against master: must be fixed before merge.
- `XXX   <wbr>` (nothing after): Chrome [0,120), head [0,60), master [0,60).
- Bug 2, rtl bidi-override `"   XXX   "`, 400px pre: Chrome [280,340), head [340,400), master [220,400).
- The narrowed test row: `"   XXX "` (same setup): Chrome [320,380), head [340,400), master [260,400). RESTORE this row in pkg/render/text_decoration_skip_spaces_test.go (I narrowed it to `"   XXX"`, which was wrong).

## Exact next step

1. Add the RED tests in pkg/render (bug 1, bug 2 row, restored `"   XXX "` row) and a pkg/layout test for the walk; see them fail for the right reason on 8f7644aa; /simplify; commit; push.
2. Implement the design above.
3. Investigate bug 2 from Blink's code (SplitTrailingBidiPreservedSpace, line_breaker.cc:2758-2853 @ a9f50e52, against louis14 splitTrailingBidiPreservedSpace: levels / item segmentation). If the cause is in a file not lent, keep the Chrome value as a named known difference and report file:line + fix.
4. Gate (css-text css-text-decor css-ui css-pseudo css-writing-modes css-ruby, `MAX_SLOTS=2`; all six were clean at 8f7644aa), scratch merge with #778 head ab63f6bb2288c756e5bad79c18d7862cfe468ca4, /code-review on PR 782, rewrite the PR text (it still has the "Not ready to merge" section).
