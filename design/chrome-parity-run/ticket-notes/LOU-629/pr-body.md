## What
Lays out and paints the HTML content of SVG `<foreignObject>`, which painted nothing before (LOU-629).

- The element is laid out as a block of the size of its `x`, `y`, `width` and `height` (Blink's `LayoutSVGForeignObject::UpdateSVGLayout`, `core/layout/svg/layout_svg_foreign_object.cc:96-177 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b`).
- Its layer paints at the element's place among its SVG siblings, inside the SVG transforms, and never in the `<svg>`'s z-order (`core/paint/svg_container_painter.cc:137-146`, `core/paint/svg_root_painter.cc:83-92`, same SHA).
- It is a stacking context and contains fixed and absolute boxes. A mask that references a `<mask>` is applied as the SVG one.
- Along the way: a `visibility:visible` element in a hidden SVG container now paints.

## Tests fixed (3)
- `css-transforms/transform-box/view-box-mutation-003`
- `filter-effects/backdrop-filter-svg-foreignObject`
- `css-images/image-orientation/image-orientation-none-cross-origin-svg`: not a target. Its second row is an `<img>` in a `<foreignObject>` in each of four `<svg>`s; those images painted nothing before, and the reference shows them.

## Conditional processing and `<switch>`
louis14 painted every child of a `<switch>` and ignored `requiredExtensions` and `systemLanguage`. With `<foreignObject>` painted, such pages would be worse than on master, so this PR implements both, as Blink does (`SVGTests`, `core/svg/svg_tests.cc`, and `LayoutSVGTransformableContainer::IsChildAllowed`, `core/layout/svg/layout_svg_transformable_container.cc:39-75 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b`). All expected colors were measured in Chrome 159.

- An element that fails its attributes has no layout object: no box, no painting, no counters, no positioned descendants, and the resources in it do not resolve. A `<switch>` lays out only its first valid child; an element that never paints (`<title>`, `<defs>`, an unknown one) takes that place too.
- Gradients, `<stop>`, `<filter>`, `<clipPath>`, `<marker>`, `<mask>` and `<pattern>` keep working with a failing attribute. For `<mask>` and `<pattern>` that is Chrome 159's behavior (`svg_mask_element.h:53-55`, `svg_pattern_element.h:76-78 @ feb46ee808abee961e9321277b70b55697d3f8ad`); a9f50e52 still dropped them.
- The languages are Chrome's default for en-US, `en-US,en` (`components/components_locale_settings.grd:387-389`, same SHA).

Three more kinds of page would have become worse than on master, and are now as in Chrome:
- A `<foreignObject>` in an element without a visible layout object (`<metadata>`, `<marker>`, an unknown element, `<text>`, ...) does not paint. Neither do shapes there, which master paints.
- An `<a>` in an `<a>` does not paint.
- The `display` presentation attribute works on SVG elements, and only there.

## Gate
`wpt-gate.py` on 4114deca against merge-base 2c99ef17: exit 0, no new failures, in 17 sections: filter-effects, css-masking, compositing, css-ui, css-transforms, css-display, css-overflow, css-lists, css-position, css-text-decor, css-images, selectors, css-contain, css-backgrounds, css-sizing, css-flexbox and css-pseudo. Build, vet and the unit tests of the changed packages pass.

## Changed after code review
Three rounds on the `<foreignObject>` itself, then three on this head's additions. The last round found two comment nits and no bug.

- A masked `<foreignObject>` is painted on the canvas and then blended back outside its mask, so blending inside it sees the backdrop, and nothing paints past its box or its mask region.
- Gradients in it work inside an opacity group and under a CSS transform.
- An `<svg>` child of an HTML element in it is laid out; an HTML child directly in an SVG container still is not.
- Percentages of its mask region are resolved in the `<mask>` element's own viewport, as in Blink.
- Conditional attributes set by script count, animation elements fail with their ancestors, and `<ol reversed>` and other counts skip what is not laid out.
- A `<clipPath>` with only a `<use>` of an element that is not laid out clips everything away, as on master.
- `BuildSVGTree` and `buildSVGTreeWithResources` were two copies of one walk; now there is one.

A test case was corrected on the way: "marker" expected the content of a `<marker>` to paint, but louis14 does not paint markers, and the case passed only because that content was painted where it is written. A gradient in a `<marker>` with a failing attribute now tests the same rule.

## Position of the boxes before paint
`alignSVGForeignObjects` moves the boxes when the paint layers are built. Checked that nothing reads a wrong position before that:

- louis14's child fragment offsets are all from the parent's content box (`fragment → box` adds the border and padding, `pkg/layout/engine.go:767-772`), so the `<foreignObject>`'s offset follows the same convention. With padding and border on the `<svg>`, its boxes are at the same place before and after the paint tree is built. For an `<svg>` at a fractional position they move by less than a pixel, by the snapping only.
- `offsetTop`, `offsetLeft`, `offsetWidth`, `offsetHeight` and `scrollIntoView` in the content give Chrome's answers, the offsets again after a frame and at a fractional position too. `getBoundingClientRect` always returns zeros in louis14, as on master.
- Scrollable overflow: with `overflow:visible` on the `<svg>`, `scrollWidth` and `scrollHeight` of the document and the scroll range of a scroller around the `<svg>` are Chrome's: the content of an `<svg>` adds nothing to them, in a `<foreignObject>` or not.

## Not like Chrome yet
Chrome leaves a `<foreignObject>`'s `x` and `y` out of the area of its `filter` and `backdrop-filter`; louis14 does not copy that quirk (it needs `render/render.go`). A `<foreignObject>` in an SVG image is not handled. CSS counters still count SVG elements that have no layout object for another reason than the attributes above (a class on a `<title>`, say), as on master.

🤖 Generated with [Claude Code](https://claude.com/claude-code)
