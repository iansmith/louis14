---
name: louis14-layout-box-gaps
description: Layout gaps seen 2026-12-27 while adding Element.client* (LOU-1528); tickets not filed by that lane
metadata:
  node_type: memory
  type: project
  originSessionId: <id>
  modified: 2026-12-27T00:46:46.381Z
---

Seen on master 67317b60 by comparing Chrome 159 with louis14 (LOU-1528 lane, which was told not to file tickets):
no LayoutBox for column groups, columns, row groups, SVG `<text>` or MathML elements; a table row's box includes the side border-spacing;
`overflow:scroll` tables get scrollbars and table cells get none; `<iframe width height>` attributes are ignored;
text inputs are `border-box` in the UA sheet (Chrome: content-box); no `document.implementation`.

**Why:** they make `clientWidth`/`clientHeight` differ from Chrome with correct accessor code.
**How to apply:** check this list before blaming the client*/offset* accessors; verify against current code first, then drop entries that are fixed. See [[chrome-159-runs-on-cloud-box]].
