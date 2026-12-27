# LOU-1192 (with LOU-1429) - state 2026-12-26
Branch feat/LOU-1192-frame-event-loop, head b8cfdbf3 (= origin/master at the cut). No commits, nothing pushed, tree clean.
STOPPED after the survey: the target test needs pkg/js/dom.go outside windowProxy.

## Checked by running (probe on layoutNestedDocument's style call, scratch tests; all reverted)
- clientHeight: louis14 has no clientWidth/clientHeight on elements ("clientHeight" in documentElement = false).
  Test frame AND ref frame read documentElement.clientHeight: NaN -> animate() stops; green box stays 40px high;
  ref posts testEnded before finishedResizingFrame, so no screenshot by message. Chrome 159 reads 600x200 in the same frame.
  Needs elementAccessor.builtInMember + the Has list in pkg/js/dom.go (not lent).
- vh in the frame = frame content box (20vh of 200 = 40px, innerHeight 200): correct already.
- (a) frame does not live on: only script, 0 ms timer, load ran; 20 ms timer and rAF never, with the page waiting 900 ms.
- (b) no transitionrun/transitionend in the frame.
- (c) styles per page layout pass, with sizes:
  plain/block/table/float/abspos 1 | page scrollbar 400x200,392x200 | auto scroller 300x200,285x200
  flex row 700x150,700x300 | flex column 300x300,800x300 | grid 400x300,400x150,400x300
  So swapping in ApplyStylesAndTransitionsToDocument on the lent line would start vh/vw transitions from
  intermediate sizes in every pass of flex/grid/scrollbar pages. Needs one transition-running style pass at the final size.
- Chrome 159: event.source === iframe.contentWindow, event.source === parent, isTrusted true, origin "null" for file: pages.
  dump mode logged no rAF or transition events from the file: frame; cause not checked.

## Not done
RED tests, implementation, gate, PR. Blink read: only local_dom_window.cc postMessage part (b159).
Scratch: ~/lane-scratch/lou1192

# Part 2 in progress (2026-12-26): LOU-1192 alone, branch feat/LOU-1192-frame-event-loop
Order from the orchestrator: (1) this PR: shared loop + parent/top/postMessage; (2) clientWidth/Height own PR after LOU-1318 merges; (3) LOU-1429 after LOU-1513 merges.
Chrome measurements: ~/lane-scratch/lou1192/c159/{a,b1,b2,s2,u,r}.html (run with chrome159.sh dump).
- top: parent===window, top===window (unforgeable), frames===window, frameElement null, origin "file://"; removed frame: parent/top/frameElement null, closed true, length 0, postMessage no throw, timers/rAF/messages never run.
- order: page script; ready posts and 0-timers are one FIFO; page load event BEFORE the frame's timers and messages; frame's load event before the page's.
- rAF: page, then frames in tree order, in one animation frame.
Design: type eventLoop (event_loop.go) shared by pointer by all Engines of a page (engines[0]=page); one heap of delayedTask{due,seq,engine}; Execute = page wrapper + load(doc) used by loadChildFrame; frames destroyed (contextDestroyed) at page end or when detached; dom_window.go (parent/top/frames/length/origin/frameElement/closed/postMessage on global object and on windowProxy; WindowProperties dynamic object in the global's prototype chain for window[0] and names - goja probe OK); message_event.go; serialized_script_value.go (runtime-neutral clone).

# For LOU-1429: styles per page layout pass measured
plain/block/table/float/abspos 1 pass; page scrollbar 400x200,392x200; overflow:auto 300x200,285x200; flex row 700x150,700x300; flex column 300x300,800x300; grid 400x300,400x150,400x300.
(Blink's frame-tree style and lifecycle: see below when added)
Blink (core/frame/local_frame_view.cc @ feb46ee8 / @ a9f50e52): UpdateStyleAndLayoutIfNeededRecursive :3687 / :3340 updates this frame's style and layout, THEN recurses into child frame views (:3719 / :3372). So a child's style runs once, after the parent's whole layout (all flex/grid/scrollbar passes), at the frame's final size. Called from RunStyleAndLayoutLifecyclePhases :3069 / :2748.

# State 2026-12-26, later: implemented, rebased on cc06eba0 (#804 and #805 in)
Commits: 63fe6f90 RED, 68a3d342 implementation (MessageEvent on the shared Event prototype included). NOT pushed since the rebase:
  git push --force-with-lease=feat/LOU-1192-frame-event-loop:8ae8b0830b6e3ee8aebecaa40f88b824f73274d0 origin feat/LOU-1192-frame-event-loop
Tests: ~/lane-scratch/lou1192/jstest.sh <worktree> (462 pass).
Gate on 68a3d342: ~/lane-scratch/lou1192/gate.sh <worktree> <1-4> ~/lane-scratch/lou1192/gate-68a3d342 (4 parts; log in <out>/<part>/gate.log). Baseline scratch/baseline-cc06eba0.
Next: push, PR, link, /code-review high (max 3 rounds), report; do not merge.
clientWidth/clientHeight is LOU-1528, another lane.

# State 2026-12-26, final for part 2 (replaces "NOT pushed" above)
Pushed; PR https://github.com/iansmith/louis14/pull/806, head 24e5de12, merge-base cc06eba0, not merged (the orchestrator merges).
467 pkg/js tests pass. Gate on 24e5de12: 4 parts, exit 0, no new failures (26 sections).
/code-review high: 3 rounds used. Round 3's six findings are OPEN, listed in the PR body under "Review"; 1 (contentWindow during navigation) is the important one, 6 (nil engine in namedError) came with 24e5de12.
  Fix idea for 1: base closed/parent/length on the frame owner element being in the document, not on the old document being attached.
If fixes are asked for: RED test, /simplify, jstest.sh, commit, push, gate again.
Tools kept in ~/lane-scratch/lou1192: gate.sh, times.py, jstest.sh, chrome_rt.sh + rt_server.py (Chrome 159 in real time: animation events do not fire under virtual time; useful for LOU-1429), c159/, blink/, probe/.
Next, only when told: LOU-1429, after LOU-1513 has merged.

# State 2026-12-26, round 3 findings fixed (replaces "OPEN" above)
Pushed head fbac5ce4 (8fec932c RED, fbac5ce4 fix), merge-base cc06eba0, not merged. All six findings fixed, none refuted.
474 pkg/js tests pass; gate on fbac5ce4 for the 10 sections asked: exit 0, no new failures. Tool: ~/lane-scratch/lou1192/gate10.sh.
Next, only when told: LOU-1429.
