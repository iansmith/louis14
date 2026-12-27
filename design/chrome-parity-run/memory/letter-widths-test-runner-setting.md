---
name: letter-widths-test-runner-setting
description: Ian's decision on whole-pixel letter widths (LOU-662) - fractional by default, whole pixels only in the WPT test runner
metadata:
  type: project
---

Ian chose option B on 2026-12-27: louis14 keeps fractional glyph advances by default, and a setting like Blink's `use_subpixel_positioning` turns them to whole pixels only in the reftest runner.

**Why:** `text-decoration-inset-011` and `text-underline-offset-calc` pass only with whole-pixel advances, and Ian wants 505 of 505 to stay reachable. Known cost, told to Ian before the choice: tests run with other letter widths than normal rendering, and css-fonts `font-size-adjust-010` (Chrome fails it too) stops passing.

**How to apply:** do not make whole-pixel advances the default, and do not remove the setting as an approximation. When a page and a test disagree on text positions, check the setting first. See [[chrome-parity-run-2026-12-22]].
