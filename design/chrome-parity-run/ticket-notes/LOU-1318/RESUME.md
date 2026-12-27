# LOU-1318 resume
- Worktree: /home/ubuntu/.t3/worktrees/louis14/t3-bad38570-6d9dc525b53d59ec, branch feat/LOU-1318-popover, base 2c99ef17
- State: survey done; Chrome 159 behaviour dump in ~/lane-scratch/lou-1318/probe/out.txt (all.html)
- Base: selectors/popover-open-with-has-sibling-selector FAILS (6800 px)
- Next: RED tests (pkg/js/html_element_popover_test.go, pkg/css, pkg/html), then implementation (pkg/js/html_element_popover.go, PopoverData on html.Node)
- RED tests committed (944ba6463359bad39c54e203e026ee785c56aec5); scenarios pkg/js/testdata/chrome159/popover*.js, re-record with ~/lane-scratch/lou-1318/record.sh. Next: implement pkg/js/html_element_popover.go, Node.popover data, matcher, UA rule.

## Implementation written (uncommitted at the time of this note, on 944ba646)
TestPopover, TestPopoverEvents, pkg/js, pkg/css, pkg/html green. Next: /simplify, commit, gate, push, PR, /code-review high.
Follow-ups seen: DOMException.code (dom_animation.go namedError), getBoundingClientRect stub, used width/height border box in getComputedStyle, initial position/background-color "", input overflow "", 13.3333px control font, on*toggle content attributes (event_target.go eventHandlerContentAttributes).

## a66bce95: implementation committed (not pushed)
Gate running into ~/lane-scratch/lou-1318/gate-a66bce95 (exits.txt, *.log). Never edit the tree until it ends. Next: push, PR, link_pull_request, /code-review high.

## PR #804 open (head a66bce95), gate PASS on all 5 sections
Next: /code-review high (max 3 rounds), fix real findings, regate if the head changes, final report. Do not merge.

## Review round 1 fixed (4522ad2b RED, 3a932f84), round 2 fixed (RED + 928935cb, pushed)
Gate PASS on 928935cb, all 5 sections (~/lane-scratch/lou-1318/gate-928935cb), merge-base 2c99ef17. PR body updated.
Next: /code-review high round 3 (LAST). Real findings left after it: stop and report. Then clean up ~/lane-scratch/lou-1318, final report. Do not merge.

## Review round 3 (last) on 928935cb: findings are real, NOT fixed. STOPPED per COMMON.md Finish 4
Head 928935cb31b07909b6b9e2f0a698f15594f311bf, pushed, gate PASS, tree clean, PR #804 lists the open findings. Do not merge without the orchestrator's decision.
Open: (1) onbeforetoggle returning false must cancel [event_target.go fireEventListeners, not held]; (2) passive listeners [event_target.go]; (3) body/window onload+onerror one slot, body onload attribute; (4) popover members on HTMLElement.prototype; (5) details > summary:first-of-type[popover] display:list-item [cascade.go, held].
Repro script and Chrome 159 log: ~/.claude/ticket-LOU-1318/round3.js / round3.txt
Next: orchestrator decides (hand out event_target.go, or follow-up tickets).

## RE-PLAN 1 (orchestrator, thread c2821784): continue from 928935cb, same branch
Fix: (1) handler return value for every event handler attribute (JSEventHandler::InvokeInternal, incl. onerror/beforeunload specials), (2) passive listeners, (5) summary popover by UA specificity. NOT: body/window slot (but put right anything the merge-base had right for body.onload/onerror), HTMLElement.prototype.
Now also hold pkg/js/event_target.go. Gate: selectors css-cascade css-position css-display css-pseudo css-ui css-values css-images, baseline-2c99ef17, keep merge-base. Then /code-review high 804, max 3 rounds; findings on untouched code or left-out features are follow-ups. Update PR, report. No merge.

## Re-plan 1, committed 2026-12-26
Head ce6b95da (pushed): 180b3992 refactor, 22751d9d RED, ce6b95da implementation. js/css/html unit tests green.
Running: gate (8 sections) into ~/lane-scratch/lou-1318/gate-ce6b95da, /code-review high 804 round 1 of 3 for this plan.
Then: update pr.md + `gh pr edit 804`, clean up ~/lane-scratch/lou-1318 (base worktree, mazzy link, r4), final report. Do not merge.
Gate on ce6b95da: PASS on all 8 sections. Review round 1 of this plan: 7 findings, 3 fixed (composed, citations, handlers on text nodes), 4 follow-ups.
Head now 43d95ad9 (pushed). Running: gate into gate-43d95ad9, review round 2.
Gate on 43d95ad9: PASS, 8 sections. Review round 2: 3 findings, all fixed + orchestrator's cancelable remark, in 97ee60d5 (RED) and 91580977 (pushed, head).
Running: gate into gate-91580977 (a-d .exit files), review round 3 (LAST of this plan). Real findings left: stop and report. Then PR body, cleanup, report. No merge.
## DONE for re-plan 1: head 91580977 (pushed), gate PASS 8 sections (gate-91580977), review round 3: 0 important, 2 nits open (ToggleEvent members own properties, String(event)), 1 pre-existing (delete window.document crash). PR body updated, scratch cleaned. Waiting for the orchestrator to merge.
