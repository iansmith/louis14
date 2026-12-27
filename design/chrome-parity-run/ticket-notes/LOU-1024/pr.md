A variable `@font-face` font is now measured, shaped and painted at its variation position, as in Chrome. Before, `font-variation-settings` was parsed and then ignored, and so were the axes that Chrome moves for `font-weight`, `font-stretch`, `font-style` and `font-optical-sizing`.

Fixes `css-text-decor/text-decoration-thickness-from-font-variable.html`.

## What changed

- **Position of an instance.** `FontFallbackList.getFontPlatformData` follows `FontCustomPlatformData::GetFontPlatformData`: `wght`, `wdth`, `slnt`/`ital` get the value the style asks for, limited to the face's range, or to the axis when the descriptor is absent or `auto`. `opsz` follows the font size. Then the `@font-face` descriptor's settings apply, then the property's. Settings that name an axis the font does not have are ignored.
- **`@font-face { font-variation-settings }`.** Read with the property's own consumer. An invalid value is dropped and the rest of the rule stays.
- **`FontSelectionRange` has Blink's `RangeType`**, which tells a range the descriptor gave from a default one. Equality ignores it, as in Blink.
- **One name for an instance.** The position is part of the font path, so every cache key (advances, metrics, shapes, paint) holds the merged settings. A font without axes keeps its path, its cache entries and its identity.
- **Font slots.** The glyph provider has 256. Instances use at most a quarter of them, and the one unused for longest is closed, so animated settings do not use them up.
- **Metrics.** Ascent, descent, x-height, cap height and underline position and thickness come from the instance (`MVAR`), with x-height and cap height rounded as FreeType rounds them.
- **Shared files.** `line_breaker.go` (only `resolveFont`), `render.go` and `svg_text_painter.go` make their fonts with the new `FontConfig.WithStyle`.

## Blink sources

- `platform/fonts/font_custom_platform_data.cc:105-262` @ feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159)
- `core/css/font_face.cc:669-997` @ feb46ee808abee961e9321277b70b55697d3f8ad
- `platform/fonts/font_selection_types.h:248` @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b

Expected values in the unit tests are Chrome 159's or come from the font's own tables.

## Gate

Head `cc2141f03`, merge-base `b5b5417eb`. `git merge-tree` with `origin/master` (`c69312f18`) is clean.

All exit 0, with no new failure in any section. `EXIT 0` came from four runs of `scripts/wpt-gate.py` on this head.

| Section | Failing at merge-base | Failing here |
|---|---|---|
| css-text-decor | 31 | 30 |
| css-fonts | 18 | 18 |
| css-text | 251 | 251 |
| css-values | 2 | 2 |
| css-pseudo | 10 | 10 |
| css-ruby | 10 | 10 |
| css-writing-modes | 2 | 2 |

## Review

Three rounds of `/code-review high`.

- **Rounds 1 and 2** are fixed with tests that failed first, apart from the follow-ups below. An ordinary font can now take an instance's slot when the provider is full. A reused font ID is no longer known by its old size. A family name with `/` or `%` no longer breaks the font's path. Instances opened in a host's own glyph provider get that provider's font IDs, and the renderer closes the ones it opened.
- **Round 3**: a citation without its commits is fixed (comments only). The other five findings are open and are the first group of follow-ups below.

## Tests that passed before only by luck

`css-fonts/font-face-{stretch,style,weight}-{auto,default}-variable` passed before only because both the test and its reference ignored the settings. They still pass, and now both sides look like Chrome.

I compared the reftests that use `font-variation-settings`, before and after, with Chrome 159's pictures. `text-underline-offset-variable` still fails: its line is at the wrong height, which is LOU-1021 (underline position). The suite does not check the assertions of the 11 testharness files that use the property, so I ran them separately: every page shows the same results before and after.

## Cost

A long page (400 headings and paragraphs), mean of 3 alternating runs on pinned cores. The layout differences are small but show in every run; the paint runs overlap.

| | Before | After | |
|---|---|---|---|
| Layout, no web font | 776.4 ms | 788.2 ms | +1.5% |
| Paint, no web font | 147.2 ms | 149.7 ms | +1.7% |
| Layout, static web font | 492.9 ms | 503.1 ms | +2.1% |

Measured on `59ff032f8`. The review fixes after it were not measured again.

Loading a variable font costs more: the 1.9 MB Noto Serif takes about 9 ms and 7.7 MB extra, once per registration.

## Open review findings (follow-ups)

- **An SVG image can close a font the page still uses.** The image is painted by a renderer of its own, which closes its temporary fonts when it ends, also one that the page's renderer has open. On master this can already make page text use another font or none. With this PR, an instance that takes the freed slot can lose it when the page's paint ends, and a renderer or layout that opened it before then keeps using the wrong slot. It needs a page font that layout did not open (synthesized small caps, for example), used at the same size in an SVG image, and then a variable font. I reproduced it in a unit test, not on a page. The fix belongs in `svg_image.go` and in how nested renderers are made: a nested one should not close what an outer one holds.
- **A host with its own `DirectGlyphProvider`** (nothing in louis14 or mazzy makes one today):
  - Instances that only layout opened stay open there, and can fill its 256 slots.
  - If both providers give an instance the same font ID, the host's provider is taken for the default one, and the instance is not closed.
  - Each painted text asks that provider for its instance again.
  - `newVerticalPositioning` looks up its face in the default provider. This is older than this PR.
  - All but the third need a way to ask a `TextLayout` for its provider, which is a change in textshape.
- `fontRuns` collects font IDs before drawing. When the provider is full, one of them can pass to another font in between.
- `fontListKeyIDs` has no limit, like the measure and kerning caches.
- An instance that fails to open is tried again each time.

## Still different from Chrome (follow-ups)

- `FontFace.variationSettings` from script is not supported.
- Layout does not round or hint each glyph's advance as Chrome does, so widths differ by up to 0.5px a glyph.
- textshape opens fonts at whole px sizes: text at 61.44px is 238.25px wide, 244px in Chrome. Heights of static fonts are also taken at whole sizes.
- No synthetic italic or bold for web fonts.
- An invalid later descriptor in an `@font-face` rule seems to replace a valid earlier one (from reading the code, not tested).
- The specified value of `calc()` in `font-variation-settings` serializes as empty (`calc-in-font-variation-settings.html`, same before this PR).
- Ink skipping of decorations works only for Ahem.
- `resource.Louis14Renderer` lays out without the web fonts and only paints with them.
- Measure and kerning caches have no limit, so animated settings make them grow.
- Speed, not from this PR: `defaultFontsDir` calls `os.Executable` each time (18% of layout time on the test page), and `Style.longhandValue` parses initial values again on each read.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
