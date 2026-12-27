# LOU-1330 follow-ups (PR #739, head 68388d91, merge-base 941615ac)

Master has every gap below too. "Regresses" marks one that makes a value wrong here that was right on master, because a second error on master hid it.

## 0. Last review (3fbc39d4..53ceb66b) and the hue fix
The hue of an achromatic operand of color-mix() is fixed (53ceb66b, 68388d91; probes achromatic-hue.in/.out, relative-hue.in/.out: C Chrome, B merge-base, H head). achromatic-hue-prototype.diff is superseded. Open from the review, all wrong on master too; louis14 = longhand at the head:
- `column-rule: 2px solid rgb(1 2 3)` is dropped (isValidColumnRuleShorthand, stylesheet.go, splits at every space)
- `background-color: rgb(from red calc(r * 0.5) g b)`: Chrome rgb(128, 0, 0), louis14 rgb(0, 0, 1); a channel keyword inside calc() is not substituted (substituteRelativeComponents, style.go). `oklch(from red calc(l * 0.8) c h)` is black
- `background-color: hsl(calc(120deg) 100% 50%)`: Chrome lime, louis14 drops it
- `background-color: color-mix(in srgb, red 30%, blue 30%)`: Chrome alpha 0.6, louis14 1
- `background-color: color-mix(in display-p3, red, lime)`: Chrome color(display-p3 0.688 0.593 0.218), louis14 rgb(128, 128, 0)
- `background-color: color-mix(in srgb, notacolor, blue)`: invalid in Chrome, louis14 paints rgba(0, 0, 128, 0.5)
- `background-color: color(rec2020-linear 1 0 0)`: invalid in Chrome, louis14 paints rgb(255, 89, 89); drop the name from parseColorFunction
Found with the fix:
- Regresses, one form of 394: `color-mix(in hsl, hsl(from hsl(from red h 0% l) h s l), blue)`: Chrome and master rgb(191, 64, 191), louis14 rgb(64, 64, 191). Color is 8-bit sRGB, so a gray origin loses its hue; master used 0, which is the hue of red. With `green` master is wrong too
- `color:lime; background-color:color-mix(in srgb, rgb(from currentcolor r g b), blue)`: Chrome rgb(0, 128, 128), louis14 rgb(0, 0, 128). parseColorWithPercentCC takes the origin's currentcolor as black; ParseColorWithCurrentColor would do
- `color-mix(in lch, transparent, orange)`: Chrome rgba(255, 165, 0, 0.5), master rgba(144, 63, 52, 0.5), louis14 rgba(120, 80, 20, 0.5) (alpha not premultiplied; now further away)
- `color-mix(in oklch, oklch(0.985 0 0), lime)`: Chrome rgb(255, 213, 111), master rgb(225, 243, 122), louis14 rgb(255, 225, 190) (gamut mapping; now further away)
- A missing component other than the hue is 0 in color-mix(), not that of the other colour: `color-mix(in lch, lch(none 40 30), blue)`
- srgbToLab (style.go) has its own sRGB matrix and a D50 white (0.96422, 1, 0.82521) that the matrices do not map white to: gray has a small chroma, and some mixes differ from Chrome by 1 of 255. One matrix (sRGBToXYZD65) and one D50 white would fix it

## 1. Border radius and paint_layer.go (separate ticket already planned)
- Literal zero corner beside a one-value border-radius; always expand to corners, with the fragment corners. Rows: literal-corner-rows.txt
- `transition: border-radius` with differing corners (regresses); `transition-property: border-top-left-radius` with a one-value radius; child `border-radius:inherit` during the parent's transition (transition.go:1102)

## 2. @property
- Not read: custom properties always interpolate (regresses, the largest cause), `inherits:false`, initial values, `<color>`; `--l1:var(--l1)` gives the registered initial value

## 3. Colours (stylesheet.go validators, ParseColor)
- `env()` in a colour dropped by the parser (regresses); default link colour of `a`
- `color-mix(in …)`: the result ignores the alpha multiplier of percentages that sum below 100%, alpha is not premultiplied, operands are not validated in longhands, three operands, wide RGB spaces mix in sRGB, oklch gamut mapping. `color-mix(/**/ in hsl …)`, a comment and a space before `in`, mixes in sRGB. One premultiplied mixer should serve this and `consumeColorMixFunction` (style.go)
- Math that louis14 cannot evaluate inside `alpha()` keeps the origin's alpha, inside `color-mix()` gives equal parts; math on an angle, sin(), sibling-index() and math on relative channels are not computed (currentcolor in a line shorthand)
- Longhands accept `color-mix(in rec2100-pq, …)` and `light-dark(none, blue)`; `color(srgb 30 0 0)` paints white. Two grammars, consumeColorSyntax and ParseColor, can drift: ParseColor should use the first
- `currentcolor` inside a colour function for callers of plain `ParseColor`: SVG paint (svg_style.go:396), stop-color, flood-color, drop-shadow, selection paint
- Animation and transition endpoints (animation.go:1013, transition.go:190): `currentcolor` inside a colour function reads as transparent black (master has it for `rgb(from currentcolor …)`), `light-dark()` gives the light colour, and Chrome interpolates these in oklab, louis14 in sRGB
- `light-dark()` nested in shadows and gradients; an inherited `color-scheme` is not seen by `light-dark()` (resolveInheritValues runs before ApplyInheritedProperties); `light-dark(red, foo)` accepted by stylesheet.go:5272; `contrast-color(light-dark(…))` dropped
- Bare `currentcolor` as the `color` of a pseudo-element is black

## 4. Math
- Typed arithmetic (CSSMathType): `calc(4px / 2px)`, `flex:1 calc(3 * (4px / 2px)) 2em`, `order`/`z-index`/`opacity`, `letter-spacing`/`word-spacing`/`text-indent`/`tab-size`, `line-height:calc(1px/2px)` used as a length (regresses)
- Upper-case names (`CALC()`, `MIN()`) in longhands (regresses); `-webkit-calc`; round/mod/…, `pi`; units rex/rch/ric/rcap; `calc(1px / 0)`
- Negative calc() not clamped in non-negative longhands (`flex:2 1 calc(1px - 5px)` regresses, `column-rule-width`)
- `order: calc(calc(1 * 2) * 2)` not evaluated; `calc(calc(0 + 13px) + var())` dropped at parse; `calc(1px+2px)`, `calc(4px*8px)` accepted; `font:calc(1px - 5px)/2` line-height

## 5. Literals accepted that Chrome rejects (regresses where master split a function at a space)
- `border-width:1px 1px 1px red`, negative or percentage border-width, `margin:foo(1px) 2px`, `font-size:red`, `line-height:calc(lime*2)`, `padding-block:rgb(1, 2, 3)`, `border-top-style:auto|clip|scroll`, `text-underline-offset:2`, `text-decoration-color:5px`, `outline-color:5px|auto`, `outline-width:calc(3 * 1)`, `flex-shrink:-1`, `outline:hidden 2px`, `border:1px inherit`, longhand with two values. In keyframes too
- Not split: `margin:10%20%`, `border:1px solid#f00`
- Upper-case keywords stored as written (`border-top-style:Hidden`, regresses)
- Not checked after substitution: `visibility`, `list-style-type`, SVG fill/stroke/fill-rule/stroke-width/*-opacity (regresses)
- Quirks mode not tracked (`margin:5`); SVG inline style and presentation attributes with a unitless var() (regresses)

## 6. Animations and transitions
- `line-height` interpolates between number and length/percentage (regresses)
- Transitions to or from an undeclared value (regresses); `transition-behavior: allow-discrete`; logical property under inherited rtl; child transition starts from the parent's animated value
- `all:…` does not reset transition longhands (regresses); `!important` against transitions
- Keyframe with a logical and a physical property of one side loses their order (regresses)
- Keyframe `attr()` naming the same missing attribute as another custom property counts as a cycle (regresses)
- Keyframes with initial/unset/revert/invalid var() flip at the midpoint; neutral keyframes without an initial value flip; `padding-block:var(--l2)` with the same frame's `--l2`
- Animations in display:none and on pseudo-elements without content (regresses); em does not read an animated font-size (regresses); border widths not floored (regresses)
- Cost: the update runs again on each re-resolve; allocations up in many-variable and animated pages

## 7. Cascade, attr(), attributes
- `div#t{all:revert-layer}`, `display:revert-layer`; `revert` over a literal presentational hint (regresses in keyframes); hints and UA share one snapshot; important `all` in a `:visited` rule; `#id#id` specificity counted once; `revert-rule`
- `attr()` with `type(*)`/`type(<number>)`, name case, nested in its own fallback, directly in a pseudo-element's `width`
- Taint not tracked for custom properties pseudo-elements inherit; inherited relative lengths resolved again (regresses)
- `overflow: visible hidden` not computed to auto (regresses)
- SVG presentation attributes lose to UA values, are read on non-SVG elements; `overflow`, `letter-spacing`, `word-spacing` not mapped; HTML `bgcolor`/`color` take raw CSS text
- `column-rule`/`columns` with spaced functions dropped

## 8. Duplicates to clean up
- `column-rule` expander and isValidColumnRuleShorthand against lineShorthandComponents; tokenizeShorthand against splitShorthandParts/splitTopLevelFields; longhandGrammars against longhandValueParsers/validateDeclaredLonghand
- Pseudo-element after-change sequence only in the layout builder; BaseDir stamped in two places; dead env branch white_space.go:116
