# LOU-662, option B: a subpixel positioning setting, off in the reftest runner

Decided by Ian on 2026-12-27. Do not reopen the choice.

## What to build
- One setting that mirrors Blink's `use_subpixel_positioning` (WebFontRenderStyle::SetSubpixelPositioning,
  WebFontRenderStyle::use_subpixel_positioning, and the test-only WebTestSupport / FontRenderStyle paths; survey them at
  feb46ee808abee961e9321277b70b55697d3f8ad and take Blink's names). Default on: normal rendering is exactly as today.
- Off: Blink's path without subpixel positioning. SkFont advances are whole pixels, and HarfBuzz positions are rounded
  (RoundHarfBuzzBufferPositions, harfbuzz_shaper.cc:299-312, called at :357 @ feb46ee8): advance with kerning, and offsets.
  That is "prototype A" in ~/.claude/ticket-LOU-662/RESUME.md, not "prototype B".
- Only the reftest runner turns it off. Do it in a test file of pkg/visualtest (a TestMain, or where the runner starts),
  not in helpers.go, which PR #821 holds. Unit tests of other packages keep the default.
- A flag on cmd/l14render-file to draw a page as the runner does.
- One source for the setting. Layout and paint must never disagree: say in the PR how that is guaranteed. If it is a process-wide
  value, it is fixed before the first font is used, or it is part of every cache key that holds an advance (measureCache, the shape
  cache, glyph width caches). A test switches it both ways in one process.
- text-rendering: geometricPrecision asks for subpixel positioning in Blink whatever the setting (check FontDescription /
  FontPlatformData::SetupSkFont at the pin). Port that if louis14 has the property; otherwise list it.
- Vertical upright text: check what Blink rounds there; the prototype rounds horizontal text only.

## Starting material
- ~/lane-scratch/lou662/proto.patch (against 7d232661, before #848, #852 and #853): shaper, measure.go, simple_font_data.go,
  the string drawing and measuring in render.go, skia_text_metrics.go. It is a prototype with an environment switch: take the idea,
  not the code. Its own-advance arithmetic (`own`, `kerning` split) needs a Blink or Skia/FreeType citation or a simpler form.
- `PlacedGlyphs` draws strings from shaped glyphs so that the rasterizer does not shape again with fractional advances. Check how
  much of that is still needed: since #848 and #853 more text is drawn from layout's shape result.

## Expected
- Fixed: css-text-decor/text-decoration-inset-011 and css-text-decor/text-underline-offset-calc.
- css-fonts/font-size-adjust-010 stops passing. Chrome fails it too, and Ian was told. Explain it in the PR.
- css-fonts/small-caps-001 may start to pass; LOU-1313 owns it, so do not work for it.
- A new failure on a test Chrome passes stops the PR: report it with the cause.
- With the default setting no pixel changes: compare l14render-file pictures of at least 200 WPT pages with master's, byte for byte.
- Compare with Chrome: with the setting off, the widths of ASCII text in 3 fonts at 10 to 32px against chrome159.sh, which
  has full hinting and so whole-pixel advances. Known gap: hinting programs that change an advance (Sans 13.3px "w": 9 in Chrome,
  9.60 linear). louis14 has no TrueType hinting interpreter and gets none here.

## Not in this PR
- Where a glyph's x is rounded when drawn (whole or quarter pixel) is LOU-1274, which follows and reads this setting. Leave the
  setting easy to read from pkg/render and say in the notes how LOU-1274 gets it.

## Also correct
Four comments say Chrome always rounds advances; it does so only without subpixel positioning. On 7d232661: render.go ~6418 and
~7161, text_decoration_info_test.go:228, vertical_shape_result_test.go:255.
