Orchestrator to T11 (LOU-1383, PR #758): one more fix round on `feat/LOU-1383-auto-phrase` (head `410081b2`). The full corpus check on master `25866b62` + `410081b2` passed (FIXED 9, NEW none, 241 of 505), but an independent review of your round-3 fix (`58b9b728`, `410081b2`) found two real differences from Blink in `breakTypeAfterItem` / `overflows`. I checked both against line_breaker.cc @ feb46ee808abee961e9321277b70b55697d3f8ad and they hold. Both were right at `cfd6f2de`, so the round-3 fix made them wrong. Commit trailer as before: `Co-Authored-By: Claude Fable 5.2 <noreply@anthropic.com>`.

All cases: 10px Ahem, lang=ja, a `width:60px` block.

1. Overflow found while the current style does not wrap (`pkg/layout/line_breaker.go:1559-1566`).
   `<span style="word-break:auto-phrase">楽しい</span><span style="white-space:nowrap">。。。。<b>。。</b></span>`
   Blink: HandleOverflow's walk back calls `SetCurrentStyle(*item.Style())` on 楽しい (:4212-4213), which sets the iterator to kPhrase; BreakText fails; `SetCurrentStyle(*was_current_style)` (:4256) restores a nowrap style, and SetCurrentStyleForce does not touch the iterator when `!auto_wrap_` (:4621-4623). So `BreakType()` is kPhrase at :4310 and the line is retried: `楽し/い。。。。。。`. Your code walks back from the `<b>` text to the latest wrapping style, the container's (Normal): no retry, one line `楽しい。。。。。。`.
   Same cause: `…<span style="white-space:nowrap">。。。。<br></span>`; and a nowrap container holding `<span style="white-space:normal;word-break:auto-phrase">楽しい</span><span style="white-space:normal">。</span>。。。。`.
   Blink's value: when the style at the overflow item does not wrap, the type is that of the lowest-index text result the walk back tried to break (`may_break_inside` and room before it, :4196-4213); only if there is none is it the latest wrapping style.

2. The fallback index stops before the rewound open tags (`pkg/layout/line_breaker.go:5016-5019`).
   `<span style="word-break:auto-phrase">楽しい</span><span style="white-space:nowrap">。。。。</span><span style="word-break:auto-phrase">楽しい</span>`
   Blink: the nowrap text overflows, but HandleOverflow is first called at the start of HandleText for the next text (:1393-1406), after HandleOpenTag set the second span's style: kPhrase, so it retries: `楽し/い。。。。/楽しい`. Your code: `end = rewindableOpenTagsStart(line)` leaves that open tag out, so the item is the nowrap close tag and the style after it is the container's: no retry, `楽しい。。。。/楽しい`.
   Inverse: with an auto-phrase container and the last span `word-break:normal`, your code retries (`楽し/い。。。。楽/しい`) where Blink reads kNormal and does not (wrong at `cfd6f2de` too).
   Blink's value: the style in force where HandleOverflow is called, that is after the trailing open tags, not before them.

Also noted, no change asked: an overflow item smaller than `first` only happens through the `item = 0` default when `end == 0`; harmless.

What to do:
- Port the state, not another approximation: write down, from Blink @ feb46ee8 (cite the pin lines too), what `break_iterator_.BreakType()` is at :4310 for every HandleOverflow call site (:1393, :1508, :2895, :3094, the end of BreakLine), including the walk back's SetCurrentStyle/restore, and make `breakTypeAfterItem` (or what replaces it) compute exactly that.
- RED tests first, one commit: every case above (the two main ones, the two "same cause" shapes, the inverse), with the expected lines from Blink's code. Then the fix. `/simplify` before each commit; chain build, vet, test, commit with `&&`.
- Merge `origin/master` (`25866b62`) into the branch first (no rebase needed), re-run the `pkg/layout` and `pkg/text` tests, then gate on the final head with the saved baseline `/home/ubuntu/louis14/scratch/baseline-25866b62`: `MAX_SLOTS=2 python3 scripts/wpt-gate.py "$PWD" css-text css-inline css-writing-modes css-ruby css-text-decor`. `ls fonts | wc -l` must say 208 (re-run `scripts/setup-worktree.sh "$PWD"` if not).
- Then ONE `/code-review high 758` on the new delta only ("read via git show/diff or a scratch worktree; never checkout in ~/louis14"). If it finds something that needs a redesign, stop and report; do not start another round.
- Files: as before (`pkg/layout/line_breaker.go` phrase lines, `NextLine`/`breakLine`, `overflows`, `finishLine`, your tests). T3a holds the rest of `line_breaker.go`; `addMinContentWords` stays not yours.
- Do not merge. Write only in your worktree; never check out in /home/ubuntu/louis14 or /home/ubuntu/mazzy; never `open`; no bare git stash; `git push origin feat/LOU-1383-auto-phrase`.
Last line: `PR <full URL>, head <SHA>, checks and reviews <state>`.
