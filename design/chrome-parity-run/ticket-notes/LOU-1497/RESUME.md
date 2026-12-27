# LOU-1497: done, waiting for the orchestrator's merge (2026-12-26)

PR https://github.com/iansmith/louis14/pull/793, head 5e8470d11ac475971651bc89ce0f6371ded52b94, css-text gate exit 0 on it, 3 of 3 review rounds used. The notes below are from the hand-over at 5e804b05 and are out of date where they give the state or the next step.

---

# LOU-1497: resume notes (written 2026-12-26, at the hand-over from Fable 5.2 to Opus 5.6)

## State

- Branch: `feat/LOU-1497-shaping-line-breaker`
- Worktree: `/home/ubuntu/.t3/worktrees/louis14/t3-f91d917e-b31754c5e23e08c0`
- Head: `5e804b05770fc89f881aa5360d75e9b9ceb123cd`
- Merge-base with `origin/master`: `79207eb8b77f8443e451f211e7a361ef5165adb3` (fetched 2026-12-26; `origin/master` was still there)
- Commits on the branch: `0098d0f7` (RED tests), `5e804b05` (implementation)
- **Pushed: nothing.** The branch does not exist on `origin`. No PR.
- Uncommitted: nothing. `wip.patch` here is empty. No untracked files.
- Builds: yes. `go build ./...`, `go vet ./pkg/text` and all unit tests of `pkg/text` passed on `5e804b05` (9.96 s).
- Background work: none running. The css-text gate was started on `5e804b05` and **stopped before it finished**, so there is no gate result.
- Review rounds used: 0 of 3. `/simplify` ran before both commits.

## Done

- `pkg/text/shaping_line_breaker.go`: the whole port of Blink's `ShapingLineBreaker` (Chrome 159).
- `pkg/text/shape_result_view.go`: `SnappedWidth`.
- 21 new unit tests (20 `TestShapingLineBreaker…` in `shaping_line_breaker_test.go`, `TestShapeResultViewSnappedWidth`), all green on the head; 20 were red on the RED commit (`UnsafeResultStart` and some table rows came with the implementation).
- `pkg/text/shape_result_test.go`: `arabicFont` uses a new shared test helper `wptFont` (test only).
- Randomized check `TestShapingLineBreakerInvariants` (3,500 rounds, under 0.1 s). A one-off 350,000-round run with another seed passed.
- Mutation check: 41 deliberate mistakes in the port, 31 caught by the tests, 10 with no test that can tell (listed in `pr-body-draft.md`, with reasons).

## Exact next step

Run the gate from the worktree, with nothing else beside it and no edit in the tree until it ends:

```
cd /home/ubuntu/.t3/worktrees/louis14/t3-f91d917e-b31754c5e23e08c0
MAX_SLOTS=4 python3 scripts/wpt-gate.py --out /home/ubuntu/.t3/worktrees/louis14/t3-f91d917e-b31754c5e23e08c0/scratch/gate-LOU-1497 /home/ubuntu/.t3/worktrees/louis14/t3-f91d917e-b31754c5e23e08c0 css-text
```

- `--out` is there because the default output directory is in the main tree's `scratch/`, where this lane may not write. `scratch/` is gitignored in the worktree.
- No `--base-tree`: `/home/ubuntu/louis14/scratch/baseline-79207eb8` has `css-text-base-fails.txt`.
- It must exit 0. Grep its output for `SETUP/BUILD FAILED` and `[setup failed]`.

Then, in order:

1. `git push origin feat/LOU-1497-shaping-line-breaker`
2. `gh pr create` against `master`, body from `pr-body-draft.md` (replace the line `GATE_RESULT` with the gate's exit code, head and merge-base; re-check the numbers in it if anything changed).
3. Link the PR with the T3 tool `link_pull_request`.
4. `/code-review high <PR number>` with "read via git show/diff or a scratch worktree; never checkout in ~/louis14". Fix real findings (RED test first for a bug, `/simplify` before each commit), at most 3 rounds. Re-run the gate if the head changes.
5. Final message as COMMON.md step 6 says. Never merge.
6. Delete `scratch/gate-LOU-1497` in the worktree when done.

## Found out about Blink, not all of it in the code

All lines are of `platform/fonts/shaping/shaping_line_breaker.cc @ feb46ee808abee961e9321277b70b55697d3f8ad` unless said.

- `NoResultIfOverflow` returns no line at two places only (:416-418, :443-445). The overflow found inside the line-end loop (:587) gives a line. The S5 draft says three. A table case in `TestShapingLineBreakerShapeLine` pins this.
- "Not overflow means it fits" does not hold in Blink for: a line of trailing spaces (:454-466); a whole-range reshape after a reshaped line start (:511-526, no fit check); a dropped reshaped start (:552-556, fit checked against the space already reduced at :322-326). The randomized test leaves these out.
- `ShouldTrimEnd` is true for every `text-spacing-trim` value but `space-all`, so for the default `normal` (`text_spacing_trim.h:31-38 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b`). The S7 hook at :345-376 will be live for normal text. `ShouldTrimStartOfWrappedLine` is true for `space-first` and `trim-start` only.
- `Hyphenate` skips leading spaces with the narrow `IsBreakableSpace` of the iterator (:164-166), not the wide one of the file (:38-41).
- With a dictionary no break opportunity carries a `non_hangable_run_end` (:177-212).
- `NextBreakOpportunity` is bounded by `range_end` (:420-425), so `range_end < non_hangable_run_end` (:484-487) and the run-end assignment (:488-491) change nothing that the paths before them did not already give. Kept as written.
- Draft line ranges that are off: step 2 is :310-327, step 7 is :423-467. `NOTREACHED` at :546-549 is not in the draft.
- No Chrome 159 copy of `shape_result_view.h` or `shape_options.h` is on the box; they are cited at the pin `a9f50e52`. `layout_unit.h` is nowhere on the box and is not cited.
- With `LineBreakNormal` the louis14 iterator allows a break between a space and a following combining mark, so the random texts put marks after letters only.

## Decisions and why

- **Offsets:** UTF-8 bytes. `start + 1` is `breakIterator.endOfCharacterAt(start)`; `offset - 1` is `characterBefore`. Blink steps one UTF-16 unit.
- **Hyphenation limits:** counted in UTF-16 units (`utf16Length`), as Blink counts them, though `Hyphenation` applies the same limits itself.
- **Hooks not ported, with a comment at each place:** S6 auto-spacing (:337-343, :608-614, and the `font` constructor argument); S7 text-spacing-trim (`SetTextSpacingTrim`, :99-109, :287-289, :345-376, :383-388, :517-522). Their parts do not exist yet. Blink's two HanKerning tests belong to S7.
- **`isShapingBreakableSpace` stays unexported,** though `pkg/layout/line_breaker.go:27` has the same predicate (`isBreakableSpaceOrOtherSeparator`). Merging them needs a file another lane holds. It is in the PR draft for PR 2.
- **Two RED expectations were corrected against the source in the implementation commit** (said in its message): the third `NoResultIfOverflow` case, and the Arabic reference compared in visual order (`checkGlyphs`).
- **`/simplify` on the implementation:** applied `findNonHangableEnd` with `strings.TrimRightFunc`, one `word` slice in `hyphenateWord`, `AddUnsafeToBreak` in the unsafe-start test, the no-result case as a table row. Skipped `isAllSpaces` with `TrimLeftFunc` (no gain).
- **Blink's Lucida test** runs in LiberationSerif here.

## Not checked

- The css-text gate (stopped). No WPT result exists for this head.
- No `/code-review` yet. CodeRabbit not looked at (no PR).
- The 10 mutations left are judged equivalent by reading the code, not by proof.

## Rules to keep in force

The lane rules are in `/home/ubuntu/louis14/docs/plan-2026-12-22/briefs/COMMON.md` and the worktree's `CLAUDE.md`; the S5 draft is `/home/ubuntu/lane-scratch/plan-2026-12-22/drafts/S5.md` (PR 1 only). Go is `GOTOOLCHAIN=go1.26.2 /usr/local/go/bin/go`; gofmt is `/usr/local/go/bin/gofmt`. Allowed files: `pkg/text/shaping_line_breaker.go`, `pkg/text/shape_result_view.go` and tests in `pkg/text`. Commit messages end with the `Co-Authored-By` line the session's attribution note gives.
