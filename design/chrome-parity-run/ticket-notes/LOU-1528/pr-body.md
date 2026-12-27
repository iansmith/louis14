## What was wrong

louis14 had none of `Element.clientWidth`, `clientHeight`, `clientLeft` or `clientTop`, so a script that sized things from them computed `NaN`.

## What this does

`pkg/js/element_client.go` ports `Element::clientLeft` … `clientHeight` (`core/dom/element.cc:2537-2750 @ feb46ee808abee961e9321277b70b55697d3f8ad`):

- the padding box less the scrollbars, 0 for an element without a `LayoutBox` (inline, `display:none`/`contents`, detached);
- a text field's content box in the inline axis (`PhysicalClientRect`);
- a table's whole border box (`LayoutBox::StitchedSize`), also used for boxes split over columns, whose block-end border and scrollbar come from the last fragment that is not overflow only;
- the viewport less its scrollbars for the viewport's scroll element (the document element, in quirks mode the body), per document.

Not ported: the effective-zoom adjustment (louis14 does not model CSS zoom), and the viewport size for a `display:none` document element, which reads 0 (there is no view box to ask).

Expected values in the tests were read from Chrome 159 with 15px scrollbars.

## Tests

`css-values/vh-update-and-transition-in-subframe` goes from fail to pass. The frame's `documentElement.clientHeight` was missing, so the child script computed `NaN`; `TestElementClientSubframeViewportHeight` covers that part. The test also waits for a transition in the frame to end (LOU-1429). I did not check that transitions or `transitionend` work in frames, so this pass does not show that they do.

## Where louis14 still differs from Chrome

The accessors read the boxes louis14 builds, and these differ (outside this ticket's files):

- no box for column groups, columns, row groups, SVG `<text>` or MathML elements, so they read 0;
- a table row's box includes the side border spacing;
- an `overflow:scroll` table gets scrollbars, a table cell gets none;
- text inputs are `border-box` in the user agent sheet, and several form controls have other intrinsic sizes;
- a `textarea` reserves no scrollbar, and checkboxes and radio buttons have a 1px border;
- `offsetWidth` and `offsetHeight` of a box split over columns read its first fragment only, so they can disagree with `client*`;
- `<iframe width height>` attributes are ignored;
- `document.implementation` is not implemented, so a document without a view was not tested.

Each read updates layout, as `offsetWidth` does.

## Gate

`scripts/wpt-gate.py` on head `adafc04a`, merge-base `67317b60`: all four groups exit 0, no new failures.

| Section | Failing at base | Failing on branch |
|---|---|---|
| css-text | 304 | 304 |
| css-flexbox | 0 | 0 |
| css-values | 3 | 2 |
| css-pseudo | 9 | 9 |
| css-overflow | 10 | 10 |
| css-sizing | 6 | 6 |
| css-cascade | 0 | 0 |
| css-lists | 12 | 12 |
| css-tables | 2 | 2 |
| css-grid | 6 | 6 |
| css-ruby | 11 | 11 |
| css-display | 1 | 1 |
| css-scrollbars | 0 | 0 |
| css-logical | 0 | 0 |

The full corpus was not run.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
