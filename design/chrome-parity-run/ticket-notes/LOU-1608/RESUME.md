# LOU-1608 resume (2026-12-27)
Worktree ~/.t3/worktrees/louis14/t3-54aece24-5bc3d4be71969372, branch fix/LOU-1608-stray-table-tags, rebased on 3dc70dad (merge-base). PR #866; origin branch holds 3f1ed1d9a4a4ea13dbeec50e801aa8f7fe98bebf (lease SHA).
Local, unpushed: 5 commits, head 561d5d250 (round 1 fix committed, cascade_test.go approved).
Gates of 561d5d250: both halves exit 0. Pushed, PR text updated. Running: /code-review high 866 round 2.
Next: read gates, push with lease, gh pr edit 866 --body-file pr.md, /code-review high 866 (round 2 of 3), clean up, report.


## 2026-12-27, after round 2
Head 739142283 pushed (RED 3ef29f9b2 + fix). simplify done. Gate of all 46 sections on it: gate4/gate5 (.txt) in ~/lane-scratch/lou1608. Then: PR text, /code-review high 866 round 3 (LAST; real findings go to the orchestrator, not fixed), clean scratch, final report.

## 2026-12-27, round 3 done: STOPPED
Head 739142283 has real regressions (list sent to orchestrator thread c2821784: foreign end tags ignored past open HTML elements; keygen/basefont/bgsound; void after a closed HTML sibling in svg; framesetOK not cleared in svg; plaintext+frameset). Asked for one more fix round; nothing changed until they answer. gate4 PASS; gate5 (second half) running. PR text on GitHub is for 561d5d250; draft pr.md (scratch) describes 739142283 without these findings. Probe cases: cmp/c15.py.

## 2026-12-27, round 4 (orchestrator's plan: outside table parts, frameset, </br> as on master)
Pushed 88da2efee RED + 2cb9a19d1 fix (head). Random comparison: no page lost against master. Gate of all 46 sections: gate6/gate7 (.txt) in scratch. Then: fill @@GATE@@ in pr.md, gh pr edit, /code-review high 866 on commits after 561d5d250. A page worse than master there: do NOT fix, report to orchestrator. Then clean scratch, final report.

## 2026-12-27, round 4 review done: STOPPED, waiting for the orchestrator
Head 2cb9a19d1, all 46 sections PASS. Review 4 found 5 causes worse than master, all confirmed, all already in 561d5d250, listed in the PR ("Worse than master"). Not fixed, as told. Cases: cmp/c23.json. Four of them (1, 2, 3, 5) belong to frameset/noframes, one to </br> after a start tag the tokenizer cuts at "<". Orchestrator's plan: cut the PR to the table-part tags, frameset to its own ticket.

## 2026-12-27, re-plan 2 of 2: PR cut to the table-part tags and <image>
Rebased on 6d0f001a2 (merge-base). Head 9299049a4f99d1b3015e7f5d94d61e979c2c9972 pushed. tokenizer.go is master's again.
Random comparison (201,000): equal 61,444 -> 80,577, lost 0, closer 43,794, further 493. Tokenizer cases (57,980): lost 0, closer 33,420, further 707.
Gate of all 46 sections: ~/lane-scratch/lou1608/gate8.txt, gate9.txt. Then PR text (pr.md, fill @@GATE@@), one /code-review high 866. A page worse than master: don't fix, report to the orchestrator.

For the follow-up tickets (tokenizer; frameset/noframes/</br>):
- frameset-and-br.patch: gives the removed code and tests back, on 9299049a4 (git apply). full-pr-before-cut.patch: the whole PR on 3dc70dad (= 2cb9a19d1). c23.*: the pages of review round 4 where that code was worse than master.
- Removed tests: TestHTMLTreeBuilder_BrEndTag, _UnmodelledBreakout, _FramesetInUnmodelledText, _LateFrameset (with lateFrameset, checkFramesetDropped, the frameset part of chromeTreeText).
- Removed rows: StrayTableTags: `frame` in the tag list, `<table><tr><td>a<frame>b<frameset>c</table>`, `<svg><frame>a</svg>b`; TableTagsInTemplate: `<template><frameset>a<frame>b</template>`; TableTagsInFragment: div `<frameset>x<frame>y`, the context frameset, s:g `<frameset>a`; TableTagsInXML: the frame/noframes part; ForeignElementsAreNotInScope: keygen, basefont, bgsound; pkg/js `a</br>b`; pkg/visualtest "text after a frameset", "br end tag".

## 2026-12-27, last review done: STOPPED, waiting for the orchestrator (who asks Ian)
Head 9299049a4, all 46 sections PASS, PR text up to date. The review found 3 causes worse than master, all confirmed, not fixed: `<table/>` or `<template/>`; a <li>/<dd>/<dt> in a cell of a table inside such an item; the newline after `<pre>` + a dropped tag. Pages: c25.*. Tried remedies (not applied): worse-than-master-remedies.patch. With them all pages of c25 but the `<tr/>`, `<td/>`, `<tbody/>` ones equal Chrome, nothing lost in 288,980 pages. Ignoring `/>` on tbody/tfoot/colgroup too would lose 15 of 10,000 (foster parenting).
Also: wrong Blink range in comments (1199-1213 and 1199-1212 -> 1199-1211; 1493-1740 -> 1501-1740).
