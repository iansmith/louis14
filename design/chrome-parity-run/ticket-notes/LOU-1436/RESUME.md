# LOU-1436: DONE except merge (2026-12-24)
PR https://github.com/iansmith/louis14/pull/778, head ab63f6bb, merge-base 6b6ecef9, gate h3 exit 0 (3 parts), 3 of 3 review rounds used.
Open for a decision: two real findings of round 3, same on master (min_max_sizing.go: clamp before text-indent; line_breaker.go shapeLine: letter-spacing between tabs).
Everything below is the state at the earlier stop; its State and Next steps are done.

# RESUME: LOU-1436 (T3 part (d), inline control items)

Stopped 2026-12-24 at Ian's request, passed on by the orchestrator (T3 thread `<id>`).
Read first: `~/.claude/ticket-LOU-1436/PLAN.md` (vetting log, items, stand-ins, exclusions), then
`/home/ubuntu/louis14/docs/plan-2026-12-22/briefs/{COMMON,T3}.md` (T3: part (d) and the last section).

## State
- Branch `refactor/LOU-1436-control-items`, head `42750c0014cab5f242e445e92390d01889dc3552`, pushed. One commit: WIP, RED tests only.
- Merge-base `51e28a52d2148bba0b8f00484b9c7945a788fca3` (= origin/master at the stop). Baseline: `/home/ubuntu/louis14/scratch/baseline-51e28a52`.
- Worktree `/home/ubuntu/.t3/worktrees/louis14/t3-ccef0c4b-8bd726fa99565212`, clean. The branch's upstream is `origin/master`: always `git push origin refactor/LOU-1436-control-items`.
- No PR, no gate run, no review round. No process of mine is running. **No product code is written.**
- `/simplify` was not run on the WIP commit: run it on that diff before the next commit.

## Done
- Survey of Blink's callers at both SHAs, design, Chrome 159 measurements.
- `pkg/layout/control_items_test.go` (new) and `TestLineTruncator_Tabs` in `line_truncator_test.go`. Full output: `tools/red-wip.txt`.

| Test | State | Why |
|---|---|---|
| TestControlItems | 15 cases red | tab runs and generated opportunities are not items yet |
| TestGeneratedBreakOpportunityPositions | 16 red (12 small, the 4 paragraphs), 3 guards green | no AppendGeneratedBreakOpportunity |
| TestTabItemPositions | 1 red (break-spaces min-content, 30 instead of 80), 12 guards | tab is part of the word |
| TestTabAndRubyOverhang | 6 red, 5 guards | 5 are overhang; the 6th (`<ruby>X..</ruby>⇥X`) is only the test helper `linePositions`, which measures a tab from the line's first text: louis14's pixels already equal Chrome's. It turns green once the tab is its own box; name it a guard in the report |
| TestLineTruncator_Tabs | 15 red, 1 green (`XX⇥XXXX` rtl 100px) | kept text measured without tab stops; `<b>⇥</b>XXXX` at 60px panics |
| TestDecorationOverTab | green guard | must stay green with three boxes |

The rest of `pkg/layout` is green. Only `pkg/layout` was run, not the other packages.
Expected values are Chrome 159's, except TestControlItems, which states Blink's items as read from the source.

## Files I may change
- Mine: `pkg/layout/{inline_item,line_breaker,line_breaker_ruby,inline_item_result,line_info,bidi,layout_text,ruby_utils}.go`;
  `min_max_sizing.go` except `measureGridMinMax` and the import block's `slices` line (LOU-1434, PR #776);
  `inline_layout.go` only for what an item of a new kind needs, and comments (no moves); one comment in `pkg/text/text_break_iterator.go`; tests.
- Lent until my PR merges, line numbers on 51e28a52: `inline_decorating_box.go:84, :168`; `inline_layout_ruby.go:358, :362`; `line_truncator.go:261` and its functions `OffsetToFit`, `TruncateText`, `keptText`. Nothing else in those three files.
- Not mine: `engine.go`, `layout_tree_builder.go`, `intrinsic_sizing.go`, `grid_*.go`, `pkg/render/`, `pkg/css/`, `pkg/svg/`. If one has to change: stop and report file and lines.

### The orchestrator's conditions
1. New unexported InlineItem method: only a tab counts as text. A forced break must still answer `isFirstChild` in TruncateChild (line_truncator.cc:593-595 @ feb46ee8); `<wbr>`, a generated opportunity and other flow controls must not match. Comment citing both SHAs; a unit test over every item type and TextType.
2. Go through all ~28 `InlineItemText` tests and the `case InlineItemControl` branches (inline_layout.go:3250, :3784, :4313; line_breaker.go:746, :1219, :2169, :2706, :3105, :3377; ruby_utils.go:1743, :1836, :1910, :1951) and decide each on purpose.
3. RED tests for the five lent places with Chrome 159's values; name the ones that are already green as guards.
4. (Replaces his earlier condition 4: "B".) Fix the n = 0 panic for every kind of child: empty text of width 0. Unit test reaching it without a tab if any input can, else say so. Tab stops are measured from the position the line breaker used, so text-indent and `LineOffsetForTextAlign` do not move them; the kept width of all clusters equals `child.InlineSize`; reuse the `measureTextWithTabs` arithmetic, no second copy.
5. Gate includes css-text-decor, css-ruby, css-ui, css-overflow (already in `tools/gate.sh`).
6. Final report: notes (a) and (b) below with measurements, and the LOU-1417 / LOU-1418 answer. Don't widen the PR for what is still open there.
7. I never merge.

## Design
- `InlineItem` gets the control character (`'\t'` or U+200B) and `isGeneratedForLineBreak`; method e.g. `hasTextFragment()` = text item, or control character is a tab.
- Extract `appendBreakOpportunity` from the `<wbr>` branch (inline_item.go:428-444); use it in `appendGeneratedBreakOpportunity`.
- Collapse branch of `collectTextNode`: where the text starts with collapsible space that collapses into a space of an item that does not wrap (and is not a forced break), and this text wraps, append the generated opportunity; it is the ELSE of the segment-break removal (inline_items_builder.cc:848-886 @ feb46ee8). Not at the paragraph's start.
- Preserved branch: write pieces, namely the leading spaces of a line as an item followed by a generated opportunity (only spaces, only at the text's start or after LF, only where the style preserves and wraps), tab runs as control items, and text. CR and FF stay as they are.
- U+200B controls are opaque to collapsing (skipped); a tab is not collapsible and ends the search as "preserved".
- The breaker's handleControl passes a tab to handleText, width computed as today. Shape result, Font::TabWidth and paint stay with T6.
- `commitPendingEndOverhang` (ruby_utils.go ~:1935-2010): under auto a control gives 0; under `spaces`, `min(item size, pending)`, with pending reduced. Update its doc comment.
- Truncator: a tab item holds only tabs and ends at a stop. With stop interval T and n tabs, the leftmost (partial) tab starts at `n*T - child.InlineSize`. Kept tabs that include the leftmost one are measured from there; kept tabs that do not are k*T. `<b>⇥</b>XXXX` at 60px then keeps the whole tab (offset 0 becomes 1), as Chrome.
- Stand-ins that go: `generatesBreakOpportunityAt`, `shapedTextEnd`, `joinLeadingPreservedSpaces`. `startsAfterBreakOpportunity` calls the first and must stay true after a U+200B control. Check `css-text/white-space/pre-wrap-018` afterwards.

## Chrome 159 measurements (10px Ahem; other values are in the tests)
Script: `/home/ubuntu/lane-scratch/plan-2026-12-22/chrome159.sh dump|shot`.
- Truncator values: all in TestLineTruncator_Tabs. Rtl `X⇥⇥XXXX` at 120px is explained: the leftmost tab is the partial one, so the kept tab is 80 wide (30-110) and the ellipsis is at 20-30.
- Note (a), stays with T6: Chrome does not paint an underline under a tab (text_fragment_painter.cc:405-407 @ a9f50e52). `<u>XX⇥XX</u>`: Chrome 0-20 and 80-100, louis14 0-100. Insets only at the ends: `X<u inset 4px>XX⇥XX</u>X` 14-30 and 80-96; `X<u>XX⇥</u>X` 14-30; `<u>⇥XX</u>X` 80-96.
- Note (b), its own ticket later: a relative span inside a ruby base (`<ruby><span rel>XX</span><rt>Y</rt></ruby>`) does not move the annotation in Chrome (Y stays at 5,0); louis14 moves it, and TestRubyRelativeOffset pins that. A relative span around the whole ruby moves both in each.
- Ruby, not for this PR: `X<ruby>⇥<rt>Y</rt></ruby>X`: Chrome X at 80 and Y 40-50, louis14 90 and 45-55 (stop measured from the base's start; T6). `XX <ruby>⇥X…` at 40px: 5px vertical difference on line 2, not checked without a tab. `ruby-overhang:none` acts like `spaces` in Chrome.
- n = 0 without a tab: no page input found. Letter-spacing cannot reach it, because louis14 also drops the spacing after a span's last letter in layout. Own bug: `<span style="letter-spacing:20px">XX</span>XXXX`: Chrome's next text at 60, louis14 40; single X: 30 and 10.
- CR/FF: zero width in Chrome (HandleEmptyText), a 10px glyph in louis14; own ticket.

## Next steps
1. `git fetch`; if master moved, merge it in (the branch is pushed) and use the new merge-base's baseline.
2. Finish the RED tests: new expectations in `canBreakAfterCases` (inline_item_result_test.go ~:78-90, leading preserved spaces become an item followed by `~`; `describeResults` must print a tab control as text); a unit test that calls the truncator directly with a one-character first child whose InlineSize exceeds its measured text (n = 0). `/simplify`, commit.
3. Implement as designed; unit test of the new method (cannot compile before it exists, so it goes in this commit). Left-overs of #775: citation near `text_break_iterator.go:538` (`:270-387 @ a9f50e52, :289-406 @ feb46ee8`); comments naming removed helpers at `inline_layout.go:~3453-3456` (rewind now rebuilds line.RubyColumns), `inline_layout_test.go:~688, 715`, `list_marker_pipeline_test.go:~323`, optionally `line_breaker_continuation_test.go:124`. `/simplify`, commit, push.
4. Compare base, head and Chrome on generated paragraphs, in content and min-content; extend the generators (`tools/x/ord*.py`) with tabs, `<wbr>`, nowrap boxes and preserved spaces. A case that was right on the merge-base and is wrong on the branch blocks, unless shown to be T6's. Pixel comparison of the lent places: `tools/five/shots.py`.
5. LOU-1417 (`10|overflow-wrap:anywhere;word-break:break-all|。、a`) and LOU-1418 items 1-11 against Chrome on master. **Not checked yet.** From reading only: items 1 (its loop), 2, 3, 8 look moot since #775, 4 looks fixed, 5 still applies, 6, 7, 9, 10, 11 are open questions.
6. PR against master and link it, gate (`tools/gate.sh <tag>`, three parts, all exit 0 on the final head), `/code-review high` up to 3 rounds, report. List for the report: summary in PLAN.md and the T3 brief.

## Tools
Working copies are in the session scratchpad (`S` in `~/.claude/ticket-LOU-1424/env.sh`), which a reboot can clear. Scripts, case files and generated sets are saved in `~/.claude/ticket-LOU-1436/tools/`; the binaries are not. The scripts have the scratchpad path in them. Rebuild with `bash $S/x/build.sh base <tree at the merge-base>` and `bash $S/x/build.sh head`; for the pixel comparison, `go build -o $S/five/render_head ./cmd/l14render-file`.
Chrome's text dump gives wrong x positions inside justified ruby bases: use the pixel comparison there.

## Open questions
- None that block. To settle while implementing: whether a block-in-inline item as the item to collapse with also gets the generated opportunity (Blink's condition allows it), and whether `XX <ruby>⇥X…` at 40px differs without a tab too.
- LOU tickets cannot be linked with `link_issue` (GitHub issues only).
2026-12-26: rebased on f70a36c1 (local), RED commit for painter/letter-spacing made; implementing.
2026-12-26: implementation commit 1352fee9; next: push, skip-spaces + 13 tests, gate
2026-12-26: tab stops in the block's font committed and pushed (817fd20a); paragraph sets REG 0; next: gate, review, PR text, report
2026-12-26: review done (0 regressions; negative stops + citation fixed); gate of 51dc4934 running (tools/gate2.sh)
2026-12-26: DONE. head 51dc4934, gate exit 0 (15 fixed, no new failure), PR text updated, reported; do not merge
