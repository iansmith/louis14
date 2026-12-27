package render

import (
	"bytes"
	"image"
	"image/color"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"mazarin/textshape"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/text"
)

// recordedGlyphs is one DrawGlyphs call.
type recordedGlyphs struct {
	fontID    int32
	glyphs    []uint32
	positions []textshape.Point
}

// recordingDrawContext is a host's draw context that keeps the text calls
// and the matrices the renderer gives it, and passes them on. origins has
// where each of strings is drawn, stringColors in what color.
type recordingDrawContext struct {
	textshape.DrawContext
	glyphRuns []recordedGlyphs
	strings   []string
	origins   []textshape.Point
	matrices  [][6]float64
	// color is the current color, and pushed the colors Pop goes back to.
	color        color.RGBA
	pushed       []color.RGBA
	placed       []placedGlyph // every glyph drawn
	stringColors []color.RGBA
}

// placedGlyph is a glyph with the color it is drawn in and the point of the
// page its origin is at.
type placedGlyph struct {
	fontID int32
	glyph  uint32
	at     textshape.Point
	color  color.RGBA
}

func (dc *recordingDrawContext) SetColor(c color.Color) {
	dc.color = color.RGBAModel.Convert(c).(color.RGBA)
	dc.DrawContext.SetColor(c)
}

func (dc *recordingDrawContext) Push() {
	dc.pushed = append(dc.pushed, dc.color)
	dc.DrawContext.Push()
}

func (dc *recordingDrawContext) Pop() {
	if last := len(dc.pushed) - 1; last >= 0 {
		dc.color, dc.pushed = dc.pushed[last], dc.pushed[:last]
	}
	dc.DrawContext.Pop()
}

func (dc *recordingDrawContext) DrawGlyphs(fontID int32, glyphs []uint32, positions []textshape.Point) {
	dc.glyphRuns = append(dc.glyphRuns, recordedGlyphs{fontID, slices.Clone(glyphs), slices.Clone(positions)})
	for i, p := range positions {
		x, y := dc.DrawContext.TransformPoint(p.X, p.Y)
		dc.placed = append(dc.placed, placedGlyph{fontID, glyphs[i], textshape.Point{X: x, Y: y}, dc.color})
	}
	dc.DrawContext.DrawGlyphs(fontID, glyphs, positions)
}

func (dc *recordingDrawContext) recordText(s string, x, y float64) {
	dc.strings = append(dc.strings, s)
	dc.origins = append(dc.origins, textshape.Point{X: x, Y: y})
	dc.stringColors = append(dc.stringColors, dc.color)
}

func (dc *recordingDrawContext) DrawText(s string, fontID int32, x, y float64) {
	dc.recordText(s, x, y)
	dc.DrawContext.DrawText(s, fontID, x, y)
}

func (dc *recordingDrawContext) DrawTextWithFeatures(s string, fontID int32, x, y float64, features []textshape.FontFeature) {
	dc.recordText(s, x, y)
	dc.DrawContext.DrawTextWithFeatures(s, fontID, x, y, features)
}

func (dc *recordingDrawContext) MultiplyMatrix(xx, yx, xy, yy, x0, y0 float64) {
	dc.matrices = append(dc.matrices, [6]float64{xx, yx, xy, yy, x0, y0})
	dc.DrawContext.MultiplyMatrix(xx, yx, xy, yy, x0, y0)
}

// recordingRenderer is a renderer that paints on a recordingDrawContext,
// and the context's image.
func recordingRenderer(t *testing.T) (*Renderer, *recordingDrawContext, *image.RGBA) {
	t.Helper()
	target := image.NewRGBA(image.Rect(0, 0, 240, 120))
	rec := &recordingDrawContext{DrawContext: textshape.NewDrawContextForImage(target, newProvider())}
	r := NewRendererForDrawContext(rec)
	t.Cleanup(r.closeTempFonts)
	return r, rec, target
}

// shapedTextLayer is the paint layer of a text fragment s with the style
// props, and the shape result layout gives the fragment (textShapeResult in
// pkg/layout): s shaped with the style's Font and features.
func shapedTextLayer(r *Renderer, props map[string]string, s string) *PaintLayer {
	layer := layerWithStyle(props)
	box := layer.Box
	box.Text, box.X, box.Y, box.Width, box.Height = s, 8, 8, 200, 40
	box.TextShapeResult = r.fontOfLayer(layer).Shape(s, nil, layer.FontSize, layer.FontFeatures)
	applyLayerSpacing(layer)
	return layer
}

// applyLayerSpacing gives the shape result of layer's fragment the spacing of
// its style, as layout does.
func applyLayerSpacing(layer *PaintLayer) {
	if spacing := text.NewShapeResultSpacing(layer.Box.Text, false); spacing.SetSpacing(layer.LetterSpacing, layer.WordSpacing) {
		layer.Box.TextShapeResult.ApplySpacing(spacing, 0)
	}
}

// useCJKFace gives r's fonts the @font-face rule, with Noto Sans CJK as the
// rule's source.
func useCJKFace(r *Renderer, rule css.FontFaceRule) {
	useFace(r, rule, "NotoSansCJKsc-Regular.otf")
}

// useFace gives r's fonts the @font-face rule, with the font of file as the
// rule's source.
func useFace(r *Renderer, rule css.FontFaceRule, file string) {
	useFaces(r, faceOf(rule, file))
}

// useFaces gives r's fonts the @font-face rules.
func useFaces(r *Renderer, rules ...css.FontFaceRule) {
	useFacesFrom(r, repoFontFetcher, rules...)
}

// useFacesFrom is useFaces with the fonts that fetch reads.
func useFacesFrom(r *Renderer, fetch text.FontFetcher, rules ...css.FontFaceRule) {
	r.SetFonts(text.DefaultFontConfig().WithUserFontFaces(rules, fetch))
}

// faceOf returns rule for the regular face, with the font of file as its source.
func faceOf(rule css.FontFaceRule, file string) css.FontFaceRule {
	rule.Src = []css.FontFaceSrcValue{{URL: css.CSSURIValue{Data: css.URLData{Relative: file, Absolute: file}}}}
	rule.Weight, rule.Style = "normal", "normal"
	return rule
}

// serif20 is a style whose Latin text is in Liberation Serif and whose Han
// text falls back to Noto Sans CJK.
var serif20 = map[string]string{"font-family": "serif", "font-size": "20px"}

// twoFonts is a text serif20 sets in two fonts.
const twoFonts = "ab人人"

// wantGlyphRuns is what drawing all of a horizontal result at (x, y) gives
// DrawGlyphs: a call for each run from left to right, in the run's font at
// its size, each glyph at the sum of the advances before it plus its
// own offset.
func wantGlyphRuns(r *Renderer, layer *PaintLayer, x, y float64) []recordedGlyphs {
	var want []recordedGlyphs
	runs := slices.Clone(layer.Box.TextShapeResult.Runs)
	if layer.Box.TextShapeResult.Direction() == geometry.DirectionRTL {
		slices.Reverse(runs)
	}
	for _, run := range runs {
		call := recordedGlyphs{fontID: r.openFont(run.FontPath, run.FontSize)}
		for _, g := range run.Glyphs {
			call.glyphs = append(call.glyphs, g.Glyph)
			call.positions = append(call.positions, textshape.Point{X: x + g.OffsetX, Y: y + g.OffsetY})
			x += g.Advance
		}
		want = append(want, call)
	}
	return want
}

// drawWholeResult draws all of layer's shape result at (x, y).
func drawWholeResult(r *Renderer, layer *PaintLayer, x, y float64) {
	view := layer.Box.TextShapeResult.View()
	r.drawShapeResult(r.dc, view, view.StartIndex(), view.EndIndex(), x, y, textshape.Point{}, layer)
}

// The bloberizer makes a run of each font's glyphs, the second starting
// where the first ends (ShapeResultBloberizer::Add starting a run when the
// font data changes, shape_result_bloberizer.h:135-165 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestFillGlyphs_OneRunPerFont(t *testing.T) {
	r, _, _ := recordingRenderer(t)
	result := shapedTextLayer(r, serif20, twoFonts).Box.TextShapeResult
	if len(result.Runs) != 2 || result.Runs[0].FontPath == result.Runs[1].FontPath {
		t.Fatalf("%q is shaped in %d runs, want two fonts", twoFonts, len(result.Runs))
	}
	first, second := result.Runs[0], result.Runs[1]
	want := []blobRun{
		{font: text.UsedFont{FontPath: first.FontPath, FontSize: 20}, glyphs: []uint32{first.Glyphs[0].Glyph, first.Glyphs[1].Glyph},
			positions: []textshape.Point{{X: 0}, {X: first.Glyphs[0].Advance}}, isHorizontal: true},
		{font: text.UsedFont{FontPath: second.FontPath, FontSize: 20}, glyphs: []uint32{second.Glyphs[0].Glyph, second.Glyphs[1].Glyph},
			positions: []textshape.Point{{X: first.Width}, {X: first.Width + second.Glyphs[0].Advance}}, isHorizontal: true},
	}
	b := fillGlyphs(result.View(), 0, len(twoFonts))
	if got := b.blobs(); !reflect.DeepEqual(got, want) {
		t.Errorf("blobs = %+v, want %+v", got, want)
	}
	if b.advance != result.Width {
		t.Errorf("advance = %v, want the result's width %v", b.advance, result.Width)
	}
}

// A text in two fonts is one DrawGlyphs call for each, at the size of the
// layer, and no string is shaped again.
func TestDrawShapeResult_OneCallPerFont(t *testing.T) {
	r, rec, _ := recordingRenderer(t)
	layer := shapedTextLayer(r, serif20, twoFonts)
	drawWholeResult(r, layer, 10.25, 30)
	want := wantGlyphRuns(r, layer, 10.25, 30)
	if len(want) != 2 || want[0].fontID == want[1].fontID {
		t.Fatalf("%q is shaped in %d runs, want two fonts", twoFonts, len(want))
	}
	if !reflect.DeepEqual(rec.glyphRuns, want) {
		t.Errorf("DrawGlyphs calls = %+v, want %+v", rec.glyphRuns, want)
	}
	if len(rec.strings) != 0 {
		t.Errorf("strings drawn: %q, want none", rec.strings)
	}
}

// The font of a run is opened at the layer's size, where the face's
// size-adjust applies to the size asked for: a fallback face with
// size-adjust 150% at 20.4px is drawn at 31px, not at 150% of the 20px the
// primary font was opened at.
func TestDrawShapeResult_FontSizeIsTheLayers(t *testing.T) {
	r, rec, _ := recordingRenderer(t)
	sizeAdjust := 1.5
	useCJKFace(r, css.FontFaceRule{Family: "LOU1438-Adjusted", SizeAdjust: &sizeAdjust})
	layer := shapedTextLayer(r, map[string]string{"font-family": "serif, LOU1438-Adjusted", "font-size": "20.4px"}, "X人")
	runs := layer.Box.TextShapeResult.Runs
	if len(runs) != 2 || runs[0].FontPath == runs[1].FontPath {
		t.Fatalf("shaped in %d runs, want two fonts", len(runs))
	}
	adjusted := runs[1].FontPath
	if size := text.EffectiveFontSize(adjusted, layer.FontSize); size < 30.5 {
		t.Fatalf("the fallback face %s has an effective size of %v, want 30.6", adjusted, size)
	}
	drawWholeResult(r, layer, 8, 30)
	if len(rec.glyphRuns) != 2 {
		t.Fatalf("%d DrawGlyphs calls, want 2", len(rec.glyphRuns))
	}
	if got, want := rec.glyphRuns[1].fontID, r.openFont(adjusted, layer.FontSize); got != want {
		t.Errorf("the fallback run is drawn with font %d, want %d: the face at the layer's size", got, want)
	}
	if got, wrong := rec.glyphRuns[1].fontID, r.openFont(adjusted, 20); got == wrong {
		t.Errorf("the fallback run is drawn with font %d, the face at the primary font's whole size", got)
	}
}

// A glyph is drawn at the baseline plus its own y offset, which points
// down: a mark HarfBuzz moves up is drawn above the baseline, and an offset
// of 5 is drawn 5px below it (ShapeResultBloberizer::AddGlyphToBloberizer,
// shape_result_bloberizer.cc:314-334 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestDrawShapeResult_VerticalOffsets(t *testing.T) {
	r, rec, _ := recordingRenderer(t)
	// A circumflex on an X is raised over the capital's height.
	layer := shapedTextLayer(r, serif20, "X\u0302ab")
	result := layer.Box.TextShapeResult
	if len(result.Runs) != 1 || len(result.Runs[0].Glyphs) != 4 {
		t.Fatalf("shaped in %d runs, want one run of four glyphs", len(result.Runs))
	}
	glyphs := result.Runs[0].Glyphs
	if !result.HasVerticalOffsets() || glyphs[1].OffsetY >= 0 || glyphs[1].Advance != 0 {
		t.Fatalf("the mark's glyph is %+v, want a y offset that points up", glyphs[1])
	}
	glyphs[3].OffsetY = 5
	const x, y = 10, 30
	drawWholeResult(r, layer, x, y)
	if len(rec.glyphRuns) != 1 {
		t.Fatalf("%d DrawGlyphs calls, want 1", len(rec.glyphRuns))
	}
	base, a := glyphs[0].Advance, glyphs[2].Advance
	want := []textshape.Point{
		{X: x, Y: y},
		{X: x + base + glyphs[1].OffsetX, Y: y + glyphs[1].OffsetY},
		{X: x + base, Y: y},
		{X: x + base + a, Y: y + 5},
	}
	got := rec.glyphRuns[0].positions
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("positions = %v, want %v", got, want)
	}
	if got[1].Y >= y {
		t.Errorf("the mark is drawn at y %v, want above the baseline %v", got[1].Y, y)
	}
}

// Drawing [0,2) and then [2,4) of a word draws each glyph where drawing
// the word once does: the advances before a range still move the pen
// (ShapeResultView::ForEachGlyphImpl, shape_result_view.cc:473-519 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestDrawShapeResult_SlicesDrawAsTheWhole(t *testing.T) {
	r, rec, _ := recordingRenderer(t)
	layer := shapedTextLayer(r, serif20, "abcd")
	view := layer.Box.TextShapeResult.View()
	r.drawShapeResult(r.dc, view, 0, 4, 10.5, 30, textshape.Point{}, layer)
	if len(rec.glyphRuns) != 1 || len(rec.glyphRuns[0].glyphs) != 4 {
		t.Fatalf("the whole word: DrawGlyphs calls = %+v, want one call of four glyphs", rec.glyphRuns)
	}
	whole := rec.glyphRuns[0]
	rec.glyphRuns = nil
	r.drawShapeResult(r.dc, view, 0, 2, 10.5, 30, textshape.Point{}, layer)
	r.drawShapeResult(r.dc, view, 2, 4, 10.5, 30, textshape.Point{}, layer)
	want := []recordedGlyphs{
		{whole.fontID, whole.glyphs[:2], whole.positions[:2]},
		{whole.fontID, whole.glyphs[2:], whole.positions[2:]},
	}
	if !reflect.DeepEqual(rec.glyphRuns, want) {
		t.Errorf("the slices: DrawGlyphs calls = %+v, want %+v", rec.glyphRuns, want)
	}
}

// italicAhem is a style whose font has no italic face, so its text is
// drawn slanted (text.SyntheticItalic).
var italicAhem = map[string]string{"font-family": "Ahem", "font-size": "20px", "font-style": "italic"}

// A font without the italic face asked for is drawn under the skew, and
// the pen offset, drawTextRuns draws its string under.
func TestDrawShapeResult_SyntheticItalic(t *testing.T) {
	r, rec, _ := recordingRenderer(t)
	layer := shapedTextLayer(r, italicAhem, "XpX")
	fontID := r.openFont(r.fontPathForLayer(layer), layer.FontSize)
	r.drawTextRuns(r.dc, layer.Box.Text, fontID, 10.5, 30, layer.featureInputs())
	want := rec.matrices
	if len(want) != 1 || want[0][2] != text.SyntheticItalicSkewX {
		t.Fatalf("the string is drawn under the matrices %v, want one skew", want)
	}
	rec.matrices = nil
	drawWholeResult(r, layer, 10.5, 30)
	if !reflect.DeepEqual(rec.matrices, want) {
		t.Errorf("the glyphs are drawn under the matrices %v, want %v", rec.matrices, want)
	}
	if n := r.popUnderflows(); n != 0 {
		t.Errorf("%d pops without a push", n)
	}
}

// The glyphs of a text without features land on the pixels its string
// does: mazarin places a glyph of a list as it places one of a string
// (DrawContextImpl.DrawGlyphs and drawTextUntransformed, draw_impl.go in
// ~/mazzy/mazarin/textshape), under a matrix too.
func TestDrawShapeResult_PaintsThePixelsOfTheString(t *testing.T) {
	tests := []struct {
		name      string
		style     map[string]string
		text      string
		transform func(dc textshape.DrawContext)
	}{
		{"plain", serif20, "Hamburgefonstiv", nil},
		{"two fonts", serif20, twoFonts, nil},
		// A text with features, which the string path shapes with them
		// (DrawTextWithFeatures): Liberation Serif kerns these pairs.
		{"without kerning", map[string]string{"font-family": "serif", "font-size": "20px", "font-kerning": "none"}, "AVATo Ty", nil},
		{"scaled", serif20, "Hamburgefonstiv", func(dc textshape.DrawContext) { dc.Scale(1.5, 1.5) }},
		{"rotated", serif20, "Hamburgefonstiv", func(dc textshape.DrawContext) { dc.RotateAbout(0.3, 40, 40) }},
		{"synthetic italic", italicAhem, "XpX", nil},
		{"synthetic italic, scaled", italicAhem, "XpX", func(dc textshape.DrawContext) { dc.Scale(1.5, 1.5) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			paint := func(draw func(r *Renderer, layer *PaintLayer, fontID int32)) []byte {
				r, _, target := recordingRenderer(t)
				layer := shapedTextLayer(r, tt.style, tt.text)
				fontID := r.openFont(r.fontPathForLayer(layer), layer.FontSize)
				r.setColor(layer.TextColor)
				if tt.transform != nil {
					tt.transform(r.dc)
				}
				draw(r, layer, fontID)
				return target.Pix
			}
			const x, y = 8.3, 30
			str := paint(func(r *Renderer, layer *PaintLayer, fontID int32) {
				r.drawTextRuns(r.dc, layer.Box.Text, fontID, x, y, layer.featureInputs())
			})
			glyphs := paint(func(r *Renderer, layer *PaintLayer, _ int32) {
				drawWholeResult(r, layer, x, y)
			})
			if bytes.Equal(str, make([]byte, len(str))) {
				t.Fatal("the string painted nothing")
			}
			if !bytes.Equal(glyphs, str) {
				t.Error("the glyphs are not painted on the pixels of the string")
			}
		})
	}
}

// A plain fragment is painted from the shape result layout made, at its
// baseline rounded to a whole pixel as the string's is
// (drawTextRunsWithSpacing), and its string is not shaped again. The result has
// the spacing, and the synthesized small capitals.
func TestDrawTextSegment_PlainTextDrawsItsShapeResult(t *testing.T) {
	for _, spacing := range []map[string]string{nil, {"letter-spacing": "2px"}, {"word-spacing": "3px"}, {"font-variant-caps": "small-caps"}} {
		style := maps.Clone(serif20)
		maps.Copy(style, spacing)
		r, rec, _ := recordingRenderer(t)
		layer := shapedTextLayer(r, style, "a "+twoFonts)
		layer.Box.Y += 0.5 // the baseline is off the whole pixels
		r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
		ascent, _ := r.fontAscentAndDescent(layer, layer.FontSize)
		baseline := layer.Box.Y + ascent
		want := wantGlyphRuns(r, layer, layer.Box.X, math.Round(baseline))
		if !reflect.DeepEqual(rec.glyphRuns, want) {
			t.Errorf("%v: DrawGlyphs calls = %+v, want %+v", spacing, rec.glyphRuns, want)
		}
		if len(rec.strings) != 0 {
			t.Errorf("%v: strings drawn: %q, want none", spacing, rec.strings)
		}
	}
}

// drawnStrings draws the layer's text, which must not take the glyph path, and
// returns the strings drawn.
func drawnStrings(t *testing.T, r *Renderer, rec *recordingDrawContext, layer *PaintLayer) []string {
	t.Helper()
	r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
	if len(rec.glyphRuns) != 0 {
		t.Errorf("DrawGlyphs calls = %+v, want none", rec.glyphRuns)
	}
	return rec.strings
}

// A fragment that layout's shape result does not describe as paint draws
// it keeps the string path: paint shapes its text again.
func TestDrawTextSegment_StringPath(t *testing.T) {
	// featuresFace is a family whose @font-face rule has feature settings.
	const featuresFace = "LOU1438-Features"
	tests := []struct {
		name  string
		style map[string]string
		text  string
		setUp func(r *Renderer, layer *PaintLayer)
	}{
		{"no shape result", nil, "abcd", func(_ *Renderer, layer *PaintLayer) { layer.Box.TextShapeResult = nil }},
		{"the result of another text", nil, "abcd", func(_ *Renderer, layer *PaintLayer) { layer.Box.Text = "abc" }},
		{"a tab", map[string]string{"white-space": "pre"}, "ab\tcd", nil},
		{"a first-line text-transform", nil, "abcd", func(_ *Renderer, layer *PaintLayer) { layer.HasFirstLineTextTransform = true }},
		{"font-variant-alternates", nil, "abcd", func(_ *Renderer, layer *PaintLayer) {
			layer.FontVariantAlternates = []textshape.FontFeature{feature("salt", 1)}
		}},
		{"a face with feature settings", map[string]string{"font-family": featuresFace}, "abcd", nil},
		{"a fallback face with feature settings", map[string]string{"font-family": "serif, " + featuresFace}, twoFonts, nil},
		{"a run whose face cannot be opened", nil, twoFonts, func(_ *Renderer, layer *PaintLayer) {
			layer.Box.TextShapeResult.Runs[1].FontPath = "LOU1438-NoSuchFace.ttf"
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, rec, _ := recordingRenderer(t)
			if strings.Contains(tt.style["font-family"], featuresFace) {
				useCJKFace(r, css.FontFaceRule{Family: featuresFace, FeatureSettings: `"palt" 1`})
			}
			style := maps.Clone(serif20)
			maps.Copy(style, tt.style)
			layer := shapedTextLayer(r, style, tt.text)
			if tt.setUp != nil {
				tt.setUp(r, layer)
			}
			if len(drawnStrings(t, r, rec, layer)) == 0 {
				t.Error("no string was drawn")
			}
		})
	}
}

// A text with font-language-override is painted from the shape result layout
// made with it: Linux Libertine draws "fi" as two glyphs in the Turkish
// language system, not as the ligature of its "en" text
// (css-fonts/font-language-override-01.html). No string is drawn, which the
// rasterizer would shape again without the override.
func TestDrawTextSegment_FontLanguageOverride(t *testing.T) {
	const family = "LOU1314-Paint"
	glyphs := func(override string) int {
		r, rec, _ := recordingRenderer(t)
		useFace(r, css.FontFaceRule{Family: family}, "../pkg/visualtest/testdata/wpt-css3/css-fonts/support/fonts/LinLibertine_Re-4.7.5.woff")
		style := map[string]string{"font-family": family, "font-size": "32px"}
		if override != "" {
			style["font-language-override"] = override
		}
		layer := shapedTextLayer(r, style, "fi")
		r.drawTextSegment(layer, bothShadowsAndTextProper, spaceSkipWidths{})
		if len(rec.strings) != 0 {
			t.Errorf("override %s: strings drawn: %q, want none", override, rec.strings)
		}
		n := 0
		for _, call := range rec.glyphRuns {
			n += len(call.glyphs)
		}
		return n
	}
	if got := glyphs(""); got != 1 {
		t.Fatalf("test premise: fi paints %d glyphs, want the ligature", got)
	}
	if got := glyphs(`"TRK"`); got != 2 {
		t.Errorf(`font-language-override: "TRK" paints fi as %d glyphs, want 2`, got)
	}
}

// The spaces text-decoration-skip-spaces takes off a decoration are as wide as
// in the shape result the text is drawn from, at either end of a text of either
// direction (ComputeSpaceSkipWidths, core/paint/text_fragment_painter.cc:
// 188-224 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b, whose
// LineLeftAndRightForOffsets reads the item's shape result). A letter-spaced
// text keeps its kerning, that of a space and an A too.
func TestSpaceWidthsAtEnds_AreTheShapeResults(t *testing.T) {
	r, _, _ := recordingRenderer(t)
	kerned := map[string]string{"font-family": "Liberation Sans", "font-size": "54px", "letter-spacing": "10px"}
	for _, tt := range []struct {
		name       string
		layer      *PaintLayer
		start, end [2]int // the offsets of the spaces
	}{
		{"kerned", shapedTextLayer(r, kerned, " AVA  "), [2]int{0, 1}, [2]int{4, 6}},
		{"right to left", rightToLeftTextLayer(r, kerned, "  אבג "), [2]int{0, 2}, [2]int{8, 9}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if r.shapeResultToDraw(tt.layer) == nil {
				t.Fatal("the text is not drawn from its shape result")
			}
			advance := func(offsets [2]int) float64 {
				sum := 0.0
				for _, c := range tt.layer.Box.TextShapeResult.Clusters() {
					if c.Start >= offsets[0] && c.End <= offsets[1] {
						sum += c.Advance
					}
				}
				return sum
			}
			start, end := r.spaceWidthsAtEnds(tt.layer)
			wantStart, wantEnd := advance(tt.start), advance(tt.end)
			if math.Abs(start-wantStart) > 0.01 || math.Abs(end-wantEnd) > 0.01 {
				t.Errorf("widths = %v, %v, want %v, %v", start, end, wantStart, wantEnd)
			}
		})
	}
}

// Paint shapes a part of a fragment with a Font of its own, which has the
// style's font-variant-emoji as layout's has: a digit comes from the colour
// emoji font with emoji, not from the text's first font
// (css-fonts/font-variant-emoji-5.html).
func TestFontRuns_FontVariantEmoji(t *testing.T) {
	for _, emoji := range []bool{false, true} {
		style := maps.Clone(serif20)
		if emoji {
			style["font-variant-emoji"] = "emoji"
		}
		r, _, _ := recordingRenderer(t)
		layer := layerWithStyle(style)
		fontID := r.fontIDForLayer(layer)
		runs := r.fontRuns("1", fontID, layer.featureInputs())
		if inAnotherFont := len(runs) == 1 && runs[0].fontID != fontID; inAnotherFont != emoji {
			t.Errorf("%v: runs of \"1\" = %+v with first font %d, want another font: %t", style, runs, fontID, emoji)
		}
	}
}

// The tab of a text drawn as a string goes to the stop it goes to without small
// caps: the X is as far from the start of the line as Chrome 159 has the one of
// TestSmallCaps_TabStops, in a fragment 8px from the left.
func TestDrawTextSegment_SmallCapsTab(t *testing.T) {
	for _, caps := range []string{"normal", "small-caps", "all-small-caps", "all-petite-caps", "unicase"} {
		t.Run(caps, func(t *testing.T) {
			inBothSettings(t, func(t *testing.T, on bool) {
				want := 8 + 34.0
				if !on {
					want = 8 + 32
				}
				r, rec, _ := recordingRenderer(t)
				style := map[string]string{"font-family": "Liberation Serif", "font-size": "17px", "white-space": "pre", "font-variant-caps": caps}
				r.drawTextSegment(shapedTextLayer(r, style, "\tX"), bothShadowsAndTextProper, spaceSkipWidths{})
				origins := rec.origins
				for _, glyph := range rec.placed {
					origins = append(origins, glyph.at)
				}
				if len(origins) != 1 || origins[0].X != want {
					t.Errorf("the X is drawn at %v, want x %v", origins, want)
				}
			})
		})
	}
}
