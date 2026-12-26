# Louis14

Browser engine modeled on Blink's LayoutNG. Written in Go.

Depends on **mazzy** (`mazarin/textshape`) via a `go.mod` replace pointing at `~/mazzy/mazarin/textshape`. Concurrent development happens in `~/mazzy`; see the sibling-project block below before editing anything in that tree.

---

# Rules

## Pre-commit

- **ALWAYS run `/simplify` on uncommitted changes before every commit**, the RED test commit and review-round commits included. No exceptions on size — a one-line change can introduce a duplicate constant, touch the wrong file, or violate a project rule. Apply real findings inline before committing.
- Run the build and the targeted tests for the area you touched (see Test execution discipline), then commit, then push.
- **Chain build, vet, test and commit with `&&`, never `;`,** so a failure stops the commit. Never pipe the test step before a commit (`go test … | grep … && git commit`): the pipeline's status is grep's, so a failing test still commits. Redirect test output to a file instead, or commit in a separate call.

## Tests

- **Tests-first for new behavior AND for fixes.** For new behavior, write the test describing the desired contract; confirm it's red **for the right reason** before implementing. For bug fixes, write a test that reproduces the bug — it must be red before the fix and green after. Trivial tweaks, copy changes, and pure refactors are exempt.
- **A failing test is signal, not chore.** Investigate the root cause before changing anything. Never delete a test, narrow an assertion, call `Skip()`, or cite an unverified "flake" to silence it. A test that passes alone but fails in a section sweep may be order-dependent: rerun it with its predecessors before blaming setup.

## Git

- **NEVER squash-merge or rebase-merge.** Use `gh pr merge --merge` (real merge commit), so history stays bisectable.
- Always include the explicit branch name in `git push origin <branch>`.
- Never `git push --force`, `git reset --hard`, `git commit --no-verify`, `git push --no-verify`, or `gh pr merge --admin` unless the user explicitly asks. When a hook or check fails, fix the underlying issue, don't bypass.
- **Exception: rebasing your own branch.** `git push --force-with-lease=<branch>:<SHA> origin <branch>` is allowed on a branch this session owns (it created the branch, or the thread's own record names it), after rebasing it onto `origin/master`. `<SHA>` is what `origin/<branch>` held at the last fetch before the rebase, not the local pre-rebase head. Before pushing, re-run the targeted tests and the gate against the new merge-base. If the PR was already reviewed, run `/code-review` again before merging. Never push to another session's branch. The `catch-up` skill relies on this.
- Create new commits rather than amending. The single exception: amending one fresh, unpushed commit on a solo branch (e.g. a WIP commit).
- **Commit before any checkout or branch switch**, even as a WIP commit; run `git status --short` first. A stray checkout once wiped uncommitted fix and test edits.
- **One ticket, one branch, one PR, always cut from `master`.** Never branch off another feature branch: the PR would carry the other ticket's work, review and test evidence. If you need unmerged work, wait for it to merge or raise the dependency.
- **The expected shape is two commits: RED test, then implementation.** More is fine when the work warrants it, but every commit must belong to the branch's one ticket; a cleanup noticed in passing goes on its own branch.
- **Before opening the PR, `git log origin/master..<branch>` (after a fetch) must list only this ticket's commits.** If it shows another ticket's work, rebase onto `origin/master` and re-run the tests: results from the stacked branch never showed this change green on its own.

## Refactoring scope

- **Dedupe is in scope.** If you find 2+ near-identical code paths while working on a change, extract the helper and migrate the duplicates in the same PR.
- **Structural changes are out of scope without discussion.** Renaming exported symbols, altering public signatures, moving files, or reshaping module boundaries must be raised separately.
- When extending an existing system, study its types and patterns first and mirror its vocabulary (and Blink's, below).
- Foundational correctness over quick wins. "Nearly passing" is failing. When working through a category of failures, **don't declare done by cherry-picking the easy cases** — solve the problem completely.

## Source of truth

- **One definition per value.** No duplicate constants, aliases, or parallel names. If something needs renaming, update every reference — never add an alias.
- Never edit generated files by hand. Edit the source and regenerate.

## Agents

- Commit and push before launching worktree agents — worktrees start from HEAD, not the working directory.
- **Never use `open` to display files** unless the user explicitly asks, and tell every agent the same.
- In every agent prompt: work on a separate branch in a separate worktree prepared with `scripts/setup-worktree.sh <worktree root>`; commit only to that branch; commit and report at each milestone; and restate verbatim the project rules the task needs, since an agent started fresh has no context.
- A `/code-review` or other forked agent must never `git checkout` in `~/louis14`; pass "read via git show/diff or a scratch worktree; never checkout in ~/louis14" in its arguments. Before merging, check `git -C ~/louis14 status -sb` shows `## master`.

## Environment

- Never modify PATH manually. If there are special path or environment requirements, ask the user the first time, then save them to this project's memory.

## Documentation layout

- `docs/` is **gitignored** — used for personal notes, scratch work, drafts. Not committed.
- `design/` is **tracked**, but you do **not** add files to it without explicit user confirmation. Design docs are deliberate artifacts.
- Files specific to a particular ticket (continuation prompts, mid-flight notes, ticket-local plans) go into the **ticket's notes directory** `~/.claude/ticket-LOU-<N>/`, not into `docs/` or `design/`.

## Automated PR review

- **Claude `/code-review` is the only review that gates a merge.** Every PR gets it; a PR is reviewed once it is clean.
- **CodeRabbit is opportunistic: look once before merging, never wait for it, never post `@coderabbitai review`.** A real review: verify each finding against the code, apply the real ones, say which you refuted and why. A notice (`Review limit reached`, or `auto reviews are disabled` because the base is not the default branch) is not a clean pass; it and silence both mean: merge on the Claude review.
- `/simplify` preempts review findings; it does not replace the review.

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

On the Linux cloud box (no Homebrew), use `GOTOOLCHAIN=go1.26.2 /usr/local/go/bin/go <command>`; `scripts/wpt-sweep.sh` falls back to it automatically.

`go.mod`'s `go` directive trails the toolchain that transitive deps (notably `mazarin/textshape`) require, so plain `go` or the system Go fails with version-parse errors. Do not bump `go.mod`'s `go` directive to work around this — the committed version is intentional.

## Test execution discipline

- During feature work, run only the specific tests associated with the feature — typically **1 to 4 tests**.
- **Gate each PR with `python3 scripts/wpt-gate.py [--base-tree <tree at the merge-base>] <worktree> <section>...`** on the section holding the fixed test, plus other sections only where the change carries real risk (a shared file, a default that affects every element). `--base-tree` is needed when `scratch/baseline-<merge-base>/` has no fail list for a section; the gate then sweeps that tree. Merge only if it exits 0; if it lists new failures on tests Chrome also fails (Chrome alone is the reference; Edge does not count), explain each in the PR. This overrides ticket definitions of done that say "full corpus".
- **The full corpus** (`scripts/wpt-full-sweep.sh`) runs **every 10 engine merges** or on explicit request, then rebuild the queue with `scripts/wpt-inventory.py`. Never run it per ticket.
- **A sweep's baseline is `git merge-base HEAD origin/master`**, never an assumed cut point. Unexplained flips in sections the change can't touch mean the base and baseline don't match.
- **Never edit, commit or rebase a tree a sweep or gate is compiling from** until it finishes: a result must describe exactly one head. Do other work in a different worktree meanwhile; if a change does land in the swept tree, stop the sweep and re-run it on the new head.
- Never start a sweep on a tree that does not build, and grep sweep output for `SETUP/BUILD FAILED` and `[setup failed]` before trusting it.
- **ALL tests must pass at 0% diff.** A 0.5% diff is a failure just like 28%.
- **Anti-pattern:** dismissing failures as "font rendering" or "anti-aliasing." WPT tests have built-in fuzzy tolerances chosen by the test authors specifically to account for rendering variation. If a diff exceeds them, it's a real bug — find the systemic cause.

## Blink as canonical reference

The louis14 codebase is modeled on Blink's LayoutNG. When starting work on a new area — coding **or** planning — the first step is to look at what Blink/Chromium does: types, algorithms, abstractions. Mirror their type and function names (see *Port naming* below), algorithm structure, and constraint-passing patterns; don't invent parallel vocabulary for a concept Blink already names. A plan written without a Blink survey is not an acceptable plan for this codebase.

- **The Blink survey is per work item**, not a one-time chapter at the top of the plan. Every numbered work item in a plan doc cites the Blink type, algorithm, or file it mirrors, or notes `no Blink analog: <reason>`.
- When porting a Blink primitive, place it in the louis14 package that mirrors Blink's *source location*. E.g. `platform/geometry/layout_unit.h` → `pkg/geometry/layoutunit`; `core/layout/geometry/physical_rect.h` → `pkg/geometry`.
- **Mimic Chrome over approximations.** When louis14 carries a documented approximation that differs from Blink, replace it with Blink's behavior (own branch, RED test, gate) rather than keeping the divergence, unless a memory note records that Ian chose to keep it (e.g. horizontal text-decoration-skip-spaces trimming).

### Port naming and in-code Blink references

louis14 is in effect a Go port of Blink: keep Blink's names as well as its algorithms, so any piece of louis14 can be found by grepping Chromium.

- **Use Blink's type and function names**, or a close derivative (Go casing, an unexported form, a receiver in place of the class): `DatasetDOMStringMap` → `datasetDOMStringMap`, `ConvertPropertyNameToAttributeName` → `convertPropertyNameToAttributeName`. Use the Blink name even when a local name reads better. If Go forces a different name (a clash), the comment names the Blink symbol.
- **Ported code should say where it came from.** Each ported type, and each function that ports a Blink function, carries a comment with the qualified Blink symbol and its source file under `third_party/blink/renderer/`, e.g. `// Port of DatasetDOMStringMap::SetItem (core/dom/dataset_dom_string_map.cc:180 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).` Small methods of a cited type need no comment of their own. Add `:line` when it helps find a branch inside a function.
- **Pin the SHA**, as plan docs do (below): in the comment, or once per file in a `Vetted against Chromium @ <SHA>` line that covers the file's comments. The SHA records the revision ported from; re-pin only when re-porting.
- A type or algorithm where a reader would expect a Blink counterpart, and there is none, says `no Blink analog: <reason>`.
- **Scope:** code written or ported in the current ticket. Don't rewrite existing comments only to conform, and renaming an existing symbol to its Blink name is a structural change (universal §4) — raise it, don't do it in passing.

### Blink citation discipline

Every Blink citation (path, line, type name, behavior claim) **MUST** include the pinned Chromium commit SHA it was verified against, not just `path:line`. Line numbers drift by hundreds of lines within months, and types get removed (a 2026-05-18 vetting pass found all of this), so a SHA makes staleness auditable.

- A plan doc declares its SHA in a `## Blink vetting log` section near the top ("Vetted against Chromium `main` @ <SHA> on <date>").
- A code comment or commit cites `file:line @ <SHA>`.
- Re-vet the citations of a plan older than about 3 months against current Blink HEAD before relying on them.

## Sibling project: mazzy

- Louis14 depends on mazzy via `replace mazarin/textshape => ../mazzy/mazarin/textshape` in `go.mod`. Concurrent development happens in `~/mazzy`.
- Treat `~/mazzy` files as **read-only by default**. Read freely; never `Edit`/`Write` without naming the file and intent in chat and getting explicit per-file go-ahead first. Silent edits cause merge conflicts.
- When louis14 work needs a mazarin change, make it in a separate clone (never `~/mazzy`'s working tree, which may hold Ian's uncommitted edits), on a branch, through a PR merged with `gh pr merge --merge`. Afterwards update `~/mazzy` only with `git pull --ff-only`, after checking `git status`.

## Worktree setup

`~/louis14` owns `master` and stays on it. Work each ticket in its own worktree cut from `origin/master`, one at a time:

```
git fetch origin
git worktree add -b <type>/LOU-N .claude/worktrees/<name> origin/master
scripts/setup-worktree.sh .claude/worktrees/<name>
```

- **`setup-worktree.sh`** links the gitignored fonts (`fonts/`, about 180 files), the gitignored WPT testdata fonts and support files, and `../mazzy` (for `go.mod`'s replace), and fails loudly if the fonts or `../mazzy` are missing (it does not check the testdata links). It finds the main tree from git (`--git-common-dir`) and mazzy as the main tree's sibling, so it works on any machine. Without them reftests silently fall back to other fonts and fail. Never run it on the main tree.
- **Never check out `master` in a worktree**, even to probe old behavior. Read master's files with `git show origin/master:path`; run master's code from a detached scratch worktree.
- A worktree agent writes **only** under its own worktree root: every absolute path in Edit / Write / `>` / `sed -i` / `mv` / `cp` / `gofmt -w` / `go build -o` must start with it. An edit at the main-tree path is a silent no-op for the agent's branch and dirties `~/louis14`. Pass the root in the brief and have the agent check `pwd` before writing. `setup-worktree.sh` is the one sanctioned exception: it creates `.claude/worktrees/mazzy` and edits `.git/info/exclude`.
