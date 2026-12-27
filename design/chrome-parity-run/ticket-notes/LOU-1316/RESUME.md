# LOU-1316 (iframe part) — lane 4

- Branch fix/LOU-1316-iframe-presentation-attributes, base 0bf7c8f4, head 602f9434 (pushed).
- Done: RED + fix commits; css-sizing/dynamic-available-size-iframe passes.
- Gate running over 26 sections (all that use iframe/object/embed, plus css2), output in the session scratch dir `gate-<n>`.
- Next: judge gate by Chrome, open PR (no merge), /code-review high (max 3 rounds).
- selectors/of-type-selectors.xhtml and selectors/has-display-none-checked.html pass on master (baseline-0bf7c8f4).
- Follow-ups (report only): -webkit-baseline-middle layout; getComputedStyle "" for undeclared float/vertical-align;
  embed/object/img hspace/vspace; embed hidden; object border; embed/object IDL width/height/align.

## Final state
- PR https://github.com/iansmith/louis14/pull/815, head 1270f000, gate exit 0 (26 sections, 1 fixed, no new failures).
- /code-review high round 1: pin row + citation fixed; OPEN: default iframe border paints solid black (no inset
  painting; needs css/style.go + render/box_border_painter.go, outside the brief) — orchestrator's decision.
