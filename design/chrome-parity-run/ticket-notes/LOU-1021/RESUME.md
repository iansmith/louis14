# LOU-1021 (PR 2 of lane 2) - state 2026-12-27, DONE, waiting for the orchestrator's merge
- PR https://github.com/iansmith/louis14/pull/850, branch feat/LOU-1021-underline-position, 12 commits, head ddfcffe66be3cc69c62caaa1a577af4a968a7ab7 (pushed), merge-base = origin/master 389ddd495952320443cf753fe2c59f5fe306f676.
- Gate: exit 0 in 4 runs over 25 sections on that head; logs ~/lane-scratch/lou1021/gate/{a,b,c,d}.log. FIXED 1 (text-underline-offset-variable), no new failure.
- /code-review high: 2 rounds; round 2 found no bug from this PR.
- PR body source: ~/lane-scratch/lou1021/pr/final.md (uploaded; holds the follow-ups).
- If #848 (lane 1, ruby) merges first: rebase, re-run the ruby cases, re-gate, review again. Its rewrite touches inline_layout_ruby.go.
- Decisions: text-underline-offset-calc left to LOU-662; rtl line of several fragments keeps its outer edges (Chrome 160-300 for -10px, orchestrator's option A); no fallback for a nil SourceStyle (cannot happen).
- Do not merge from this lane.
