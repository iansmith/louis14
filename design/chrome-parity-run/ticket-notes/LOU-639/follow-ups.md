# LOU-639: differences from Chrome 159 left in place

Chrome 159 = feb46ee808abee961e9321277b70b55697d3f8ad.

## Outside pkg/js
- `drawImage` of an SVG source (`<img>`, SVG `<image>`, CSSImageValue) at another size scales the pixels of the SVG drawn
  at its natural size; Chrome scales the drawing. Needs pkg/render. Pinned in `cssImageValuePixelDifferences`.
- `std/net.DecodeDataURL`: a base64 `data:` URL with a `#fragment` does not decode; affects every image load. Pinned there too.
- `graphics.SampleBilinear` samples at the exact point, Skia at 1/16 pixel rounded down: up to 3 levels in a scaled bitmap.
- `css.Style.ComputedBackgroundSize` ports the older rule (a9f50e52: size list cut or repeated to the image count, no `auto`
  after a lone width). Chrome 159 keeps the size list and prints `10px auto`. pkg/js no longer uses it (`sizeCSSText`). Other background longhand lists and mask-size not checked.
- `css.propertyAliases` has 6 of Blink's aliases; the rest are in `aliasTargets` in pkg/js because the declaration parser does
  not resolve them. With both an alias and its property set, `declaredName` takes the property (cascade order is lost; a UA
  rule's `box-sizing` beats a declared `-webkit-box-sizing`). The fix is the full table in pkg/css.
- `css.serializeString` is not exported; `serializeCSSString` in pkg/js is the same port again.

## Typed values
- CSSUnitValue / CSSMathValue, CSSPositionValue, CSSTransformValue and CSSUnparsedValue are bare CSSStyleValues (in the PR body).
- Custom property text escaping.

## Review round 3 (on acb0d8eb): real, NOT fixed, measured in Chrome 159 and louis14
Keyword typing: FIXED in 790f05c4 (`listProperties`, checked against a sweep of 636 names).
Still open, new in this PR:
- `fillStyle` alpha 99.9% / 99.95% in modern `rgb()`, `hsl()` and comma `hsla()`: Chrome `rgba(1, 2, 3, 1)`, louis14 opaque hex.
  Cause in pkg/css: `parseAlpha`, style.go:4443 (called at :4427 modern, :4696 hsl legacy, :6423 rgb legacy). Blink rounds a
  NUMBER alpha to 8 bits (css_parser_fast_paths.cc:758 @ feb46ee8); a percentage, calc() or hwb() keeps its value, and
  css_color_function_parser.cc:355 rounds for rgb() with commas only. `css.Color.A` keeps no trace of the spelling.
  Known pairs are in TestCanvasFillStyleSerialization.
- `String(new CSSKeywordValue('BLOCK'))`: Chrome `block`, louis14 `BLOCK` (css_style_value.go:51); `.value` keeps its case in
  both. Also `container-name: BAR`, `grid-row-start: BLOCK` read through the map. Nit, not fixed.
getComputedStyle text, older than the PR (Chrome <- louis14):
- `background-clip: TEXT,border-box`: `text, border-box` <- `text,border-box`; also -origin, -attachment. Fix: layersCSSValue.
- `cursor: image-set(url(a.png) 1x) 3 4, wait`: options serialized <- as declared. `url(a.png) 1.5 2`: `1 2` <- `1.5 2`.
- `animation-iteration-count: INFINITE, 2`: `infinite, 2` <- `INFINITE, 2`; `container: Foo / SIZE`: `Foo / size`.
- `caret-color: auto`: `rgb(0, 0, 0)`, plain CSSStyleValue <- `auto`, CSSKeywordValue.
- `counter-increment: Foo`: `Foo 1`; `counter-reset: Foo`: `Foo 0` <- `Foo`.
- `display: block flow`: `block`; `-webkit-flex`: `flex` <- as declared.
- `opacity: 50%`: `0.5`; `transition-duration: 100ms`: `0.1s`; `clip-path: url(#Foo)`: `url("#Foo")` <- as declared.
Correction: `color: rgb(1 2 3 / 0.999)` and `hsla(200,30%,40%,.999)` read `rgb(...)` in Chrome too, but only with a NUMBER alpha;
a percentage, or hwb(), gives `rgba(..., 1)` for a computed colour as well.

## Last review (on 790f05c4), older than the PR
- `parseAlpha` (pkg/css/style.go:4440) returns 1 for an empty string: `rgba(1,2,3,)`, `rgb(1,2,3,)`, `rgba(1 2 3 / )` are
  accepted; Chrome keeps the old colour.
- A custom property holding `url(a.png)` reads as an absolute URL; Chrome as written (LOU-669).

## Keyword types that still differ because the text differs (LOU-669)
The full lists are `singleKeywordTypes` and `mixedKeywordTypes` in pkg/js/computed_style_property_map_test.go: 73 names with no
computed value here (shorthands, logical properties), keywords Chrome turns into numbers or positions (font-weight, border
widths, object-position, offset-rotate, step-start/step-end ...), names Chrome has no value for (size, page-orientation ...),
caret-color auto, `stretch` sizes. Not swept: lists of several values; 89 names take no identifier.

## getComputedStyle values (LOU-669), which the map shows too
- An unset property without an initial value here reads "" and is not in the map (fill, stroke, -webkit-tap-highlight-color,
  row-rule-color, grid-template-*, color-scheme, transition-property, ...). `color: currentcolor` with no inherited colour: "".
- Shorthands: `transition` is not expanded, `font` reads "", most others too.
- Math: `min(10%, 20%)` is not folded to `10%`; em inside min/max/clamp with %; `calc(1e9px + 10%)`; an infinite or NaN
  percentage stays as declared (Chrome `3.40282e+38%`, `0%`); `fit-content(5em)` (Chrome `auto`); em in grid-template-*.
- `background-position` with min()/max() of a percentage stays as declared; `background-position-x/-y` longhands are not
  implemented in pkg/css; `mask-position`, `mask-repeat`; gradients as declared.
- Colours: `rgb(none ...)`, `rgb(from ...)`, `color-mix()` are not converted; AccentColor is 0,95,204, Chrome 0,117,255.
- A string URL in `image-set()` stays relative.
- Keywords: `list-style-type: DISC`; `color-scheme: ONLY LIGHT` (Chrome `light only`); `content: NONE` (`normal`);
  `grid-auto-flow: row dense` (`dense`); `font-weight: bold` (`700`); `-webkit-fill-available` (`stretch`); font-family
  generic names in upper case and unquoted multi-word names.
- A border width of 3px with style none.
- `constructor` comes at another place in the own names of the prototypes.
- Used values: `margin-left: 10%` 70.5469px (Chrome 78.3906px); h1 margin-top 10.72px (21.44px); td padding 0 (1px);
  blockquote margin-left 0 (40px).

## pkg/css clean-ups this PR would use
- Delete `Style.ComputedBackgroundSize`/`valueForFillSize`: no caller now. Export `serializeString`, `splitComponentValues`,
  a length conversion; a unit on `css.Length` (0px and 0% are the same); complete `isColorProperty`.
- Round a legacy colour's alpha to 8 bits in the parser (pkg/render/render.go:4623 truncates `c.A * 255`).

## When a style's image has loaded
- A frame's lifecycle update is skipped until computedStyleMap is named in a script of the document or called. A page that
  first reaches it from text the engine does not scan (a string timer, a name built at run time) finds an image an earlier
  task set still loading. Event handler attributes are scanned.
- A style attribute set again with the same URL counts as the same value.
- An `<img>` for a URL a style has loaded is not complete at once.
- A value held from an element displayed later, with no style read since.
- Images of pseudo-elements, image-set(), content, cursor and mask are not tracked.
- In a child frame computedStyleMap has no values: a layout pass hands over the page's styles only.

## Found while recording computed_style_computed_values (review round 1), not in its scenario
- `getComputedStyle(x).width/height` of an element with a box is the border-box size (`usedValueFromBox` reads `box.Width`):
  `width:10px` with a 3px left border reads `13px`, Chrome 159 `10px`. Older than this ticket.
- `-webkit-cross-fade()` is an unknown function to the declaration parser (`isKnownCSSValueFunction`, pkg/css/stylesheet.go),
  so `background-image` reads `none`. Chrome 159: `-webkit-cross-fade(url("..."), url("..."), 0.5)`, a percentage as a
  number clamped to 0..1.
