# LOU-1488 follow-ups (found while writing the DOMMatrix / CanvasPattern tests)

Chrome 159 = Chromium feb46ee808abee961e9321277b70b55697d3f8ad, arm64 Linux, measured
with /home/ubuntu/lane-scratch/plan-2026-12-22/chrome159.sh.

`chrome159-original/` holds the scenario scripts and Chrome's logs as first
measured, before the inputs below were replaced. They are ready RED tests for
the tickets: copy a pair over pkg/js/testdata/chrome159/ and run
`go test ./pkg/js/ -run 'TestDOMMatrixMethods|TestDOMMatrixFromString'`.

## 1. Go's math.Sin/Cos/Tan are not glibc's (pkg/geometry/sin_cos_degrees.go, Skew)
Go's pure-Go trig on arm64 is 1 ulp off glibc for some angles:
cos(10deg) Go 0.9848077530122081, glibc/Chrome 0.984807753012208;
cos(5deg) Go ...7454, glibc ...7455; tan(45deg) Go 0.9999999999999998, glibc/Chrome 0.9999999999999999.
Seen in: rotate(10,20), rotate(10,20,30), the `sticky` row (rotateSelf(0,10)), skewX(45), skewY(45),
"skewX(45deg)", "skewY(45deg)". Replaced by 20/30/15 degree inputs, where the two agree.

## 2. Go fuses multiply-add on arm64; Chromium builds with -ffp-contract=off
build/config/compiler/BUILD.gn:676 @ feb46ee8. Go on arm64 turns x*y+z into one fused
operation (the spec allows it; an explicit float64(x*y) prevents it), so
Matrix44.SetConcat, RotateUnitSinCos and the double4 column products round differently:
rotateAxisAngle(1,1,1,45) on the identity: Go -0.3106172175260456, Chrome -0.31061721752604554;
rotateAxisAngle(1,1,0,90) on DOMMatrix([1.5,2,3,5,5.25,6]): m11 Go 2.2499999999999996, Chrome 2.249999999999999;
rotateAxisAngle(0,3,4,90) on the same: m21 Go -0.11999999999999977, Chrome -0.11999999999999988.
Package-wide in pkg/geometry (and any float code elsewhere); amd64 does not fuse.
The scenario keeps those two rows on the bases where the products are exact.

## 3. gfx::Transform's AxisTransform2d state (pkg/geometry/transform.go, documented there)
gfx keeps scale+translation in floats until a full matrix is needed; louis14 keeps only the identity case.
On `new DOMMatrix()` (not a full matrix): translate(NaN) Chrome 1,0,0,1,NaN,0, louis14 1,0,0,1,NaN,NaN;
translate(1e40,0) Chrome e=Infinity f=0, louis14 f=NaN; scale(2,undefined,1,10,20) Chrome 2,0,0,NaN,-10,NaN,
louis14 2,0,NaN,NaN,NaN,NaN; scale(NaN) Chrome NaN,0,0,NaN,0,0, louis14 NaN,NaN,NaN,NaN,0,0;
"scale(0.1) translate(30px, 40px)" Chrome e,f = 3,4, louis14 3.0000000447034836,4.000000059604645.
The scenario runs those rows on the full-matrix bases only, and uses scale(0.5) in the string.

## 4. pkg/css rejects a unitless zero angle in a transform function
`rotate(0)` (parseAngle, pkg/css/style.go -> parseAngleValue, gradient.go) fails to parse; Chrome accepts it
(new DOMMatrix("rotate(0)") is the identity, and so is `transform: rotate(0)`). Removed from the string scenario.

## 5. Canvas coverage and blending are not Skia's
fillRect (colour, gradient, pattern) blends unpremultiplied NRGBA by exact area coverage; Chrome blends
premultiplied pixels by 8-bit coverage. Measured on master with plain colours
(/home/ubuntu/lane-scratch/lou1488/probe/colour): fillRect(0.5,1.25,9.25,7.5) rgb(100,120,0): 26 of 120 pixels
differ (alpha 191 vs 192; 100 vs 98 at alpha 96); a translucent colour over another: 60 pixels differ by 1.
Max 1 in premultiplied space in each. TestCanvasPatternPixels holds its 26 partly covered / blended cases to
that; the 54 whole-coverage cases and the 40 wide cases in pkg/graphics are exact.

Random comparison at 123a94c2 (200 scenes, /home/ubuntu/lane-scratch/lou1488/random/): of 947 partly covered
pixels that differ, 4 differ by 2 in premultiplied space (scenes 12, 44, 114), the rest by 1. Plain colours on
the same rects (random/solid/) differ in the same pixels by 1, with the same alpha (236 vs 237 in scene 12's
top row, covered 0.991: Skia's coverage is coarser than the exact area). The second unit shows only with a
pattern: Chrome's sample there, read at whole coverage, is (18,183,66,238), and at that coverage Chrome keeps
premultiplied green 171 where the plain colour of the same value gives 170. Not traced in Skia's source; my
reading is that the raster pipeline scales its unrounded float sample by coverage, while louis14 rounds the
sample to bytes, unpremultiplies and scales that. A port of Skia's rect coverage and blitters would settle it.

## 6. drawImage
No InvalidStateError for a broken image or a canvas of size 0 (createPattern has both now, through
sourceImageStatus); canvasImageSource already tells them apart.

## 7. DOMMatrixReadOnly.transformPoint
Left out: there is no DOMPoint.

## 8. pkg/css transform builder reads raw text, not tokens (found in review round 1 of PR 792)
`transformNumber` (pkg/css/transform_builder.go:66) uses strconv.ParseFloat and the function splitter scans
raw text. Measured in Chrome 159, and not fixable from pkg/js:
- accepted by Chrome, refused by louis14: `matrix(calc(2), 0, 0, 1, 0, 0)`, `scale(calc(1 + 1))` (calc() for a
  plain number); `rotate(0)` and the other unitless zero angles (item 4).
- clamped by Chrome: `scale(1e400)` is 3.4028234663852886e+38, `translate(1e400px)` is 33554428.
- comments, nan/inf words, `1.`, `1_0`, hex floats and unknown units are handled in
  pkg/js/dom_matrix_read_only.go for DOMMatrix only; the `transform` property itself still takes them.
Chrome 159's renderer crashes on `new DOMMatrix("perspective(none)")` (transform_builder.cc:110 @ feb46ee8).

## Added in round 2 (2026-12-26)
- Canvas number arguments (`finiteDouble` in canvas_gradient.go, `fillRect` and `drawImage` in canvas_rendering_context_2d.go) still call `v.ToFloat()`: a Symbol or BigInt throws without the "Failed to execute ..." prefix. `toUnrestrictedDouble` (wrapper_type_info.go) is the shared step to use. Read from the code, not run. Needs its own RED test.
- pkg/css has no typed arithmetic (CSSMathType): `scale(calc(1px / 1px))` is a SyntaxError, Chrome 159 has the identity. Pinned as a known difference by TestDOMMatrixFromString_TypedArithmetic (taken out of the recorded scenario).

## Added in round 3 (2026-12-26)
- Blink's fast path for simple transform lists (translate*, rotate, rotateZ, matrix3d, scale3d) ignores digits after the seventh decimal (css_parser_fast_paths.cc:444 @ feb46ee808abee961e9321277b70b55697d3f8ad, kMaxDecimals). Chrome 159: rotate(<Math.PI>rad) b = 5.35897932419e-8 (louis14 0), rotate(0.00000009rad) isIdentity true, translateX(1.99999999999px) 1.99999988. Belongs in pkg/css's port of the fast path; style sheets are affected too.
- JPEG tiles differ from Chrome by up to 16 per channel, the same as drawImage of that JPEG (found by the round-3 reviewer): the JPEG decoder, not the pattern.
- pkg/js/dom.go:2312 tests ClassName() == "Array" inline; isArray (wrapper_type_info.go) is that helper now.
