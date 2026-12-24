package render_test

import (
	"fmt"
	"image"
	"image/color"
	"testing"

	"louis14/pkg/html"
	"louis14/pkg/render"
)

// The out-of-flow children the tests in this file put in an effect box: a
// 250x50 blue absolute row and a 50x250 green fixed column, which overlap in
// the top left 50x50.
const (
	oofAbsolute = `<div style="position:absolute;top:0;left:0;width:250px;height:50px;background:blue"></div>`
	oofFixed    = `<div style="position:fixed;top:0;left:0;width:50px;height:250px;background:rgb(0,128,0)"></div>`
	oofBoth     = oofAbsolute + oofFixed
)

// effectOutputClipPage nests a 200px clip that contains absolute and fixed
// boxes, a 100px clip that contains neither, a 150px red box with effectStyle,
// and children.
func effectOutputClipPage(clipStyle, effectStyle, children string) string {
	return fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0">`+
		`<div style="overflow:hidden;width:200px;height:200px;transform:translateX(0)">`+
		`<div style="overflow:hidden;width:100px;height:100px;%s">`+
		`<div style="width:150px;height:150px;background:red;%s">%s</div>`+
		`</div></div></body></html>`, clipStyle, effectStyle, children)
}

// colorSample is an expected color at a point.
type colorSample struct {
	x, y  int
	want  color.RGBA
	where string
}

func checkSamples(t *testing.T, img *image.RGBA, samples []colorSample) {
	t.Helper()
	for _, s := range samples {
		sampleColorClose(t, img, s.x, s.y, s.want.R, s.want.G, s.want.B, 2, s.where)
	}
}

// absAt, fixedAt and overlapAt sample a point only the absolute box covers, a
// point only the fixed box covers, and one both cover. The 100px clip leaves
// out the first two.
func absAt(c color.RGBA) colorSample {
	return colorSample{150, 25, c, "in the absolute box's row, right of the 100px clip"}
}

func fixedAt(c color.RGBA) colorSample {
	return colorSample{25, 150, c, "in the fixed box's column, below the 100px clip"}
}

func overlapAt(c color.RGBA) colorSample {
	return colorSample{25, 25, c, "in the top left 50x50 of both boxes"}
}

func oofSamples(abs, fixed, overlap color.RGBA) []colorSample {
	return []colorSample{absAt(abs), fixedAt(fixed), overlapAt(overlap)}
}

// groupClipped is what holds whatever the out-of-flow children do: the effect
// box has the color content inside the 100px clip only, and nothing paints
// outside the 200px clip.
func groupClipped(content color.RGBA) []colorSample {
	return []colorSample{
		{75, 75, content, "the effect box inside the 100px clip"},
		{120, 75, white, "the effect box right of the 100px clip"},
		{75, 120, white, "the effect box below the 100px clip"},
		{150, 220, white, "outside every clip"},
		{220, 25, white, "the absolute box outside the 200px clip"},
		{25, 220, white, "the fixed box outside the 200px clip"},
	}
}

var (
	halfRed   = color.RGBA{255, 128, 128, 255}
	halfBlue  = color.RGBA{128, 128, 255, 255}
	halfGreen = color.RGBA{128, 192, 128, 255}
)

// TestEffectOutputClip_OutOfFlowEscapesInnerClip: an effect follows the
// stacking context, a clip the containing block. An absolute or fixed box
// inside an effect box is in its group, but under the clips of its own
// containing block only; the effect then has no output clip, and the clips
// apply to its contents one by one (FragmentPaintPropertyTreeBuilder::
// EffectCanUseCurrentClipAsOutputClip and UpdateOutOfFlowContext,
// core/paint/paint_property_tree_builder.cc:1998-2033, :3974 @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159); the first is at
// :1856-1892 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The rest of the
// group stays under the inner clip. WPT css-color/clip-opacity-out-of-flow.
// out_of_flow_clip_test.go covers a clip on the effect box itself.
func TestEffectOutputClip_OutOfFlowEscapesInnerClip(t *testing.T) {
	quarterBlue, quarterGreen := color.RGBA{191, 191, 255, 255}, color.RGBA{191, 223, 191, 255}
	for _, tc := range []struct {
		name, clip, effect, children string
		content                      color.RGBA // the effect box's color
		samples                      []colorSample
	}{
		{name: "absolute only", effect: "opacity:0.5", children: oofAbsolute, content: halfRed,
			samples: oofSamples(halfBlue, white, halfBlue)},
		{name: "fixed only", effect: "opacity:0.5", children: oofFixed, content: halfRed,
			samples: oofSamples(white, halfGreen, halfGreen)},
		{name: "both", effect: "opacity:0.5", children: oofBoth, content: halfRed,
			samples: oofSamples(halfBlue, halfGreen, halfGreen)},
		{name: "below a plain descendant", effect: "opacity:0.5", children: `<div><div>` + oofBoth + `</div></div>`, content: halfRed,
			samples: oofSamples(halfBlue, halfGreen, halfGreen)},
		{name: "rounded inner clip", clip: "border-radius:50px", effect: "opacity:0.5", children: oofAbsolute, content: halfRed,
			samples: []colorSample{
				absAt(halfBlue),
				{2, 2, halfBlue, "the absolute box at the clip's rounded corner"},
				{97, 97, white, "the effect box at the clip's rounded corner"},
			}},
		// The positioned box contains the absolute child, not the fixed one.
		{name: "relative effect box", effect: "opacity:0.5;position:relative", children: oofBoth, content: halfRed,
			samples: oofSamples(white, halfGreen, halfGreen)},
		// A transform contains both.
		{name: "transformed effect box", effect: "opacity:0.5;transform:translateX(0)", children: oofBoth, content: halfRed,
			samples: oofSamples(white, white, halfGreen)},
		{name: "nested opacity", effect: "opacity:0.5", children: `<div style="opacity:0.5">` + oofBoth + `</div>`, content: halfRed,
			samples: []colorSample{absAt(quarterBlue), fixedAt(quarterGreen)}},
		{name: "clip and opacity inside the group", effect: "opacity:0.5", content: halfRed,
			children: `<div style="overflow:hidden;width:20px;height:20px">` +
				`<div style="opacity:0.5;width:60px;height:60px;background:white">` + oofAbsolute + `</div></div>`,
			samples: []colorSample{absAt(quarterBlue), {10, 55, halfRed, "the inner group outside its 20px clip"}}},
		// The transformed box isolates the blending: lighten over its
		// transparent group is the source color.
		{name: "mix-blend-mode", effect: "mix-blend-mode:lighten", children: oofBoth, content: canvasRed,
			samples: oofSamples(gutterTestBlue, canvasGreen, canvasGreen)},
		{name: "opacity and mix-blend-mode", effect: "opacity:0.5;mix-blend-mode:lighten", children: oofBoth, content: halfRed,
			samples: oofSamples(halfBlue, halfGreen, halfGreen)},
		{name: "isolated for a blended child", effect: "opacity:0.5", content: halfRed,
			children: `<div style="mix-blend-mode:lighten;width:10px;height:10px"></div>` + oofBoth,
			samples:  oofSamples(halfBlue, halfGreen, halfGreen)},
		// A stacking context without an effect: only the clip rule applies.
		{name: "z-index alone", effect: "position:relative;z-index:0", children: oofFixed, content: canvasRed,
			samples: []colorSample{fixedAt(canvasGreen)}},
		// An effect at opacity 1 (NeedsEffectIgnoringClipPathAnd2DScale:
		// a direct compositing reason).
		{name: "will-change: opacity", effect: "will-change:opacity", children: oofBoth, content: canvasRed,
			samples: oofSamples(gutterTestBlue, canvasGreen, canvasGreen)},
		// A filter contains both, so both stay under the inner clip.
		{name: "filter", effect: "filter:opacity(0.5)", children: oofBoth, content: halfRed,
			samples: oofSamples(white, white, halfGreen)},
		// ClipPathClip and MaskClip become the clip of the absolute and fixed
		// contexts too, with the current clip as their parent
		// (paint_property_tree_builder.cc:2969, :2445 @ feb46ee8): the
		// children stay under the inner clip though it does not contain them.
		{name: "clip-path", effect: "clip-path:inset(0)", children: oofBoth, content: canvasRed,
			samples: oofSamples(white, white, canvasGreen)},
		{name: "clip-path and opacity", effect: "opacity:0.5;clip-path:inset(0)", children: oofBoth, content: halfRed,
			samples: oofSamples(white, white, halfGreen)},
		{name: "mask", effect: "mask-image:linear-gradient(black,black)", children: oofBoth, content: canvasRed,
			samples: oofSamples(white, white, canvasGreen)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := render.RenderPage(t, effectOutputClipPage(tc.clip, tc.effect, tc.children), 300, 300)
			checkSamples(t, img, append(groupClipped(tc.content), tc.samples...))
		})
	}
}

// TestEffectOutputClip_EachChildUnderItsOwnContainersClips: the absolute and
// the fixed box of one group have different containing blocks, each with a
// clip of its own.
func TestEffectOutputClip_EachChildUnderItsOwnContainersClips(t *testing.T) {
	const page = `<!DOCTYPE html><html><body style="margin:0">` +
		`<div style="overflow:hidden;width:200px;height:200px;transform:translateX(0)">` +
		`<div style="overflow:hidden;width:160px;height:120px;position:relative">` +
		`<div style="overflow:hidden;width:100px;height:100px">` +
		`<div style="opacity:0.5;width:150px;height:150px;background:red">` + oofBoth + `</div>` +
		`</div></div></div></body></html>`
	checkSamples(t, render.RenderPage(t, page, 300, 300), append(groupClipped(halfRed),
		absAt(halfBlue),
		colorSample{180, 25, white, "the absolute box past its containing block's 160px clip"},
		fixedAt(halfGreen),
	))
}

// TestEffectOutputClip_InlineAndPseudo: the group of an inline box, and a
// fixed pseudo-element, whose stacking context is its originating element.
func TestEffectOutputClip_InlineAndPseudo(t *testing.T) {
	t.Run("inline", func(t *testing.T) {
		img := render.RenderPage(t, effectOutputClipPage("", "", `<span style="opacity:0.5">x`+oofBoth+`</span>`), 300, 300)
		checkSamples(t, img, []colorSample{
			{75, 75, canvasRed, "the block behind the group"},
			absAt(halfBlue),
			fixedAt(halfGreen),
		})
	})
	t.Run("pseudo-element", func(t *testing.T) {
		img := render.RenderPage(t, `<style>.g::before{content:"";position:fixed;top:0;left:0;width:50px;height:250px;background:rgb(0,128,0)}</style>`+
			`<body style="margin:0"><div style="overflow:hidden;width:100px;height:100px">`+
			`<div class=g style="opacity:0.5;width:150px;height:150px;background:red"></div></div>`, 300, 300)
		checkSamples(t, img, []colorSample{
			{75, 75, halfRed, "the effect box"},
			fixedAt(halfGreen),
		})
	})
}

// TestEffectOutputClip_LaterContentStaysClipped: ending the clips for a group
// must not unclip what paints after it.
func TestEffectOutputClip_LaterContentStaysClipped(t *testing.T) {
	const page = `<!DOCTYPE html><html><body style="margin:0">` +
		`<div style="overflow:hidden;width:100px;height:100px;position:relative;z-index:0">` +
		`<div style="opacity:0.5;width:150px;height:50px;background:red">` + oofFixed + `</div>` +
		`<div style="position:relative;z-index:1;width:150px;height:150px;background:blue"></div>` +
		`</div></body></html>`
	checkSamples(t, render.RenderPage(t, page, 300, 300), []colorSample{
		fixedAt(halfGreen),
		{75, 75, gutterTestBlue, "later z-index child inside the clip"},
		{120, 75, white, "later z-index child outside the clip"},
		{75, 120, white, "later z-index child below the clip"},
	})
}

// TestEffectOutputClip_ScrolledClip: a scrolled inner clip moves the group's
// in-flow content, not the boxes whose containing block is outside it.
func TestEffectOutputClip_ScrolledClip(t *testing.T) {
	const page = `<!DOCTYPE html><html><body style="margin:0">` +
		`<div id=s style="overflow:hidden;width:100px;height:100px">` +
		`<div style="opacity:0.5;width:80px;height:300px;background:red">` + oofBoth + `</div>` +
		`<div style="height:300px"></div></div></body></html>`
	checkSamples(t, renderScrolled(t, page, html.ScrollOffset{Y: 220}), []colorSample{
		{70, 70, halfRed, "the scrolled effect box"},
		{70, 90, white, "below the scrolled effect box"},
		absAt(halfBlue),
		fixedAt(halfGreen),
	})
}

// TestEffectOutputClip_In3DContext: the group is a unit of a 3D rendering
// context, whose root contains the absolute child, below a flat clip.
func TestEffectOutputClip_In3DContext(t *testing.T) {
	const page = `<!DOCTYPE html><html><body style="margin:0">` +
		`<div style="transform-style:preserve-3d;width:200px;height:200px">` +
		`<div style="overflow:hidden;width:100px;height:100px">` +
		`<div style="opacity:0.5;width:150px;height:150px;background:red">` + oofAbsolute + `</div>` +
		`</div></div></body></html>`
	checkSamples(t, render.RenderPage(t, page, 300, 300), []colorSample{
		{75, 75, halfRed, "the effect box inside the clip"},
		{120, 75, white, "the effect box outside the clip"},
		absAt(halfBlue),
	})
}

// TestFixedBoxPaintsInAncestorStackingContext: a fixed box is z-ordered in
// its nearest ancestor stacking context, whatever its containing block is
// (PaintLayer::AncestorStackingContext, core/paint/paint_layer.cc:663 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :651 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The effect of that context applies
// to the fixed box because of this.
func TestFixedBoxPaintsInAncestorStackingContext(t *testing.T) {
	const page = `<!DOCTYPE html><html><body style="margin:0">` +
		`<div style="position:relative;z-index:1;width:10px;height:10px">` +
		`<div style="position:fixed;z-index:10;top:0;left:0;width:100px;height:100px;background:red"></div></div>` +
		`<div style="position:absolute;z-index:2;top:50px;left:0;width:100px;height:100px;background:blue"></div>` +
		`</body></html>`
	checkSamples(t, render.RenderPage(t, page, 200, 200), []colorSample{
		{50, 25, canvasRed, "fixed box alone"},
		{50, 75, gutterTestBlue, "z-index 2 over the fixed box of the z-index 1 context"},
	})
}

// TestOutOfFlowBoxKeepsItsZOrderedContent — a z-ordered layer inside an
// out-of-flow box has the stacking context that box is in, so it paints over
// the box and under the same effects (PaintLayer::AncestorStackingContext, as
// above, for both layers).
func TestOutOfFlowBoxKeepsItsZOrderedContent(t *testing.T) {
	const (
		size  = `width:80px;height:80px;`
		green = size + `background:rgb(0,128,0)`
	)
	contexts := []struct {
		name, style string
		want        color.RGBA
	}{
		{"z-index", "position:relative;z-index:1", canvasGreen},
		{"opacity", "opacity:.5", halfGreen},
	}
	children := []struct{ name, html string }{
		{"relative", `<div style="position:relative;` + green + `"></div>`},
		{"relative z-index", `<div style="position:relative;z-index:1;` + green + `"></div>`},
		{"transform", `<div style="transform:translateX(0);` + green + `"></div>`},
		{"below a static box", `<div><div style="position:relative;` + green + `"></div></div>`},
		{"inline", `<span style="position:relative"><span style="display:inline-block;` + green + `"></span></span>`},
		{"in a nested absolute box", `<div style="position:absolute;top:0;left:0;` + size + `background:blue">` +
			`<div style="position:relative;` + green + `"></div></div>`},
	}
	for _, context := range contexts {
		for _, position := range []string{"absolute", "fixed"} {
			for _, child := range children {
				t.Run(context.name+"/"+position+"/"+child.name, func(t *testing.T) {
					page := fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0"><div style="%s">`+
						`<div style="position:%s;left:100px;top:0;%sbackground:red">%s</div></div></body></html>`,
						context.style, position, size, child.html)
					checkSamples(t, render.RenderPage(t, page, 200, 200), []colorSample{
						{140, 40, context.want, "the content of the out-of-flow box"},
					})
				})
			}
		}
	}
}

// TestOutOfFlowBoxInColumnPaintsInItsFragment — an absolute box in the second
// column of a multicol container is z-ordered in the fragment of its stacking
// context that is in that column, as in-flow content is, so it gets that
// fragment's effect: the clip-path of the first one would clip it out, and the
// transform of the first one would move it.
func TestOutOfFlowBoxInColumnPaintsInItsFragment(t *testing.T) {
	for _, tc := range []struct {
		name, style  string
		boxX, childX int
	}{
		{"no effect", "z-index:1", 170, 120},
		{"clip-path", "clip-path:inset(0)", 170, 120},
		{"transform", "transform:scale(.5);transform-origin:0 0", 135, 110},
	} {
		for _, position := range []string{"static", "relative", "absolute"} {
			t.Run(tc.name+"/"+position, func(t *testing.T) {
				page := fmt.Sprintf(`<!DOCTYPE html><html><body style="margin:0">`+
					`<div style="columns:2;column-gap:0;column-fill:auto;width:200px;height:100px">`+
					`<div style="position:relative;%s"><div style="height:100px"></div>`+
					`<div style="position:relative;height:80px">`+
					`<div style="position:%s;width:80px;height:80px;background:blue">`+
					`<div style="position:relative;width:40px;height:80px;background:rgb(0,128,0)"></div>`+
					`</div></div></div></div></body></html>`, tc.style, position)
				checkSamples(t, render.RenderPage(t, page, 300, 200), []colorSample{
					{tc.boxX, 20, gutterTestBlue, "the box in the second column"},
					{tc.childX, 20, canvasGreen, "its child in the second column"},
					{40, 20, white, "the first column"},
				})
			})
		}
	}
}

// TestIsolatedGroupCompositesInItsSpace — an effect box with a blending
// descendant, or an SVG mask, draws its group under the transform, the clip and
// the opacity group around it (see drawBufferWithOpacity).
func TestIsolatedGroupCompositesInItsSpace(t *testing.T) {
	const blend = `<div style="mix-blend-mode:multiply;width:10px;height:10px"></div>`
	const mask = `<svg width="0" height="0" style="position:absolute"><mask id="m" style="mask-type:alpha">` +
		`<rect width="200" height="200"/></mask></svg>`
	group := func(style, content string) string {
		return `<div style="opacity:.5;width:80px;height:80px;background:red;` + style + `">` + content + `</div>`
	}
	type testCase struct {
		name, html string
		samples    []colorSample
	}
	cases := []testCase{
		{"blend/fixed child", `<div style="transform:translate(100px,50px)"><div style="overflow:hidden;width:50px;height:50px">` +
			group("", blend+`<div style="position:fixed;top:0;left:0;width:70px;height:20px;background:blue"></div>`) + `</div></div>`,
			[]colorSample{
				{165, 60, halfBlue, "the fixed box outside the clip"},
				{130, 90, halfRed, "the group's box inside the clip"},
			}},
	}
	for _, effect := range []struct{ name, box string }{
		{"blend", group("", blend)},
		{"mask", group("mask-image:url(#m)", "")},
	} {
		cases = append(cases,
			testCase{effect.name + "/transform", `<div style="transform:translate(100px,50px)">` + effect.box + `</div>`, []colorSample{
				{140, 110, halfRed, "the moved group"},
				{40, 20, white, "the group's place without the transform"},
			}},
			testCase{effect.name + "/rotation", `<div style="transform:rotate(45deg);width:80px;height:80px;margin:50px">` + effect.box + `</div>`, []colorSample{
				{90, 90, halfRed, "the middle of the rotated group"},
				{90, 40, halfRed, "its top corner"},
				{54, 54, white, "outside it, in its box before the rotation"},
			}},
			testCase{effect.name + "/clip", `<div style="overflow:hidden;width:50px;height:50px">` + effect.box + `</div>`, []colorSample{
				{30, 30, halfRed, "inside the clip"},
				{65, 30, white, "right of the clip"},
			}},
			testCase{effect.name + "/opacity", `<div style="opacity:.5">` + effect.box + `</div>`, []colorSample{
				{40, 40, color.RGBA{255, 191, 191, 255}, "the group in a half opaque group"},
			}},
			testCase{effect.name + "/isolated group", `<div style="position:relative;z-index:0;margin:100px 0 0 100px">` + blend + effect.box + `</div>`, []colorSample{
				{140, 150, halfRed, "the group in an isolated group away from the origin"},
			}},
		)
	}
	// Groups and rounded clips inside an isolated group away from the origin,
	// and inside a backdrop filter's group under a clip away from the origin.
	const away = `position:absolute;left:60px;top:46px;width:80px;height:80px;`
	for _, outer := range []struct{ name, open, close string }{
		{"isolated", `<div style="` + away + `z-index:0">` + blend, `</div>`},
		{"backdrop filter in a clip", `<div style="` + away + `overflow:hidden"><div style="opacity:.999;backdrop-filter:brightness(1)">`, `</div></div>`},
	} {
		cases = append(cases,
			testCase{outer.name + "/opacity group inside", outer.open + `<div style="width:50px;height:60px;background:red;opacity:.5"></div>` + outer.close, []colorSample{
				{70, 62, halfRed, "the top left of the opacity group"},
				{100, 100, halfRed, "its bottom right"},
				{120, 112, white, "outside it"},
			}},
			testCase{outer.name + "/rounded clip inside", outer.open + `<div style="overflow:hidden;border-radius:20px;width:50px;height:50px">` +
				`<div style="width:50px;height:50px;background:red"></div></div>` + outer.close, []colorSample{
				{85, 71, canvasRed, "the middle of the rounded clip"},
				{61, 71, canvasRed, "its left edge"},
			}},
		)
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			page := `<!DOCTYPE html><html><body style="margin:0">` + mask + tc.html + `</body></html>`
			checkSamples(t, render.RenderPage(t, page, 200, 200), tc.samples)
		})
	}
}

// TestFirstLineOpacityLeavesLayersAlone — a layer on a line with an opacity on
// ::first-line is not in the group of that opacity, nor is a layer inside it:
// ::first-line makes no layer that could collect them.
func TestFirstLineOpacityLeavesLayersAlone(t *testing.T) {
	for _, style := range []string{"position:relative", "transform:translateX(0)", "position:absolute;top:0;left:0"} {
		t.Run(style, func(t *testing.T) {
			page := firstLinesPage(".5", firstLine("",
				`<span style="position:relative;display:inline-block;width:80px;height:80px;background:red">`+
					`<span style="display:block;`+style+`;width:40px;height:40px;background:blue"></span></span>`))
			checkSamples(t, render.RenderPage(t, page, 200, 200), []colorSample{
				{20, 20, gutterTestBlue, "the z-ordered child"},
				{60, 60, canvasRed, "the inline-block"},
			})
		})
	}
}

// box80 is an 80px square, atomic80 an inline-level one.
func box80(style, content string) string {
	return `<div style="width:80px;height:80px;` + style + `">` + content + `</div>`
}

func atomic80(style string) string {
	return box80("display:inline-block;vertical-align:top;"+style, "")
}

// annotation80 is a ruby with content as its annotation, in a font whose glyphs
// are as large as box80.
func annotation80(style, content string) string {
	return `<ruby>` + atomic80("") + `<rt style="font:80px/80px Ahem;` + style + `">` + content + `</rt></ruby>`
}

// spanWith returns a builder of spans that all have the declaration property.
func spanWith(property string) func(style, content string) string {
	return func(style, content string) string {
		return `<span style="` + property + `;` + style + `">` + content + `</span>`
	}
}

// firstLine is a block with an opacity on ::first-line (see firstLinesPage).
func firstLine(style, content string) string {
	return `<div class="first-line" style="` + style + `">` + content + `</div>`
}

// firstLinesPage is a page with content in its body, where ::first-line of a
// firstLine block has the opacity.
func firstLinesPage(opacity, content string) string {
	return `<!DOCTYPE html><html><style>.first-line::first-line{opacity:` + opacity +
		`}.on-red::first-line{background:red}</style><body style="margin:0">` + content + `</body></html>`
}

// checkBlueOnTop checks that the top left 80px square of the body content is
// blue in its center.
func checkBlueOnTop(t *testing.T, content string) {
	t.Helper()
	checkSamples(t, render.RenderPage(t, firstLinesPage(".999", content), 200, 200), []colorSample{{40, 40, gutterTestBlue, "the blue box, on top"}})
}

// TestZOrderListsPaintInTreeOrder — a layer, also one that moves with its
// out-of-flow box, is filed by its z-index only where z-index applies, and
// layers of equal z-index paint in tree order, sibling flex and grid items in
// the order of the `order` property. A frame's document and a ::first-line
// group are in no z-order list: they paint with the content they are in.
func TestZOrderListsPaintInTreeOrder(t *testing.T) {
	inline := func(contentStyle string) string {
		return spanWith("position:relative")("", atomic80(contentStyle))
	}
	frame := func(color string) string {
		return `<iframe style="display:block;border:0;width:80px;height:80px" ` +
			`srcdoc="<body style='margin:0;background:` + color + `'></body>"></iframe>`
	}
	for _, tc := range []struct {
		name, html string
	}{
		{"z-index on a static box", box80("opacity:.999", box80("position:absolute;background:red",
			box80("opacity:.999;z-index:-1;background:blue", "")))},
		{"equal negative z-index", box80("position:relative", box80("position:absolute;z-index:-1;background:red", "")+
			box80("position:fixed;top:0;left:0;z-index:-1", box80("position:fixed;background:blue", "")))},
		{"equal positive z-index", box80("position:relative", box80("position:absolute;z-index:1;background:red", "")+
			box80("position:fixed;top:0;left:0;z-index:1", box80("position:fixed;top:0;left:0;z-index:2;background:blue", "")))},
		{"flex items", box80("display:flex;position:relative;z-index:0", box80("position:fixed;top:0;left:0;background:red", "")+
			box80("position:relative;flex:none;background:blue", ""))},
		{"reordered flex items", box80("display:flex", box80("position:relative;flex:none;z-index:1;order:2;background:blue", "")+
			box80("position:relative;flex:none;z-index:1;order:1;margin-right:-80px;background:red", ""))},
		{"content of reordered grid items", box80("display:grid", box80("grid-area:1/1;order:2", box80("position:relative;z-index:1;background:blue", ""))+
			box80("grid-area:1/1;order:1", box80("position:relative;z-index:1;background:red", "")))},
		{"nested content of reordered flex items", box80("display:flex", box80("flex:none;order:2", box80("", box80("position:relative;background:red", "")))+
			box80("flex:none;order:1;margin-right:-80px", box80("", box80("position:relative;background:blue", ""))))},
		{"out-of-flow child with an order", box80("display:flex;position:relative", box80("position:absolute;order:1;background:red", "")+
			box80("position:relative;flex:none;background:blue", ""))},
		{"beside a reordered item", box80("position:relative;z-index:0", box80("position:absolute;background:red", "")+
			box80("position:fixed;top:0;left:0", box80("position:fixed;background:blue", ""))+
			box80("display:grid", box80("position:relative;order:1", "")))},
		{"z-index on a grid item", box80("display:grid", box80("grid-area:1/1;opacity:.999;z-index:1;background:blue", "")+
			box80("grid-area:1/1;position:relative;background:red", ""))},
		{"inline layer in a reordered flex item", box80("display:flex", box80("position:relative;flex:none;order:2;background:blue", inline(""))+
			box80("position:relative;flex:none;order:1;margin-right:-80px;background:red", ""))},
		{"inline layers in reordered flex items", box80("display:flex", box80("flex:none;order:2", inline("background:blue"))+
			box80("flex:none;order:1;margin-right:-80px", inline("background:red")))},
		{"content of inline layers in reordered flex items", box80("display:flex", box80("flex:none;order:2", inline("position:relative;background:blue"))+
			box80("flex:none;order:1;margin-right:-80px", inline("position:relative;background:red")))},
		{"frame in a flex item", box80("display:flex", box80("position:relative;flex:none;background:red", frame("blue")))},
		{"frame in a reordered flex item", box80("display:flex", box80("position:relative;flex:none;order:2;background:red", frame("blue"))+
			box80("position:relative;flex:none;order:1;margin-right:-80px;background:red", ""))},
		{"first line of a flex item", box80("display:flex", firstLine("position:relative;flex:none;width:80px;height:80px;background:red",
			atomic80("background:blue")))},
		{"frame after a positioned box", box80("position:relative;background:blue", "") + box80("margin-top:-80px", frame("red"))},
		{"frames in reordered flex items", `<div style="display:flex"><div>` + frame("blue") +
			`</div><div style="order:-1;margin-right:-80px">` + frame("red") + `</div></div>`},
		{"first line after a positioned box", box80("position:relative;background:blue", "") +
			firstLine("margin-top:-80px", atomic80("background:red"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBlueOnTop(t, tc.html)
		})
	}
}

// inlineListItem makes an inline a list item, a LayoutInline still.
const inlineListItem = "display:inline list-item;list-style:none;"

// TestInlineListItemLayerPaintsInTreeOrder — the layer of an inline list item
// is filed at the item's place in the document and holds the item's content.
func TestInlineListItemLayerPaintsInTreeOrder(t *testing.T) {
	strut40, relative := atomic80("height:40px"), spanWith("position:relative")
	for _, property := range []string{"opacity:.999", "isolation:isolate", "filter:brightness(1)", "clip-path:inset(-200px)"} {
		item := spanWith(inlineListItem + property)
		for _, tc := range []struct {
			name, html string
		}{
			{"in a flex item", box80("display:flex", box80("position:relative;flex:none;background:red",
				item("padding:0 80px 80px 0;background:blue", "")))},
			{"in a block", box80("position:relative;background:red", item("padding:0 80px 80px 0;background:blue", ""))},
			{"after a positioned box", box80("position:relative", box80("position:absolute;background:red", "")+
				item("padding:0 80px 80px 0;background:blue", ""))},
			{"before a positioned box", box80("position:relative", item("padding:0 80px 80px 0;background:red", "")+
				box80("position:absolute;top:0;left:0;background:blue", ""))},
			{"in reordered flex items", box80("display:flex", box80("flex:none;order:2", item("padding:0 80px 80px 0;background:blue", ""))+
				box80("flex:none;order:1;margin-right:-80px", item("padding:0 80px 80px 0;background:red", "")))},
			{"under its own content", box80("position:relative", item("background:red", atomic80("background:blue")))},
			{"under a positioned descendant", box80("position:relative", item("padding:0 80px 80px 0;background:red",
				box80("position:absolute;top:0;left:0;background:blue", "")))},
			{"nested", box80("position:relative", item("background:red",
				item("background:red;padding:1px", "")+atomic80("margin-left:-2px;background:blue")))},
			{"on two lines, under a positioned descendant", box80("position:relative", item("padding:40px 0;background:red",
				box80("position:absolute;background:blue", "")+strut40+"<br>"+strut40))},
			{"on two lines, under a relatively positioned child", item("padding:40px 0;background:red",
				relative("", atomic80("height:20px")+"<br>"+atomic80("margin-top:-20px;background:blue")))},
			{"in an inline layer, under a positioned child", relative("",
				item("background:red;padding:0 80px 80px 0", relative("", atomic80("margin-right:-80px;background:blue"))))},
			{"with a transform", item("padding:0 80px 80px 0;background:blue;transform:translateX(100px)", "")},
			{"content of one with a transform", item("background:red;transform:translateX(100px)", atomic80("background:blue"))},
			{"content larger than the item, with a blending child", item("background:red", atomic80("background:blue")+
				atomic80("width:10px;height:10px;mix-blend-mode:multiply"))},
			{"around an inline with a filter around a block", item("background:red", atomic80("height:1px")+
				spanWith("filter:invert(1)")("", box80("background:yellow", "")))},
			{"around a float, after a block", box80("position:relative;margin-bottom:-80px;background:red", "") +
				item("background:red", atomic80("width:1px;height:1px")+"<br>"+box80("float:left;background:blue", ""))},
			{"around a table cell", item("background:red;padding:0 80px 80px 0", atomic80("width:1px")+
				box80("display:table-cell;background:blue", ""))},
		} {
			t.Run(property+"/"+tc.name, func(t *testing.T) {
				checkBlueOnTop(t, tc.html)
			})
		}
	}
}

// TestInlineListItemOnTransparentFirstLineHasNoLayer — the opacity of
// ::first-line is not the inline list item's own: the item gets no layer from
// it, and its later lines stay under the content after them.
func TestInlineListItemOnTransparentFirstLineHasNoLayer(t *testing.T) {
	item := spanWith(inlineListItem)("background:red", atomic80("height:1px")+"<br>"+atomic80("background:red"))
	checkBlueOnTop(t, firstLine("", item)+box80("margin-top:-80px", atomic80("background:blue")))
}

// TestInlineListItemEffectEndsWithTheItemInAColumn — a multicol column that
// starts with a block in an inline list item is not in the item: the filter
// does not apply to the content after the item.
func TestInlineListItemEffectEndsWithTheItemInAColumn(t *testing.T) {
	item := spanWith(inlineListItem + "filter:invert(1)")
	checkBlueOnTop(t, box80("columns:2;column-gap:0;column-fill:auto;width:160px;margin-left:-80px",
		item("", atomic80("")+box80("height:1px", ""))+atomic80("height:79px;background:blue")))
}

// TestInlineOnTransparentFirstLinePaintsUnderItsContent — the opacity of
// ::first-line makes no layer of an inline on the line: the inline's background
// stays under its content and above the background of ::first-line.
func TestInlineOnTransparentFirstLinePaintsUnderItsContent(t *testing.T) {
	for _, display := range []string{"", inlineListItem} {
		inline := spanWith(display)
		for _, tc := range []struct{ name, html string }{
			{"background", firstLine("", inline("background:red", atomic80("background:blue")))},
			{"background, on two lines", firstLine("height:80px",
				inline("background:red", atomic80("background:blue")+"<br>"+atomic80("height:1px")))},
			{"background in a positioned box", box80("position:relative;background:red",
				firstLine("", inline("background:red", atomic80("background:blue"))))},
			{"background over that of ::first-line", `<div class="first-line on-red">` +
				inline("padding:0 80px 80px 0;background:blue", "") + `</div>`},
			{"background and one of ::first-line", `<div class="first-line on-red">` +
				inline("background:red", atomic80("background:blue")) + `</div>`},
			{"background and an opacity of its own", `<div class="first-line on-red">` +
				inline("opacity:1;background:red", atomic80("background:blue")) + `</div>`},
			{"background after a ruby", firstLine("", "x<ruby>"+atomic80("background:red")+"<rt>a</rt></ruby>"+
				inline("margin-left:-80px;padding:0 80px 80px 0;background:blue", ""))},
			{"background before the text of a float", firstLine("float:left;font:80px/80px Ahem;color:blue",
				inline("margin-right:-80px;padding-right:80px;background:red", "")+"x")},
		} {
			t.Run(display+"/"+tc.name, func(t *testing.T) {
				checkBlueOnTop(t, tc.html)
			})
		}
	}
}

// TestInlineLayerOnTransparentFirstLineKeepsItsContent — the content of an
// inline with a layer paints in that layer, on a line with a ::first-line
// opacity too: over the backgrounds in the layer, at its place in the z-order,
// and with its effects.
func TestInlineLayerOnTransparentFirstLineKeepsItsContent(t *testing.T) {
	blue, inline := atomic80("background:blue"), spanWith("background:red")
	for _, property := range []string{"position:relative", "position:relative;z-index:0", "isolation:isolate", "filter:brightness(1)"} {
		layer := spanWith(property)
		for _, tc := range []struct{ name, html string }{
			{"over its background", firstLine("", layer("background:red", blue))},
			{"over the background of an inline in it", firstLine("", layer("", inline("", blue)))},
			{"over the background of an inline list item in it", firstLine("", layer("", inline(inlineListItem, blue)))},
			{"after a positioned box", box80("position:relative;background:red", "") + firstLine("margin-top:-80px", layer("", blue))},
			{"background after a positioned box", box80("position:relative;background:red", "") +
				firstLine("margin-top:-80px", layer("padding:0 80px 80px 0;background:blue", ""))},
			{"over the content before it", firstLine("", atomic80("background:red")+layer("", atomic80("margin-left:-80px;background:blue")))},
			{"under a positioned box", firstLine("", layer("background:red", atomic80("background:red"))) +
				box80("position:relative;margin-top:-80px;background:blue", "")},
		} {
			t.Run(property+"/"+tc.name, func(t *testing.T) {
				checkBlueOnTop(t, tc.html)
			})
		}
	}
	inverted := spanWith("filter:invert(1)")
	for _, tc := range []struct{ name, html string }{
		{"atomic inline", firstLine("", inverted("", atomic80("background:yellow")))},
		{"in an inline list item", firstLine("", spanWith(inlineListItem+"filter:invert(1)")("", atomic80("background:yellow")))},
		{"in an inline in it", firstLine("", inverted("", spanWith("position:relative")("", atomic80("background:yellow"))))},
		{"positioned box", box80("position:relative", firstLine("",
			inverted("", "x"+box80("position:absolute;top:0;left:0;background:yellow", ""))))},
	} {
		t.Run("filter:invert(1)/"+tc.name, func(t *testing.T) {
			checkBlueOnTop(t, tc.html)
		})
	}
}

// TestInlineOpacityOnTransparentFirstLineAppliesAlone — the opacity of
// ::first-line does not apply inside an inline with an opacity: not to the text
// of an inline list item with one, nor to a ruby annotation, which paints
// outside the inlines around its ruby.
func TestInlineOpacityOnTransparentFirstLineAppliesAlone(t *testing.T) {
	const text = "font:80px/80px Ahem;color:blue"
	for _, tc := range []struct {
		name, html string
		want       color.RGBA
	}{
		{"inline", spanWith("opacity:.5")(text, "x"), halfBlue},
		// The border gives the item a box fragment, which its layer needs.
		{"inline list item", spanWith(inlineListItem+"opacity:.5")(text+";border-right:1px solid", "x"), halfBlue},
		// The last x of these two puts something in the group of ::first-line.
		{"ruby annotation", spanWith("opacity:.5")("", annotation80("color:blue", "x")) + "x", gutterTestBlue},
		{"::first-letter", `<style>.first-line::first-letter{` + text + `;opacity:.5}</style>xx`, halfBlue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := firstLinesPage(".5", firstLine("", tc.html))
			checkSamples(t, render.RenderPage(t, page, 200, 200), []colorSample{{40, 40, tc.want, "the text"}})
		})
	}
}

// TestFirstLineOpacityBringsNoOtherEffect — the effects that do not apply to
// ::first-line do not apply with an opacity on it either.
func TestFirstLineOpacityBringsNoOtherEffect(t *testing.T) {
	checkBlueOnTop(t, `<style>.first-line::first-line{mix-blend-mode:difference}</style>`+
		box80("background:red", firstLine("font:80px/80px Ahem;color:blue", "x")))
}

// TestAtomicInlineOnTransparentFirstLineKeepsItsOpacity — an atomic inline with
// an opacity has that one alone on a line with an opacity on ::first-line.
func TestAtomicInlineOnTransparentFirstLineKeepsItsOpacity(t *testing.T) {
	atomic := atomic80("background:blue;opacity:.5")
	for _, tc := range []struct{ name, html string }{
		{"in the line", atomic},
		{"in a ruby base", `<ruby>` + atomic + `<rt style="font-size:0">x</rt></ruby>`},
		{"in a ruby annotation", annotation80("", atomic)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The x puts something in the group of ::first-line.
			page := firstLinesPage(".5", firstLine("", tc.html+"x"))
			checkSamples(t, render.RenderPage(t, page, 200, 200), []colorSample{{40, 40, halfBlue, "the atomic inline"}})
		})
	}
}

// TestAtomicInlineOnTransparentFirstLineKeepsItsPaintOrder — an atomic inline
// with a layer on a line with an opacity on ::first-line paints over the later
// content without one, on the line and after it.
func TestAtomicInlineOnTransparentFirstLineKeepsItsPaintOrder(t *testing.T) {
	red := func(style string) string { return atomic80("background:red;" + style) }
	for _, style := range []string{"position:relative", "opacity:.999", "transform:translateX(0)"} {
		blue := atomic80("background:blue;" + style)
		for _, tc := range []struct{ name, html string }{
			{"on the line", firstLine("", blue+red("margin-left:-80px"))},
			{"on the next line", firstLine("width:80px", blue+red("margin-top:-80px"))},
			{"in the next block", firstLine("", blue) + box80("margin-top:-80px", red(""))},
		} {
			t.Run(style+"/"+tc.name, func(t *testing.T) {
				checkBlueOnTop(t, tc.html)
			})
		}
	}
}

// TestRubyAnnotationInInlineListItem — a ruby annotation is not in the layers of
// the inlines around it, an inline list item included, but its own layer is.
func TestRubyAnnotationInInlineListItem(t *testing.T) {
	// The border gives the item a box fragment, which its layer needs.
	item := spanWith(inlineListItem + "border-right:1px solid")
	for _, tc := range []struct {
		name, item, annotation string
		want                   color.RGBA
	}{
		{"text", "opacity:.5", annotation80("color:blue", "x"), gutterTestBlue},
		{"background", "opacity:.5", annotation80("background:blue;color:transparent", "x"), gutterTestBlue},
		{"filter", "filter:invert(1)", annotation80("color:blue", "x"), gutterTestBlue},
		{"inline-block", "opacity:.5", annotation80("", atomic80("background:blue")), gutterTestBlue},
		{"layer of its own", "opacity:.5", annotation80("color:blue;position:relative", "x"), halfBlue},
		{"inline-block with a layer", "opacity:.5", annotation80("", atomic80("background:blue;position:relative")), halfBlue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := firstLinesPage("1", item(tc.item, tc.annotation))
			checkSamples(t, render.RenderPage(t, page, 200, 200), []colorSample{{40, 40, tc.want, "the annotation"}})
		})
	}
}

// TestOutlineOfPositionedInlineWithWillChange — the outline of an inline paints
// over the inline's content, also where the inline has a layer and a property
// that would make a stacking context of a box.
func TestOutlineOfPositionedInlineWithWillChange(t *testing.T) {
	inline := spanWith("position:relative;will-change:transform")
	checkBlueOnTop(t, inline("outline:60px solid blue;outline-offset:-60px", atomic80("background:red")))
}

// TestMaskedInlineListItemShowsItsBlocks — the mask of an inline list item
// covers the blocks in it, not only its lines.
func TestMaskedInlineListItemShowsItsBlocks(t *testing.T) {
	item := spanWith(inlineListItem + "mask-image:linear-gradient(black,black)")
	block := atomic80("height:1px") + box80("margin-top:-1px;background:blue", "")
	for _, tc := range []struct{ name, content string }{
		{"in the item", block},
		{"in an inline in the item", spanWith("filter:brightness(1)")("", block)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBlueOnTop(t, box80("background:red", item("background:red", tc.content)))
		})
	}
}

// TestEmptyBlockDoesNotWidenInlineListItem — an empty block in an inline list
// item paints nothing, so the item's mask and backdrop filter reach no further
// than its padding.
func TestEmptyBlockDoesNotWidenInlineListItem(t *testing.T) {
	item := spanWith(inlineListItem + "padding:80px 1px")
	for _, tc := range []struct{ name, item, content string }{
		{"mask", "background:blue;mask-image:linear-gradient(black,black)", box80("position:absolute;background:red", "")},
		{"backdrop-filter", "backdrop-filter:invert(1)", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBlueOnTop(t, box80("background:blue", item(tc.item, tc.content+"<div></div>")))
		})
	}
}

// TestEmptyBlockCountsInInlineListItemLines — the empty block paints nothing,
// but its width counts in LayoutInline::PhysicalLinesBoundingBox
// (core/layout/layout_inline.cc:718-733 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :658-673 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). That rect sizes a userSpaceOnUse
// filter region and the rounded corners of a backdrop filter, and bounds the
// backdrop filter where the item's content paints.
func TestEmptyBlockCountsInInlineListItemLines(t *testing.T) {
	t.Run("filter region", func(t *testing.T) {
		checkBlueOnTop(t, `<svg width="0" height="0" style="position:absolute"><filter id="f" filterUnits="userSpaceOnUse" x="0" y="0" width="100%" height="100%"><feFlood flood-color="blue"/></filter></svg>`+
			box80("background:red", spanWith(inlineListItem+"filter:url(#f)")("padding:80px 1px", "<div></div>")))
	})
	t.Run("backdrop filter under positioned content", func(t *testing.T) {
		checkBlueOnTop(t, box80("position:relative;background:yellow", spanWith(inlineListItem+"backdrop-filter:invert(1)")("padding:80px 1px",
			`<div></div><div style="position:absolute;top:79px;left:79px;width:1px;height:1px;background:red"></div>`)))
	})
	t.Run("rounded backdrop filter", func(t *testing.T) {
		// The corners are 40px wide, so (38, 70) is near the middle of the
		// 80px wide ellipse. On the 40px of padding alone they would be 20px.
		item := spanWith(inlineListItem+"backdrop-filter:invert(1);border-radius:50%")("padding:80px 0 80px 40px", "<div></div>")
		img := render.RenderPage(t, firstLinesPage(".999", box80("height:160px;background:yellow", item)), 200, 200)
		checkSamples(t, img, []colorSample{{38, 70, gutterTestBlue, "the backdrop in the ellipse, inverted"}})
	})
}

// TestInlineInkOverflowIsAtItsLines — an inline's outline and shadow reach out
// from its line boxes (LayoutInline::LinesVisualOverflowBoundingBox,
// core/layout/layout_inline.cc:735-752 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :675-692 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), not from the origin of the page.
// The empty block makes the backdrop filter keep to that overflow, so the
// backdrop is inverted from the item's first box to its last and nowhere else.
func TestInlineInkOverflowIsAtItsLines(t *testing.T) {
	const rtl = "direction:rtl;"
	for _, tc := range []struct {
		name, container, item, text string
	}{
		{"outline", "background:blue", "outline:1px solid;padding:80px 0 80px 80px", ""},
		// From the right: an 80px box, then the item's 20px.
		{"box-shadow, right to left", rtl + "background:blue", "box-shadow:0 0 0 1px;padding:80px 20px 80px 0", ""},
		// The item's first box has no width, and is 80px from the text after
		// the block.
		{"outline of a box without a width", "background:yellow", "outline:1px solid;padding:40px 0", "x"},
		{"outline of a box without a width, right to left", rtl + "background:blue", "outline:1px solid;padding:40px 0", "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := spanWith(inlineListItem+"backdrop-filter:invert(1)")(tc.item, "<div></div>"+tc.text)
			checkBlueOnTop(t, box80("width:160px;height:160px;font:20px/20px Ahem;"+tc.container, atomic80("height:20px")+item))
		})
	}
}

// TestInlineMaskCoversBlockBetweenEmptyFragments — Blink paints an inline's mask
// for its box fragment around a block in it too. Layout does not make that one
// here, so the box that the empty fragments before and after the block span is
// what the mask is painted over.
func TestInlineMaskCoversBlockBetweenEmptyFragments(t *testing.T) {
	masked := spanWith("mask-image:linear-gradient(black,black)")("", `<div style="height:70px;background:blue"></div><br>`)
	checkBlueOnTop(t, box80("background:red;font:10px/10px Ahem", `<div style="display:inline-block;width:60px"></div>`+masked))
}

// TestReplacedInlineListItemIsTransformed — a replaced element or form control
// is a box whatever its display, so a transform applies to it.
func TestReplacedInlineListItemIsTransformed(t *testing.T) {
	for _, element := range []string{"canvas", "iframe", "button"} {
		t.Run(element, func(t *testing.T) {
			checkBlueOnTop(t, box80("", "<"+element+` style="`+inlineListItem+`border:0;margin-left:80px;transform:translateX(-80px);width:80px;height:80px;background:blue"></`+element+">"))
		})
	}
}

// TestInlineWithoutLayerPaintsAsContent — a property that makes a stacking
// context but gives a non-atomic inline no paint layer
// (LayoutInline::LayerTypeRequired, core/layout/layout_inline.cc:847-854 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :760-767 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) changes nothing in its painting:
// its boxes are content of the layer they are in, and the layers inside it
// belong to the stacking context around it.
func TestInlineWithoutLayerPaintsAsContent(t *testing.T) {
	for _, property := range []string{
		"backface-visibility:hidden", "transform-style:preserve-3d", "contain:paint", "contain:layout", "will-change:transform",
		inlineListItem + "backface-visibility:hidden", inlineListItem + "contain:paint", inlineListItem + "will-change:transform",
		inlineListItem + "transform-style:preserve-3d",
	} {
		inline := spanWith(property)
		for _, tc := range []struct {
			name, html string
		}{
			{"in a flex item", box80("display:flex", box80("position:relative;flex:none;background:red",
				inline("padding:0 80px 80px 0;background:blue", "")))},
			{"in a block", box80("position:relative;background:red", inline("padding:0 80px 80px 0;background:blue", ""))},
			{"after a positioned box", box80("position:relative;background:blue", "") +
				box80("margin-top:-80px", inline("", atomic80("background:red")))},
			{"fixed content", box80("position:relative;background:red",
				inline("padding:1px;background:blue", box80("position:fixed;top:0;left:0;z-index:1;background:blue", ""))+
					box80("position:absolute;top:0;left:0;background:red", ""))},
			{"content behind the stacking context", box80("position:relative;z-index:0",
				inline("padding:1px;background:blue", box80("position:absolute;top:0;left:0;z-index:-1;background:red", ""))+
					box80("background:blue", ""))},
			{"outline over later content", box80("position:relative",
				inline("outline:80px solid blue", atomic80("width:1px"))+atomic80("width:79px;background:red"))},
		} {
			t.Run(property+"/"+tc.name, func(t *testing.T) {
				checkBlueOnTop(t, tc.html)
			})
		}
		t.Run(property+"/once in a 3D rendering context", func(t *testing.T) {
			page := `<!DOCTYPE html><html><body style="margin:0">` + box80("transform-style:preserve-3d",
				inline("padding:0 80px 80px 0;background:rgba(0,0,255,.5)", "")) + `</body></html>`
			checkSamples(t, render.RenderPage(t, page, 200, 200), []colorSample{{40, 40, halfBlue, "the half-transparent inline"}})
		})
	}
}

// TestEffectOutputClip_FrameKeepsItsClip — a fixed box in an effect of a
// frame's document leaves the clips inside the document, but not the view's
// clip, which keeps it off the scrollbar gutters, the frame's content box or a
// clip around the frame: the fixed context starts from the view's
// (FragmentPaintPropertyTreeBuilder::UpdateOutOfFlowContext, core/paint/
// paint_property_tree_builder.cc:3981-3984 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :3624-3627 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestEffectOutputClip_FrameKeepsItsClip(t *testing.T) {
	const page = `<!DOCTYPE html><html><body style="margin:0">` +
		`<div style="overflow:hidden;width:150px;height:300px;position:relative;z-index:0">` +
		`<iframe style="display:block;border:0;width:200px;height:100px" srcdoc="` +
		`<html style='scrollbar-gutter:stable both-edges'>` +
		`<body style='margin:0'><div style='overflow:hidden;width:50px;height:50px'>` +
		`<div style='opacity:.5'><div style='position:fixed;top:0;left:-50px;width:400px;height:400px;background:red'>` +
		`</div></div></div>"></iframe></div></body></html>`
	checkSamples(t, render.RenderPage(t, page, 300, 300), []colorSample{
		{40, 25, halfRed, "inside every clip"},
		{120, 75, halfRed, "outside the document's clip"},
		{5, 25, white, "in the view's left gutter"},
		{175, 75, white, "outside the clip around the frame"},
		{120, 150, white, "outside the frame"},
	})
}
