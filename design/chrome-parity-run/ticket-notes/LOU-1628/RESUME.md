# STATE 2026-12-27: head c648808fb pushed, gate 46 sections PASS, PR text current. Limited review found 2 real bugs in domainAndRegistry (wildcard-suffix parent; x/net list of 2023-08). STOPPED: waiting for Ian via the orchestrator (A merge + follow-up ticket, B third re-plan). No code edits, no merge.
# LOU-1628 (lane 4), state 2026-12-27, after the CanNavigate fix
NEWEST STATE (the lines on head, gate and the open finding further down are older):
- Rebased onto 438e369a1; CanNavigate fix = 5044557f7 (RED) + ca09068aa5f1d05578b5e53aa522fd4f65511716 (pushed head).
- Gate of 46 sections on ca09068aa: ~/lane-scratch/lou1628/gate/{a4,b4}.txt (last line "exit N"). Do not touch the worktree while it runs.
- Limited review done: two wrong SecurityErrors: (1) registrable domain, golang.org/x/net/publicsuffix is there already; (2) opaque origin inherited by srcdoc/about:blank inside data: needs a nonce in weborigin.SecurityOrigin. Asked the orchestrator: fix both here (recommended) or follow-ups. WAITING for the answer.
- Follow-up found: location="foo.html" or "" in a data: document must throw SyntaxError "'' is not a valid URL." (Chrome 159); nothing happens here nor on master.
- PR text not updated yet for this fix ("Open before merge", tests, review, nits, follow-ups).

Two PRs (orchestrator thread <id>). Never merge; the orchestrator does.
- PR 1 = https://github.com/iansmith/louis14/pull/869, branch feat/LOU-1628-frame-navigation, head 0af3ce0053e3ff3eeab9de6a97f64b7a125d0a88, merge-base 2d1ce1374. Pushed, clean.
- Gate on that head, 46 sections: PASS, exit 0, no new and no fixed failures. Unit tests of js, layout, html, url pass. -race not runnable (no C compiler).
- Reviews: 3 of 3 rounds used. OPEN, important, confirmed by a probe: no LocalFrame::CanNavigate check, so a cross-origin sibling can navigate a frame. STOPPED there, waiting for the orchestrator's answer.
  Planned fix: in location.setLocation (pkg/js/dom_location.go), before the valid-URL check and for fragments too, throw SecurityError
  "Failed to set a named property 'href' on 'Location': The current window does not have permission to navigate the target frame to '<url>'."
  unless the target is the script's own frame, or the target or an ancestor of it has the script's origin.
  Chrome page: ~/lane-scratch/lou1628/cn/sib2.html (file: page; `x.location = u` and `x.location.href = u` give the same text).
  Blink @ feb46ee808abee961e9321277b70b55697d3f8ad: location.cc:293-302, local_frame.cc:2188 (CanNavigate), :2159 (CanAccessAncestor).
- Nits from round 3: Location of a removed frame can be set (Blink returns early, IsAttached); OnFragmentDirective called on the script's engine; about:blank#x in a page without URL.
- Limit kept: about 120 frames added one after the other (whole-page layout per load; 400 would take 24 s).
- PR text source: ~/lane-scratch/lou1628/pr.md. Unit tests: runall.sh there. Gate lists: /tmp/a, /tmp/b.
- PR 2 (globals across windows, design (a)): cut from master after PR 1 is merged.
- Clean up at the end: ~/lane-scratch/lou1628, git worktree ~/lane-scratch/lou1628/base, /tmp/{e,f,g}*.py, /tmp/{a,b,r1,r2}.
