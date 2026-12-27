# C7a: Liberation Mono as the generic monospace font (Sonnet 5.6)
One PR, ticket LOU-1315, branch `fix/LOU-1315-liberation-mono-generic-monospace`, from `origin/master`. This is the "Liberation Mono as the generic monospace face" piece of plan item C7, pulled forward because #755 (LOU-1368) needs it. Do not do the other C7 pieces (generic family by identity, `font-size-adjust: from-font`, rcap/rex, empty family name).
#754 (T13, LOU-1375) merged as a4081c9b: it changed the lines beside the ones you change, so cut from that commit or later. Your task text names the base commit; a baseline `scratch/baseline-<base, 8 characters>` exists in the main tree, so leave `--base-tree` out.

## Why
Approved by Ian (PLAN.md, decision 5: "Liberation Mono as generic monospace"). `monospace` is Atkinson Hyperlegible Mono today, whose advance is 0.632em, so `1ch` at 20px is 12.64px. The C6 lane found (not checked in a live Chrome) that the monospace font Chrome gets on the wpt.fyi Linux runners has a 0.600em advance (Liberation Mono), so `1ch` is 12px there. With #755 a `border-top: 1ch` floors to 12px as in Blink while a `padding-top: 1ch` stays 12.64px, and `css-writing-modes/available-size-001` and `-012` (Chrome passes both) fail by one row. With Liberation Mono swapped in, C6 saw all six `available-size-00{1,3,5}`, `-01{2,3,4}` pass at #755's head.

## Seen in the code (line numbers at a4081c9b, after #754 merged; find by name)
- `pkg/text/measure.go` `DefaultFontConfig` (:300): `Monospace` and `MonoBold` name `AtkinsonHyperlegibleMono-Regular.otf` / `-Bold.otf`.
- `FontConfig.FontPath` (:344) reads `fc.Monospace` / `fc.MonoBold`; there is no mono italic field, so an italic monospace request takes an upright face there. Liberation Mono has Italic and BoldItalic files. Find out which path an italic `monospace` request takes today and what Chrome does (a real italic face); port that only if it needs no new exported field, else report it.
- `resolveBuiltinFamily` (:504): `case "courier", "courier new", "liberation mono", "monospace": return atkinsonMonoPath(dir, bold, italic)`. `liberationPath(dir, "Mono", bold, italic)` (:553) exists and is what `fallbackFonts` already uses for the fixed font (`pkg/text/font_fallback_iterator.go:275`).
- `atkinsonMonoPath` (:566): if nothing calls it after your change, delete it (one definition per value, no dead code). Check whether any family name should still give Atkinson Hyperlegible Mono (e.g. the family named by its own name).
- The comment at `pkg/text/font_fallback_iterator.go:264-269` says the monospace family is Atkinson Hyperlegible Mono; it becomes false. That file is held by S8 (#753). You are lent **that comment only** (the comment lines above the first `fallbackFonts` row): reword it, change nothing else there.
- `fonts/fonts.csv` (gitignored, shared, in the main tree): check Liberation Mono's four files have rows; `fonts/LiberationMono-{Regular,Bold,Italic,BoldItalic}.ttf` are present.
- Other things that may assume the old font: `css.Style.IsMonospaceFamily`, the 13px default size for generic monospace (LOU-1176, not yours), unit tests with 0.632em or Atkinson expectations (`pkg/text/font_fallback_iterator_test.go` names it). A unit test whose expected number changes because the font changed gets the new number, with the arithmetic shown in the PR; never loosen an assertion.

## Blink
Blink asks the platform for the generic family: `FontCache::GetFontPlatformData` / `FontCache::GetGenericFamilyNameForScript` and the fixed font setting `GenericFontFamilySettings::Fixed()` (`platform/fonts/generic_font_family_settings.h`), whose default on Linux is "Monospace" resolved by fontconfig (`third_party/blink/renderer/platform/fonts/` and `chrome/browser/ui/prefs/` / `content` defaults). Open the files at the pin and cite `file:line @ <SHA>` for what you rely on; say `no Blink analog: <reason>` for the choice of the concrete file (fontconfig's answer on the runner), and say plainly in the PR what is inferred, not checked. If `/home/ubuntu/louis14/scratch/wptfyi-2026-12-20` or the Chrome 159 harness on this box (see P6's use in `/home/ubuntu/louis14/docs/plan-2026-12-22/STATE.md`, "against Chrome 159") lets you check Chrome's monospace advance directly, do it and report the number.

## Files
`pkg/text/measure.go` (the monospace rows of `DefaultFontConfig`, the monospace case of `resolveBuiltinFamily`, `atkinsonMonoPath`), the one comment in `pkg/text/font_fallback_iterator.go`, tests. Anything else: stop and report the file and line.

## Tests first
RED unit tests: the generic `monospace` family (regular, bold, italic, bold italic) resolves to the Liberation Mono face files; `1ch` in a `monospace` 20px block is 12px; `courier`, `courier new`, `liberation mono` still resolve as you decide they should (say why). Red for the right reason, commit, then the change.

## Gate
This moves every monospace text. The orchestrator runs the full corpus; your gate is: css-writing-modes, css-text, css-fonts, css-sizing, css-values, css-ui, css-overflow, css-flexbox, css-grid, css-tables, css-position, css-multicol, css2, css-text-decor, css-pseudo, css-inline, css-lists (those that exist), split into 2 or 3 gates as COMMON.md says. Before fixing the list, count the tests **and reference pages** that mention `monospace` or `ch` per section (`grep -rlE 'monospace|[0-9]ch\b' pkg/visualtest/testdata/wpt-css3/<section>`) and add any section with hits that is missing. Every new failure on a test Chrome passes blocks: trace each to its cause and report it; do not "fix" it by changing a test.

Report also: how many tests flip to PASS, listed, and whether `available-size-001` / `-012` still pass at your head (they pass on master today; they must not regress).
