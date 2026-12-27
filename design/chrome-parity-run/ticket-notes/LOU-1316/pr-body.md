## What was wrong

`css-sizing/dynamic-available-size-iframe` sets `iframe.width = '100'` and expects the frame's document to be laid out again. louis14 mapped none of `width`, `height`, `align` or `frameborder` on `<iframe>`, had no IDL property for them (the assignment made an expando), and had no `iframe { border: 2px inset }` user-agent rule. Laying the nested document out again already worked.

## What this does

- `iframe { border: 2px inset }` (`core/html/resources/html.css:1764-1766` @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). **This changes every iframe that does not set its own border.**
- `HTMLIFrameElement::CollectStyleForPresentationAttribute` (`core/html/html_iframe_element.cc:182` @ feb46ee808abee961e9321277b70b55697d3f8ad): `width`, `height`, `align`, `frameborder`.
- `ApplyAlignmentAttributeToStyle` (`core/html/html_element.cc:1136` @ feb46ee808abee961e9321277b70b55697d3f8ad), shared by `iframe`, `embed`, `object` and `img`. `<img align=center>` no longer gets auto margins (Chrome gives none).
- `embed` and `object` `width`/`height` go through `AddHTMLLengthToStyle` like `img`: `width="abc"` was `abcpx`, `"100abc"` was `100abcpx`.
- `HTMLIFrameElement.width`, `height`, `align`, `frameBorder` reflect the attributes (`html_iframe_element.idl`).

Expected values in the tests were read from Chrome 159.

## Open before merge: the border's colour

The box is right, the paint is not. Chrome 159 draws the default iframe border as `inset`: mid grey top and left, pale grey bottom and right. louis14 has no inset painting (`pkg/css` folds groove/ridge/inset/outset into solid, as it already does for `<hr>` and author `inset` borders), so it paints **a solid black 2px frame** where master painted nothing. The gate shows no new failure, but any page with a default iframe looks different. The fix is to port `CalculateInsetOutsetColor`, in `pkg/css/style.go` and `pkg/render/box_border_painter.go`, which are outside this ticket's files.

## Gate

Head 1270f000, merge-base 0bf7c8f4, exit 0. 26 sections (every one with an iframe, object or embed, plus css2). No new failures. Fixed: `css-sizing/dynamic-available-size-iframe`.

The other two tests of LOU-1316, `selectors/of-type-selectors.xhtml` and `selectors/has-display-none-checked`, already pass on master.

`go test` outside `pkg/visualtest`: one pinned row (`TestNaturalSizingPinned_LOU623/iframe`) moved to Chrome's 304x44. `cmd/l14open` has four failures that are the same at the merge-base.

## Not done here

- Layout treats `-webkit-baseline-middle` (`align=middle`/`center`) as `baseline`; it was not ported before either.
- `getComputedStyle` gives `""` for a `float` or `vertical-align` that nothing declares.
- `hspace`/`vspace` on `embed`/`object`/`img`, `<embed hidden>`, `<object border>`, and the IDL `width`/`height`/`align` of `embed`/`object`.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
