# LOU-1118 (lane 4) — resume notes
Worktree /home/ubuntu/.t3/worktrees/louis14/t3-01e5f72c-8f6ec5b4af0ba4c3, branch feat/LOU-1118-inner-editor. Orchestrator thread <id>.
DONE: survey, Chrome measurements (scratch /home/ubuntu/lane-scratch/lou1118), RED commit.
NEXT: implementation. Files allowed: those of brief C19 + html/dom.go (IsReplacedElement), text/typeface.go (fields+parse; #846 clash: rebase after it merges, add fields to makeClone + variable font test), layout/layout_text.go (-webkit-text-security).
DESIGN: inner editor alone (a div) in the UA shadow root for text/search/tel/url/email/password/number; new files html/text_field_input_type.go, css/text_field_style.go, text/char_width.go, layout/layout_text_control.go; Range.TextControl = the input.
Width = ceil(avg*size + max(0, maxChar-avg)), font size cut to 1/100 px (font_description.cc:274-282 @ a9f50e52).
FOLLOW-UPS: placeholder, spin buttons, search cancel, datalist arrow, date/time/color/file, selectionStart/End, field-sizing, Arial for other controls, native thin border, 1/100px font size cut everywhere, whole-pixel glyph advances, input.value unsanitised, email punycode.

## 2026-12-27 later
- Rebased on c37c4e90a (#846). HTML+CSS half committed as WIP 771950aae (unpushed). Next: text (typeface fields, char_width.go), layout, js, render.
- Follow-up found: number field with min, max and step (not "any") is sized by its digits plus a 15px spin button in Chrome 159 (20px Ahem, min=0 max=100: 75x20; ours 400x20) (NumberInputType::GetSizeWithDecoration, number_input_type.cc:190-219 @ feb46ee8).

## 2026-12-27, gate
- Implementation is ONE commit 0ed72d253 on RED 3d51be768, base c37c4e90a (was WIP 771950aae + e29b0d5c6). Not pushed. Simplified.
- Gate running from the tree: /home/ubuntu/lane-scratch/lou1118/gate/{a,b,c,d}.log (run.sh). DO NOT edit the tree meanwhile.
- Generated comparison: 98 cells, 94 mismatches before, 10 after (6-7 date/time/file kinds out of scope, 3 Hebrew text).
- NEXT: cost measurement (base must be c37c4e90, built from a detached scratch worktree), push, PR, link, /code-review high, report. Do NOT merge.
- To say in the PR: one row (direction:rtl with an LTR value) of the RED caret test was taken out, Chrome 203, ours at the text's left (AdjustInlineCaretPositionForBidiText).
- Gate on 0ed72d253: a PASS, c PASS, b 1 new failure (css-ui/input-security-none-sensitive-text-input: Chrome 159 locally fails it, no wpt.fyi result), d 2 new (css-overflow/scrollable-overflow-input-001/-002, Chrome passes; need input.scrollLeft -> inner editor in js/dom.go and top-level await of module scripts in html/parser.go, both held: asked the orchestrator, waiting; working prototype in lane-scratch/lou1118/newsrc).
- Orchestrator approved edits in js/dom.go (scroll offset on the inner editor) and html/parser.go (module scripts await). Done: a130206c8 RED, 6372a8198 implementation (HEAD). Next: cost again, gate 22 sections + css-logical on 6372a8198 (only allowed new failure css-ui/input-security-none-sensitive-text-input), push, PR, link, /code-review high.
- Cost on 6372a8198 within ±0.4 %. Gate on 6372a8198: a, c, d exit 0; b exit 1 only for the accepted css-ui test. PR #849 opened and linked (body source: lane-scratch/lou1118/pr.md). Next: /code-review high round 1 (max 3), fixes, affected gate sections, final report. Do NOT merge.
- Review round 1: 4 real findings fixed (793160d5b RED, 40a4e4163 implementation = HEAD, pushed). Approved by the orchestrator: css_properties.go, style.go, css_parser_fast_paths.go, computed_style.go lines. Its rule: anything else about -webkit-text-security outside text fields is a follow-up, without asking. 98 cells: 9 mismatches. Running: gate a-d on 40a4e4163, /code-review round 2. Then: cost, pr.md gate table (head!), gh pr edit 849, delete scratch, final report. Do NOT merge.
- Gate on 40a4e4163: a, c, d exit 0; b exit 1 only for the accepted css-ui test. Review round 2: 1 real finding (focus() with unicode-bidi: plaintext), 2 nits. Orchestrator approved PhysicalFragment/Box.BaseDirection (layout_result, types, engine, inline_caret_position, js/element_client, ONE line in inline_layout.go).
- HEAD dd7c32056, pushed: d78e73996 + a9043b63a RED, d3be7fcee nits, dd7c32056 BaseDirection. LastLogicalLeaf stays by the block's direction (inline_cursor.cc:1107-1120 @ feb46ee8), everything else by the line.
- Known: rtl plaintext block, "XX<Hebrew x2>XX" wrapping after the Hebrew, offset 4: Chrome line 1 x65; master line 1 x39, now line 2 x0. Both wrong; needs AdjustInlineCaretPositionForBidiText (follow-up).
- Running: final gate a-d on dd7c32056 (a has css-writing-modes too; logs of the earlier gate in gate/round2). DO NOT edit the tree meanwhile. Then: pr.md gate head/table, gh pr edit 849, /code-review high round 3 = LAST: real findings are NOT fixed but reported to the orchestrator with causes. Then delete scratch, final report. Do NOT merge.
- Final gate on dd7c32056 done: a, c, d exit 0; b exit 1 only for the accepted css-ui test. PR body updated. Running /code-review round 3 (last).
- Review round 3 on dd7c32056: 3 real findings, all confirmed in Chrome 159, NOT fixed (orchestrator's rule), reported. Cause: no cached selection per text control (Blink text_control_element.cc:693-702, 923-927; text_field_input_type.cc:209-211; html_input_element.cc:1374-1396, 362-391, all @ feb46ee8), and input.value is stored as the attribute. Pages and probe: round3/. Gate logs: gate-dd7c32056/. PR text: pr.md. Scratch deleted. Waiting for the orchestrator's re-plan. Do NOT merge.
