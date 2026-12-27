# [A note about accounts was removed here.]
Four small PRs, one after the other, each on its own branch cut from `origin/master`, each with its own ticket. Plan item C7 minus the Liberation Mono piece (done: #757). Your task text names the base commit; a baseline `scratch/baseline-<base, 8 characters>` exists in the main tree, so leave `--base-tree` out.
Six tests in css-fonts, all failing on master, all passing in Chrome: `standard-font-family`, `standard-font-family-6`, `rcap-in-monospace`, `rex-in-monospace`, `font-size-adjust-014`, `font-palette-empty-font-family`.

Do the PRs in this order. Finish one (PR open, linked, review clean, reported in your message) before cutting the next branch; the next branch is cut from `origin/master`, never from your earlier branch. If a later piece needs an earlier one merged, stop there and say so in your final message: the orchestrator merges and writes back.

Line numbers are on master `e0049954`; find by name.

## PR 1: generic monospace by identity, not by name
Tests: `standard-font-family`, `standard-font-family-6`. Ticket: the orchestrator's task text names it (LOU-1176 area).
Seen in the code: `css.Style.IsMonospaceFamily` (`pkg/css/style.go:7298`) says "monospace" when any family name contains one of `monospace`, `mono`, `courier`, `consolas`, `menlo`, `monaco`. Callers: `pkg/text/css_font_selector.go:53`, `pkg/layout/line_breaker.go:5604`, `:5624`, `pkg/render/paint_layer.go:1167`, comment at `pkg/text/measure.go:385`.
Blink: `FontDescription::IsMonospace()` `platform/fonts/font_description.h:257 @ feb46ee8` (true only when the family list is exactly the one generic family `monospace`); its use for the default size, `FontBuilder::CheckForGenericFamilyChange` / `UpdateSpecifiedSize` `core/css/resolver/font_builder.cc:337-372 @ feb46ee8` and `FontSizeFunctions::FontSizeForKeyword(…, is_monospace)` (13px default fixed size against 16px). Find the same lines at the pin `a9f50e52` and cite both.
Two different questions hide behind the one function today; keep them apart as Blink does:
1. "Is the computed family the lone generic `monospace`?" decides the 13px default size and its re-scaling when the family changes. Find where the font-size keyword / default size is computed here and whether 13px is applied at all (LOU-1176 says it is not). If that code is in `pkg/css/cascade.go`, **stop and report the function**: another lane holds lines of that file.
2. "Which face does this family name load?" is the font matching in `pkg/text/measure.go` (`resolveBuiltinFamily`), and must not depend on (1).
Every caller of `IsMonospaceFamily` must be read and put on the right question. `pkg/layout/line_breaker.go` and `pkg/render/paint_layer.go` are **not yours**: if a caller there must change beyond what keeps compiling with the same function name, report the line. No renaming of the exported function (structural change), unless nothing else works; then report first.
Unit tests first: `font-family: monospace` alone; `monospace, serif`; `monospace, monospace`; `"Courier New"`; a family whose name merely contains "mono"; inheritance of the 13px default into a child that sets a non-monospace family, and back (Blink's `CheckForGenericFamilyChange` ratio); `font-size: medium` and an explicit px size.

## PR 2: root-relative font units `rcap`, `rex`, `rch`, `ric`
Tests: `rcap-in-monospace`, `rex-in-monospace`.
Seen in the code: `pkg/css/css_primitive_value.go:84` lists `em rem ex ch ic lh rlh cap`; `pkg/css/style.go:1044` (`rlh`) and `:1093` (`cap`) resolve by suffix. The four root units are missing, so the declaration is dropped.
Blink: `CSSToLengthConversionData::FontSizes` and its `Rex`, `Rch`, `Ric`, `Rcap` (`core/css/css_to_length_conversion_data.cc`), unit types `kRexs`, `kRchs`, `kRics`, `kRcaps` (`core/css/css_primitive_value.h/.cc`). Each takes the metric from the **root element's** font, at the root's font size, zoom removed. Cite `file:line @ <SHA>` at both SHAs.
Do it the way `rlh` / `rem` are done here, for every place a length unit is recognised (parser, math functions, `getComputedStyle` serialisation, media queries if `rem` is handled there). On the root element itself the unit refers to the root's own font (as `rem` does); for `font-size` on the root read what Blink does and mirror it.
Unit tests first: each unit on a child of a root with a different font and size; on the root; inside `calc()`; with a root font that has no cap-height / x-height table values (Blink's fallbacks); the tests are named "-in-monospace", so cover a monospace root.

## PR 3: `font-size-adjust: from-font`
Test: `font-size-adjust-014`.
Seen in the plan survey: `from-font` is treated as "no adjustment" (`pkg/css/style.go`, the font-size-adjust getter; `pkg/text/css_font_selector.go` about :74).
Blink: `FontBuilder::UpdateAdjustedSize` `core/css/resolver/font_builder.cc:386-420 @ feb46ee8` (`size_adjust.IsFromFont()` at :404: the aspect value is read from the **primary font** for the chosen metric, then stored), `FontSizeFunctions::MetricsMultiplierAdjustedFontSize` (:414), `FontSizeAdjust` (`platform/fonts/font_size_adjust.h`). All five metrics (`ex-height`, `cap-height`, `ch-width`, `ic-width`, `ic-height`) take `from-font`. The computed value is the number, not the keyword: check `getComputedStyle` and inheritance (a child inherits the number, so it adjusts its own font to the parent's aspect).
Unit tests first: `from-font` alone; `cap-height from-font` and the other metrics; inheritance into a child with a different family; a font lacking the metric (Blink keeps `none`, :410); computed-value serialisation.

## PR 4: an empty family name is a name
Test: `font-palette-empty-font-family` (`@font-face { font-family: "" }`, `@font-palette-values { font-family: "" }`, `font: 48px ''`).
Seen in the plan survey: the empty string is dropped (`pkg/text/measure.go`, the family list walk about :455). Find every place that drops it: the `font` shorthand and `font-family` parser, the `@font-face` and `@font-palette-values` descriptor parsers, the family walk, the palette lookup.
Blink: read how `CSSParserFastPaths` / `css_parsing_utils::ConsumeFamilyName` and `FontFaceCache` treat `""` at both SHAs and cite it. An unquoted empty list item is still invalid.
Unit tests first: parse and match `""`; `'', serif` when no `@font-face` names `""` (falls through to serif); palette applied through the empty name.

## Files
Yours: `pkg/css/css_primitive_value.go`, `pkg/css/style.go`, `pkg/text/measure.go`, `pkg/text/css_font_selector.go`, their tests, new test files. Anything else (a parser file, `pkg/css/cascade.go`, `pkg/js/*`, `pkg/layout/*`, `pkg/render/*`): stop and report the file, the function and why, before editing it.

## Gate, per PR
`python3 scripts/wpt-gate.py <worktree> css-fonts css-values css-text css-writing-modes css-sizing` (PR 1 moves every lone-`monospace` text's size: add every section whose tests or reference pages mention `monospace`, counted with `grep -rlE 'monospace' pkg/visualtest/testdata/wpt-css3/<section>`, split into 2 or 3 gates as COMMON.md says). The orchestrator runs the full corpus before each merge. Every new failure on a test Chrome passes blocks: trace it to its cause; do not change a test to make it pass.
