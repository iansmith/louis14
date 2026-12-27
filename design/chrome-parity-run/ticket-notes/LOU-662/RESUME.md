# STATE 2026-12-27, step 2: two PRs ready for the orchestrator (this part is the current one)

- NEITHER is merged before Ian's yes on losing css-overflow/line-clamp-ellipsis-001. The orchestrator merges: mazarin first, then louis14.
- mazarin: https://github.com/iansmith/mazarin/pull/164, head 97b042da40c63109d90de55b162c259ba69d1f41. Adds textshape.SetFontAntiAlias; default masks unchanged. Four reviews; the last one's 4 small findings are known differences in the PR text.
- louis14: https://github.com/iansmith/louis14/pull/868, head 215d5f116ba298148b4bc0600a0a2d25c11a9a3e, merge-base 6d0f001a. TestMain in pkg/visualtest + l14render-file -web-test-text. One review: no bugs, 2 nits (one fixed, one is a follow-up).
- Gate, 46 sections, on these heads (~/lane-scratch/lou662/gate3): failing 446 -> 441, 6 fixed, 1 lost, nothing else. No new pass only through a tolerance (133 -> 96 passes with a tolerated difference).
- Work places, keep until both are merged: ~/lane-scratch/lou662/alias/mazzy (own clone), ~/lane-scratch/lou662/alias/louis14 (worktree whose ../mazzy is that clone).
- After the merges: update ~/mazzy with git pull --ff-only, or louis14 master does not build.

# STATE 2026-12-27, PR ready for the orchestrator (older: step 1, #861, merged as e232a416)

- PR https://github.com/iansmith/louis14/pull/861, head faef2fef48a4c0edfb8505f9dbd62ad2d66e00f4, merge-base 7c565112f. Not merged; the orchestrator merges.
- Option 1 (orchestrator): the PR has the setting only. The reftest runner's switch is left out; LOU-662 stays open.
- Gate of all 46 sections on this head: PASS, no test changed (~/lane-scratch/lou662/gate/pr4). 399 of 400 pages byte-identical with master; the 400th is cut off by the 30 s script limit on both.
- /code-review high: 3 rounds, then one extra round for the commits after 1cdc61998. Its 2 findings are follow-ups in the PR text.
- Step 2, prototype of text without anti-aliasing in the runner plus the switch, all 46 sections on 1cdc61998: 6 tests fixed, 1 lost (css-overflow/line-clamp-ellipsis-001: no wpt.fyi result, Chrome 159 in WPT mode passes). Failing 446 -> 441.
  Cause of the loss: hinted widths (288px in Chrome, 301px here, 300px box). No bundled .ttf has an hdmx table, so only a hinting interpreter gives them.
  Waiting for the orchestrator's decision; do not start the real change before it.
  Patches: prototype-alias/mazarin.patch (on mazzy fd747806), prototype-alias/louis14.patch (on 1cdc61998; go.mod needs ../mazzy to be the patched clone).
- The scratch worktrees (aa/l14, trees/base, trees/proto) are removed; proto_test.go of the first prototype is in this folder.

# STATE 2026-12-27 evening (older)
Branch feat/LOU-662-subpixel-positioning: ebfcbe7f0 (RED), f69afe524 (implementation). NOT pushed, no PR. Merge-base 9c39fcf1a.
Waiting for the orchestrator (thread <id>): the gate is red, see below.

Gate, all 46 sections at f69afe524 (~/lane-scratch/lou662/gate/final/g1..g4.txt): groups 2 and 4 pass, 1 and 3 fail.
- Fixed, Chrome passes: text-decoration-inset-011, text-underline-offset-calc, text-wrap-balance-005, text-wrap-balance-line-clamp-005.
- Fixed, not on wpt.fyi: css-fonts/small-caps-001, CSS2/display/display-inline-001.
- Lost, Chrome passes: css-ui/caret-shape-block-001, -001-vlr, -001-vrl, -001-sideways-rl, -002 (2-3 faint pixels each).
- Lost, not on wpt.fyi: css-overflow/line-clamp-ellipsis-001.
- font-size-adjust-010 still passes.
Chrome 159 on the lost tests, pixels different (Liberation Serif; pages in ~/lane-scratch/lou662/caret):
  mode                                caret 001, 002   caret vertical (3)   line-clamp-ellipsis-001
  full hinting, AA (whole widths)     2                0                    177-179
  full hinting, NoFontAntialiasing    0                0                    0
  slight hinting, AA (fractional)     0                0                    0
  chrome159-wpt.sh (slight, no AA)    0                0                    0
Carets: the reference's highlight clips "t" at its part's edge, now the whole-pixel advance; the faint ink past it shows in the test only.
line-clamp: "...on a single" is 301px whole, 294.98 fractional, 288 in WPT mode, in a 300px box.
chrome159-wpt.sh has subpixel positioning on, but its widths are whole too: text without AA uses FreeType's mono hinting.

# Decision, 2026-12-27: Ian chose option B

A setting that mirrors Blink's use_subpixel_positioning (WebFontRenderStyle::SetSubpixelPositioning). Default: on, fractional
advances as today. Only the reftest runner turns it off, and advances, kerning and offsets are then whole pixels (prototype A).

- Waits for: #853 (render.go, harfbuzz_shaper.go) and a free lane. Not for #821: turn it off in the runner's test file or a
  TestMain in pkg/visualtest, not in helpers.go.
- Measuring and painting must read the same setting; it is part of any font or shape cache key, or fixed before the first use.
- A flag on cmd/l14render-file, so a page can be drawn as the runner draws it.
- With the setting off, Skia rounds a glyph's x to the nearest whole pixel (+1/2, floor); with it on, to quarter pixels (+1/8).
  LOU-1274 does that part and should read the same setting. Order: this ticket first.
- Expected: +2 (text-decoration-inset-011, text-underline-offset-calc); font-size-adjust-010 stops passing (Chrome fails it
  too, Ian was told). Full merge check, since text moves on every page of the runner.
- Correct the four comments that say Chrome always rounds (render.go, text_decoration_info_test.go, vertical_shape_result_test.go).

# LOU-662: state on 2026-12-27 (newest first; where the older notes below differ, this part is right)

No commit, no PR. Ticket branch feat/LOU-662-rounded-advances is clean at 7d232661. Waiting for the
orchestrator's decision (thread <id>) on the results below.

## Results
- Gate at 7d232661, sections css-text, css-text-decor, css-fonts, css-inline (lists: ~/lane-scratch/lou662/gate/{A,B}*.txt), exit 0 for both:
  - A: fixed text-decoration-inset-011, text-underline-offset-calc, css-fonts/small-caps-001; lost css-fonts/font-size-adjust-010 (Chrome: F).
  - B: fixed text-decoration-inset-011, text-underline-offset-calc; lost font-size-adjust-010 (Chrome: F).
- Both target tests need whole-pixel advances. With text-rendering: geometricPrecision added to test and reference, Chrome 159 in
  WPT mode fails both itself (offset-calc 90 pixels, inset-011 15), with anti-aliased box edges as in louis14. No narrower cause.
- small-caps-001 (louis14's own test, not in WPT) passes in Chrome with fractional advances too: it needs the synthesized small
  caps drawn from the shape result, not rounding.
- Share of glyph advances equal to round(linear), ASCII, 10-32px: full hinting 99-100%; WPT mode Serif 74%, Sans 83%, Mono 100%,
  Atkinson 99%, DejaVu 89%; slight + AA is within 0.008px of the linear advance (page tgt/rate.html).
- Sans 13.3 (118 against Chrome's 117): the w is 9.60 linear, 9 in Chrome by the font's hinting program. Out of scope.
- macOS: fractional advances and linear metrics, mac/font_platform_data_mac.mm:216, :258, :263 @ feb46ee808abee961e9321277b70b55697d3f8ad.

## Tools, all in ~/lane-scratch/lou662
- chrome159-wpt.sh dump FILE [WxH] | shot FILE OUT.png [WxH]: Chrome 159 as wpt.fyi runs it on Ubuntu 22.04. It differs from
  chrome159.sh in three things: slight hinting instead of full (wpt-mode.conf; subpixel positioning is on then), Liberation 1.07.4
  (fonts-liberation-1.07.4/) instead of louis14's, and --enable-blink-features=NoFontAntialiasing. chrome159.sh is unchanged.
- chrome.sh CONF dump|shot ...: same binary with any font config. fA3.conf = full hinting + AA, wpt-mode.conf = slight + AA.
- trees/proto: detached worktree at 7d232661 with the uncommitted prototype, LOU662=A|B switches it on (copy: proto.patch,
  which lacks proto_test.go). Remove with git worktree remove when the ticket ends.
- diffat.bin A B (differing pixels), pngdiff.bin A B... (counts), rows.bin FILE Y... (colour runs).

## Fonts
Liberation 1.07.4 is only in the scratch directory. It was removed from the worktree's fonts/, which is a real directory
of links, not a link to the main tree's folder. Nothing was added to the main tree.

---
# Older notes

# LOU-662 resume (lane 2)
Branch feat/LOU-662-rounded-advances, base 7d232661. Scratch ~/lane-scratch/lou662.

## Settled first: subpixel positioning in the WPT run (2026-12-27)
The brief's premise is WRONG for the WPT run. Evidence:
- web_font_render_style.cc:106-113 @ feb46ee8: setSubpixel(force || use_subpixel_positioning), force = not a web test && hinting != kFull.
- wpt.fyi Chrome = full Chrome on Ubuntu 22.04 (fontconfig hintslight), run by wptrunner chrome.py with
  --enable-blink-features=NoFontAntialiasing (since wpt 74cd5cacad, 2025-06-18): aliased text, FreeType mono hinting.
- chrome159.sh uses a fontconfig with no hintstyle = full hinting + antialiased => subpixel off, linear advance rounded.
- wpt.fyi screenshots of run 6324166513655808 (159.0.8154.112) against local Chrome, Ubuntu's Liberation 1.07.4,
  NoFontAntialiasing: slight hinting = 0 px different on most pages where the configs differ, full hinting never 0 (r3.txt, cmp3.py; confs fA3=full fB3=slight).
- So in WPT: glyph's own advance = FreeType's HINTED advance (whole px, X@22px = 15 not 16), kerning and offsets NOT rounded.
- Kerning whole in the full-hint mode: RoundHarfBuzzBufferPositions, harfbuzz_shaper.cc:299-312, called :357 @ feb46ee8.
Temporary font download: <worktree>/fonts/liberation-ubuntu2204 (gitignored; delete before the gate).
