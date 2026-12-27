# Rules for every lane of the Chrome-parity run (2026-12-22)

You are one lane of an autonomous run that makes louis14 (a Go browser engine modeled on Blink's LayoutNG) pass every WPT test Chrome 159 passes. You do ONE work item, open ONE PR, and report. **You never merge.** Ian is the owner; the orchestrator started you and reads your report. Nobody answers questions while you work: if you are blocked, stop and report.

The bar: port Blink's algorithm, types and names in Go. No shortcut that only turns the listed tests green.

## Where things are
- Your worktree: the directory you start in (run `pwd`; it must be under `/home/ubuntu/.t3/worktrees/louis14/`). Read its `CLAUDE.md`; it applies in full.
- Plan and evidence, read-only: `/home/ubuntu/louis14/docs/plan-2026-12-22/` (`PLAN.md`, `scope.json`, `evidence/`).
- Blink at the pin `a9f50e522efa9005e6ec765a9a785c74f5c2c86b`: `/home/ubuntu/blink-a9f50e52` (find the file inside it).
- **Chrome 159.0.8154.59 itself runs on this machine**: `/home/ubuntu/lane-scratch/plan-2026-12-22/chrome159.sh dump FILE.html [WxH]` prints the DOM after the scripts ran (write what you measure into the page), `... shot FILE.html OUT.png [WxH]` saves a screenshot; each takes under a second and several may run at once. Use it to settle what Chrome does where the source leaves doubt, and to compare generated cases in bulk. It uses louis14's `fonts/`; hyphenation dictionaries are not loaded in it. Generated pages go in your scratch directory. For whether Chrome passes a WPT test, the wpt.fyi data stays the reference.
- Blink as in Chrome 159.0.8154.59, `feb46ee808abee961e9321277b70b55697d3f8ad`: `/home/ubuntu/lane-scratch/plan-2026-12-22/b159/` (only the files the plan cites). When the two differ, **port the 159 form**. Cite `file:line @ <SHA>` in code comments and the PR, with the qualified symbol name; cite both SHAs when the lines or code differ. Open every line you cite.
- Go: `GOTOOLCHAIN=go1.26.2 /usr/local/go/bin/go`. Do not change `go.mod`'s `go` directive. Do not change PATH.
- WPT files: `pkg/visualtest/testdata/wpt-css3/<section>/` and css2. One test: see how `scripts/wpt-gate.py` / `scripts/wpt-sweep.sh` call `go test ./pkg/visualtest`.

## Setup
1. `git fetch origin && git switch -c <branch named in the brief> origin/master` (unless the brief says otherwise).
2. `scripts/setup-worktree.sh "$PWD"`. It must succeed, or every text test fails falsely.

## Rules
- Write **only** under your own worktree root (plus your scratchpad, and `scratch/baseline-*` in the main tree when wpt-gate.py writes it). Every absolute path in an edit, redirect, `mv`, `cp`, `gofmt -w` or `go build -o` starts with it. Never edit, check out or commit in `/home/ubuntu/louis14` or `/home/ubuntu/mazzy`. Never check out `master` in your worktree; read master with `git show origin/master:path`.
- Tests first: write the tests for the wanted behaviour, see them fail **for the right reason**, commit them (RED), then implement in a second commit. More commits are fine if each belongs to this ticket.
- Never delete a test, narrow an assertion, call `Skip()`, edit `expected_failures.txt`, or call something a flake without proof. All WPT tests pass at 0% diff beyond their own fuzzy tolerance; never explain a failure as "font rendering" or "anti-aliasing".
- Run `/simplify` (Skill tool) on uncommitted changes before **every** commit, the RED commit and review rounds included. Apply the real findings.
- Before each commit run build, vet and the targeted tests, chained with `&&`, never `;`. Never pipe a test step before a commit; redirect its output to a file.
- One definition per value; no aliases or duplicate constants. If you find near-identical code paths in what you change, extract the helper. Renaming exported symbols, changing public signatures, moving files is out of scope unless the brief says so.
- Edit **only the files listed in the brief**, plus tests and test data. Check `git diff --name-only origin/master...HEAD`. If you need another file, stop and report which and why: another lane may hold it.
- Create new commits, never amend pushed ones. No force push, `git reset --hard`, `--no-verify`, `gh pr merge`. Push with the explicit branch name: `git push origin <branch>`.
- Run `git status --short` and commit before any branch switch.
- Never run `open`. Never kill other processes or sweeps. No full-corpus sweep: the orchestrator runs it.
- Do not start subagents yourself, except those `/simplify` and `/code-review` start. A review must never check out anything in `/home/ubuntu/louis14`: pass "read via git show/diff or a scratch worktree; never checkout in ~/louis14" in its arguments.
- Do not add files to `design/`. Ticket notes go in `~/.claude/ticket-LOU-<N>/`.
- No secrets or personal data in commits, PRs or requests to outside services.
- End commit messages with a line `Co-Authored-By: <your model name, e.g. Claude Opus 5.6> <noreply@anthropic.com>`, and the PR body with `🤖 Generated with [Claude Code](https://claude.com/claude-code)`.

## Finish
1. All tests of the item pass, or you can show, with evidence, which other work item the rest needs.
2. Gate: `MAX_SLOTS=4 python3 scripts/wpt-gate.py --base-tree <tree at the merge-base> <your worktree> <sections>`. The orchestrator saves a baseline for every section after each merge, as `/home/ubuntu/louis14/scratch/baseline-<merge-base, 8 characters>`; if yours exists, leave `--base-tree` out. (At merge-base `de13d8c9` the base tree is `/home/ubuntu/louis14/.claude/worktrees/base-gate-de13d8c9`.) To finish sooner, split the sections into up to 4 gates run at the same time in one tool call, each with its own `--out`, the biggest sections (css-text, css-writing-modes, css-flexbox) in different parts; all must exit 0 on the same head. Do not edit, commit or rebase while it runs. Grep its output for `SETUP/BUILD FAILED` and `[setup failed]`. **Judge new failures by Chrome alone** (Ian's decision): a new failure on a test Chrome passes blocks, even if Edge fails it; look the test up in the newest `/home/ubuntu/louis14/scratch/wptfyi-*`. New failures on tests Chrome fails are allowed but each is explained in the PR.
3. Push, open the PR against `master` with `gh pr create`, then link it with the T3 tool `link_pull_request`. PR body: what was wrong, the Blink reference, tests fixed, gate result with head and merge-base, any new failure explained.
4. `/code-review high <PR number>` with the no-checkout note above. Fix real findings (RED test first when it is a bug), say which you refuted and why, push, review again until a round is clean. **At most 3 rounds.** If the third still has real findings, stop and report: the approach gets re-planned.
5. If the head changed after the gate, run the gate again on the final head.
6. Final message: PR URL, head SHA, merge-base, tests fixed (count and names), tests of the item still failing and why, new failures (each with Chrome's result), gate exit code, review rounds and outcome, files changed, anything you found that belongs in another ticket. State plainly what you did not check. Do not leave background work running.
