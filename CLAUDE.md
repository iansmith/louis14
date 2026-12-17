# Louis14

Browser engine modeled on Blink's LayoutNG. Written in Go.

Depends on **mazzy** (`mazarin/textshape`) via a `go.mod` replace pointing at `~/mazzy/mazarin/textshape`. Concurrent development happens in `~/mazzy`; see the sibling-project block below before editing anything in that tree.

---

# Rules

## Pre-commit

- **ALWAYS run `/simplify` on uncommitted changes before every commit.** No exceptions on size — a one-line change can introduce a duplicate constant, touch the wrong file, or violate a project rule, all of which `/simplify` catches cheaply. Apply real findings inline before committing.
- Run the build and the targeted tests for the area you touched before commit (see Test execution discipline below).
- Commit, then push — only after the above are clean.

## Tests

- **Tests-first for new behavior AND for fixes.** For new behavior, write the test describing the desired contract; confirm it's red **for the right reason** before implementing. For bug fixes, write a test that reproduces the bug — it must be red before the fix and green after. Trivial tweaks, copy changes, and pure refactors are exempt.
- **A failing test is signal, not chore.** Investigate the root cause before changing anything. Never delete a test, narrow an assertion, call `Skip()`, or cite an unverified "flake" to silence it. "Known flake" is a label, not an explanation.

## Git

- **NEVER squash-merge or rebase-merge.** Use `gh pr merge --merge` (real merge commit). Squash and rebase lose fixup context and break `git bisect`.
- Always include the explicit branch name in `git push origin <branch>`.
- Never `git push --force`, `git reset --hard`, `git commit --no-verify`, `git push --no-verify`, or `gh pr merge --admin` unless the user explicitly asks. When a hook or check fails, fix the underlying issue, don't bypass.
- **Exception: rebasing your own branch.** `git push --force-with-lease=<branch>:<SHA> origin <branch>` is allowed on a branch this session owns (it created the branch, or the thread's own record names it), after rebasing it onto `master`. `<SHA>` is what `origin/<branch>` held at the last fetch before the rebase, not the local pre-rebase head. Before pushing, re-run the targeted tests and the gate against the new merge-base. If the PR was already reviewed, run `/code-review` again before merging. Never rebase a worktree a sweep or gate is compiling from, and never push to another session's branch. The `catch-up` skill relies on this.
- Create new commits rather than amending. The single exception: amending one fresh commit on a solo branch before anyone has pulled it.
- **One ticket, one branch, one PR — and always cut the branch from the integration
  branch**, `master`. Never branch off another feature branch.
  A nested branch inherits its parent's commits, so the PR silently carries work
  belonging to a different ticket: the diff, the review, and the test evidence all
  cover two tickets at once, and merging it lands the parent's work under the child's
  ticket number. If you need something that only exists on an unmerged branch, wait
  for it to merge or raise the dependency — do not stack.
- **The expected shape is two commits: the RED test commit, then the implementation.**
  More is fine when the work genuinely warrants it, but every commit must belong to
  the branch's one ticket. A cleanup you noticed in passing goes on its own branch —
  including when it is a one-line deletion, and including when it would otherwise ride
  along inside the red-test commit.
- **Verify the branch topology before opening the PR:** `git log master..<branch>`
  must list only this ticket's commits. If it shows a parent ticket's work, rebase onto
  the integration branch — don't merge it and don't explain it away in the PR
  description. Re-run the tests after rebasing: results gathered on the stacked branch
  covered the parent's changes too, so they never established that this ticket's change
  is green on its own.

## Refactoring scope

- **Dedupe is in scope.** If you find 2+ near-identical code paths while working on a change, extract the helper and migrate the duplicates in the same PR.
- **Structural changes are out of scope without discussion.** Renaming exported symbols, altering public signatures, moving files, or reshaping module boundaries must be raised separately.
- When extending an existing system, study its types and patterns first. Mirror existing vocabulary; don't invent parallel terms for the same concept.
- Foundational correctness over quick wins. "Nearly passing" is failing. When working through a category of failures, **don't declare done by cherry-picking the easy cases** — solve the problem completely.

## Source of truth

- **One definition per value.** No duplicate constants, aliases, or parallel names. If something needs renaming, update every reference — never add an alias.
- Never edit generated files by hand. Edit the source and regenerate.

## Agents and worktrees

### Coordinator rules — how to behave when running agents

- Commit and push before launching worktree agents — worktrees start from HEAD, not the working directory.
- **Aim for fine-grained milestones** — frequent enough that progress is visible (rough target: a check-in every few minutes of work), but not so frequent that the output becomes noise. Every 10 seconds is too often; every 20 minutes is too long.
- **Aim for parallelism that won't cause merge-back conflicts on the base branch.** If the work can't be cleanly parallelized, consider whether sequential agent offload is actually worth the overhead — small tasks belong on your own plate; genuinely large offloads (long builds, multi-file refactors you'd otherwise wait on) can still be a win even when sequential.
- **Never use `open` to display files unless the user explicitly asks.** Disruptive even from the main session.

### Agent instructions — what to include in every agent prompt

- **Run on a separate branch in a separate directory.** Before working, prepare the directory if the project requires it — e.g., symlink large, rarely-changing directories that aren't under git control from the worktree to their original location, so the agent has its dependencies without duplicating them.
- **Commit only to your worktree's branch.** Never touch `main`/`master` or other shared branches from a worktree.
- **Commit and report at every milestone, not just at the end.**
- **Never use `open` to display files** (disrupts the user's screen).
- **Restate the relevant project rules verbatim in the prompt.** Agents start with no prior context and won't follow rules they don't see.

## Environment

- Never modify PATH manually. If there are special path or environment requirements, ask the user the first time, then save them to this project's memory so subsequent sessions pick them up automatically.

## Documentation layout

- `docs/` is **gitignored** — used for personal notes, scratch work, drafts. Not committed.
- `design/` is **tracked**, but you do **not** add files to it without explicit user confirmation. Design docs are deliberate artifacts.
- Files specific to a particular ticket (continuation prompts, mid-flight notes, ticket-local plans) go into the **ticket's notes directory** `~/.claude/ticket-LOU-<N>/`, not into `docs/` or `design/`.

## Automated PR review

- **Claude `/code-review` is the base review, and the only one that gates a merge.** Every PR gets it; a PR is reviewed once it is clean. Nothing else is required.
- **CodeRabbit is opportunistic: read it if it is already there, never wait for it.** It rate-limits hard, so most PRs get nothing. Before merging, look **once**, and sort what you find three ways — a real review (work its findings: verify each against the actual code, apply the real ones, state which you refuted and why); a non-review notice (match `Review limit reached`, or `auto reviews are disabled` when the base is not the default branch — **neither is a clean pass**); or silence. The last two are the same action: merge on the Claude review. Do not post `@coderabbitai review` to force one — it spends rate-limit budget on a review that lands after you have merged.
- `/simplify`'s pre-commit role is to preempt review findings, not to substitute for the actual review.

## Adding a new rule

- **Operational tip or bug record** → a memory file in this project's memory dir, indexed in `MEMORY.md`. The default home for new learnings.
- **Rule every session must follow** → this file. Delete the memory file if it would duplicate.

Promotion is one-way: memory → this file. Rules go up when they prove durable.

---

# Louis14 specifics

## Go toolchain

Always invoke Go as:

```
GOTOOLCHAIN=go1.26.2 /opt/homebrew/bin/go <command>
```

`go.mod`'s `go` directive trails the toolchain that transitive deps (notably `mazarin/textshape`) require, so plain `go` or the system Go fails with version-parse errors. Do not bump `go.mod`'s `go` directive to work around this — the committed version is intentional.

## Test execution discipline

- During feature work, run only the specific tests associated with the feature — typically **1 to 4 tests**. The full suite, and even section-level suites (full css-flexbox, full css-writing-modes), is expensive and runs only on explicit request.
- **ALL tests must pass at 0% diff.** A 0.5% diff is a failure just like 28%.
- **Anti-pattern:** dismissing failures as "font rendering" or "anti-aliasing." WPT tests have built-in fuzzy tolerances chosen by the test authors specifically to account for rendering variation. If a diff exceeds them, it's a real bug — find the systemic cause.

## Blink as canonical reference

The louis14 codebase is modeled on Blink's LayoutNG. When starting work on a new area — coding **or** planning — the first step is to look at what Blink/Chromium does: types, algorithms, abstractions. Mirror their type names, algorithm structure, and constraint-passing patterns; don't invent parallel vocabulary for a concept Blink already names. A plan written without a Blink survey is not an acceptable plan for this codebase.

**The Blink survey is per work item, not a one-time chapter at the top of the plan.** Every numbered work item in a plan doc must independently cite the Blink type, algorithm, or file it mirrors, or explicitly note `no Blink analog: <reason>` if the item is genuinely louis14-specific. An upfront-only survey lets piecemeal items drift from Blink even when the plan's introduction looks aligned. Citations are SHA-pinned per the citation discipline below.

When porting a Blink primitive, place it in the louis14 package that mirrors Blink's *source location*, not wherever a phase brief literally says. E.g. `platform/geometry/layout_unit.h` → `pkg/geometry/layoutunit`; `core/layout/geometry/physical_rect.h` → `pkg/geometry`. Blink's factoring is load-bearing.

### Blink citation discipline

When a louis14 plan doc cites Blink code (paths, line numbers, type names, behavior claims), the citation **MUST** include a pinned Chromium commit SHA against which it was verified — not just `path:line`.

**Why:** Line numbers drift fast. The 2026-05-18 vetting pass of four plan docs (css-lists, css-ruby, css-text-decor, css-will-change) found that:

- `.cc` file line numbers had drifted 250–1260 lines from the cited values.
- One plan cited the wrong file entirely (`style_adjuster.cc` for SC attribution; actual is `computed_style.cc:2927` → `:1319 HasPropertyThatCreatesStackingContext`).
- One type (`LayoutRubyColumn`) was removed outright; modern Blink ruby is inline-based (`InlineItemResultRubyColumn` / `LogicalRubyColumn`).

Line numbers alone become noise within ~6 months. SHA-pinned citations make staleness auditable and re-verification mechanical.

**How to apply:**

- When writing or editing a plan doc, every Blink reference block declares the Blink commit SHA it was verified against (e.g. a `## Blink vetting log` section near the top: "Vetted against Chromium `main` @ <SHA> on <date>").
- When citing a symbol, include both `file:line` AND the SHA in the reference.
- When picking up a plan that's older than ~3 months, vet citations against current Blink HEAD before relying on them.

## Sibling project: mazzy

- Louis14 depends on mazzy via `replace mazarin/textshape => ../mazzy/mazarin/textshape` in `go.mod`. Concurrent development happens in `~/mazzy`.
- Treat `~/mazzy` files as **read-only by default**. Read freely; never `Edit`/`Write` without naming the file and intent in chat and getting explicit per-file go-ahead first. Silent edits cause merge conflicts.
- Worktrees need a `../mazzy` symlink — see Worktree setup below.

## Worktree setup

`~/louis14` owns `master` directly — a single working tree (HEAD on `master`). Ship tickets **serially** from here; branch with `git switch -c <type>/LOU-N origin/master`. (The former `~/louis14-campaign` orchestration tree + per-ticket lane worktrees were removed 2026-06-21 — see the `swarm-approach-abandoned` memory; don't resurrect that approach without first solving its integration problems.)

If you DO spin up a worktree (e.g. an `isolation: "worktree"` agent, or `/code-review ultra`), it needs two symlinks before any non-targeted test sweep, or it hits catastrophic false regressions:

```
ln -s /Users/iansmith/louis14/fonts/* $WORKTREE/fonts/
ln -sfn /Users/iansmith/mazzy "$WORKTREE/../mazzy"
```

- **`fonts/`** — only `Ahem.ttf` is committed; the 180-file Liberation/Atkinson set is gitignored, so a fresh worktree has almost no fonts and ~50% of writing-modes / 25 multicol / 6 flexbox tests fail with mis-rendered text. The Ahem collision on symlinking is harmless.
- **`../mazzy`** — `go.mod` has `replace mazarin/textshape => ../mazzy/mazarin/textshape`. From `~/louis14/.claude/worktrees/agent-*/`, `../mazzy` resolves to `~/louis14/.claude/worktrees/mazzy`, which doesn't exist without the symlink; `go test` fails to build with module errors.

- A worktree agent must write **only** under its own worktree root, never the main `~/louis14` tree — every absolute path in Edit / Write / `>`-redirect / `sed -i` / `mv` / `cp` / `gofmt -w` / `go build -o` must start with the worktree path. An Edit at the bare main-tree path is a silent no-op for the agent's branch (zero commits) and contaminates the main tree's `git status`. Pass the worktree root explicitly in the launch brief and have the agent verify `pwd` before writing.
