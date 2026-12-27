---
name: chrome-159-runs-on-cloud-box
description: The real Chrome 159 headless binary runs on the Linux cloud box through a wrapper script; use it to measure what Chrome does
metadata:
  type: reference
---

`~/lane-scratch/plan-2026-12-22/chrome159.sh dump FILE.html [WxH]` (DOM after scripts) or `shot FILE.html OUT.png [WxH]`. The bare binary (`~/lane-scratch/c15/chrome159/chrome-headless-shell`) fails with missing libatk and others; the wrapper points it at the libraries in `~/.claude/ticket-LOU-1287/float-fuzz/chrome-libs` and at louis14's `fonts/`. Do not delete those two directories. Pass/fail of WPT tests still comes from wpt.fyi: see [[chrome-parity-run-2026-12-22]].

The wrapper passes `--hide-scrollbars`: `overflow: scroll` takes no room there, so an element looks as if Chrome gave it no scrollbar. To measure scrollbars use `~/.claude/ticket-LOU-1568/compare/chrome159-bars.sh` (the same without the flag). **Why:** a review reported a false bug from it (2026-12-27).
