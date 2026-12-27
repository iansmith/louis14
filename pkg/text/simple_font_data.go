package text

import (
	"math"
	"sync"

	"louis14/pkg/css"
	"louis14/pkg/geometry"

	"github.com/go-text/typesetting/language"
	"mazarin/textshape"
)

// Glyph is a glyph id within one font; 0 means the font has no glyph for the
// character (it maps to .notdef). Mirrors Blink's Glyph (platform/fonts/
// glyph.h:37 @ 5992657f556bcd9d207a4aca187488462f027cab).
type Glyph uint16

// The probe characters of the per-metric primary fonts. Mirror Blink's
// uchar::kSpace / kDigitZero / kCjkWater (platform/wtf/text/
// character_names.h:48/:56/:194 @ 5992657f556bcd9d207a4aca187488462f027cab).
const (
	kSpace     rune = 0x0020
	kDigitZero rune = 0x0030
	kCjkWater  rune = 0x6C34
	// kIdeographicSpace is uchar::kIdeographicSpace.
	kIdeographicSpace rune = 0x3000
)

// GlyphForCharacter returns the glyph the font at fontPath maps c to, or 0
// when it has none. Mirrors SimpleFontData::GlyphForCharacter
// (platform/fonts/simple_font_data.cc:252 @
// 5992657f556bcd9d207a4aca187488462f027cab), which reads HarfBuzz's
// character-to-glyph mapping so that coverage matches shaping. louis14 gets
// the same answer by shaping c alone through the layout that owns the font's
// FontID — the one MeasureText shapes with — so the check holds when
// SetTextLayout installed a layout with its own provider. A font that fails
// to open has no glyph, as PlatformGlyphInit zeroes zero_glyph_ for a
// typeface with no glyphs (:230-234).
func GlyphForCharacter(fontPath string, fontSize float64, c rune) Glyph {
	m := openFont(fontPath, fontSize)
	if m.FontID < 0 {
		return 0
	}
	run, err := getLayout().ShapeText(textshape.ShapingParams{Text: string(c), FontID: m.FontID})
	if err != nil || len(run.Glyphs) == 0 {
		return 0
	}
	return Glyph(run.Glyphs[0].GID)
}

// glyphAdvance returns c's glyph in the font at fontPath and, when the font
// has one, its advance (0 otherwise). Mirrors Blink's GlyphForCharacter then
// WidthForGlyph pairing for "0" (zero_glyph_ set at :243, read by
// ZeroInlineSize at :571) and for 水 (IdeographicAdvanceWidth :442-443), in
// platform/fonts/simple_font_data.cc @
// 5992657f556bcd9d207a4aca187488462f027cab.
func glyphAdvance(fontPath string, fontSize float64, c rune) (Glyph, float64) {
	g := GlyphForCharacter(fontPath, fontSize, c)
	if g == 0 {
		return 0, 0
	}
	// A font metric: shaped with the face's defaults, no style features.
	w, _ := MeasureText(string(c), fontSize, fontPath, nil)
	return g, w.Float64()
}

// fontPlatformData is the font, size and orientation a font is instantiated
// at. Mirrors the parts of Blink's FontPlatformData that SimpleFontData reads
// here: the typeface (louis14's font path), size() and Orientation()
// (platform/fonts/font_platform_data.h:94/:105 @
// 5992657f556bcd9d207a4aca187488462f027cab).
type fontPlatformData struct {
	fontPath    string
	size        float64
	orientation css.FontOrientation
}

// ideographicAdvance is the lazily filled 水 advances of one cached font:
// Blink's ideographic_advance_width_once_ / ideographic_advance_width_ and
// ideographic_advance_height_once_ / ideographic_advance_height_
// (platform/fonts/simple_font_data.h:217-221 @
// 5992657f556bcd9d207a4aca187488462f027cab), plus the 水 glyph both read.
// Copies of a simpleFontData share it, so each probe runs once per cached
// font, and only when an ic unit (or font-size-adjust ic-*) asks for it.
type ideographicAdvance struct {
	widthOnce  sync.Once
	heightOnce sync.Once
	glyph      Glyph
	width      float64
	height     float64
	ok         bool // the font has the 水 glyph: both optionals have a value
}

// simpleFontData is one font at one size: the per-font record the
// font-relative units read. Mirrors Blink's SimpleFontData
// (platform/fonts/simple_font_data.h @
// 5992657f556bcd9d207a4aca187488462f027cab), with zeroGlyph its zero_glyph_
// (:209) and zeroAdvance standing in for WidthForGlyph(zero_glyph_), and
// ideographic its ideographic_advance_width_ / _height_ optionals (:220-221).
// louis14's advances are the shaped, LayoutUnit-ceiled MeasureText of the
// character, where Blink reads the unshaped float advance — equal for
// advances on the 1/64 px grid.
type simpleFontData struct {
	platformData fontPlatformData
	zeroGlyph    Glyph
	zeroAdvance  float64 // valid only when zeroGlyph != 0
	ideographic  *ideographicAdvance
	xHeight      float64
	capHeight    float64
}

// IdeographicAdvanceWidth is the advance of 水 (U+6C34), present only when
// the font has the 水 glyph — even when the advance is 0. Mirrors
// SimpleFontData::IdeographicAdvanceWidth (platform/fonts/
// simple_font_data.cc:437-447 @ 5992657f556bcd9d207a4aca187488462f027cab),
// which fills its optional once (std::call_once), only when
// GlyphForCharacter(kCjkWater) is non-zero.
func (d simpleFontData) IdeographicAdvanceWidth() (float64, bool) {
	a := d.ideographic
	a.widthOnce.Do(func() {
		if g, w := glyphAdvance(d.platformData.fontPath, d.platformData.size, kCjkWater); g != 0 {
			a.glyph, a.width, a.ok = g, w, true
		}
	})
	return a.width, a.ok
}

// IdeographicAdvanceHeight is the vertical advance of 水 (U+6C34), present only
// when the font has the 水 glyph: the HarfBuzzFace's
// OpenTypeVerticalData::AdvanceHeight of that glyph, its vmtx advance or, with
// no vmtx, the FontMetrics Height fallback. Mirrors
// SimpleFontData::IdeographicAdvanceHeight (platform/fonts/
// simple_font_data.cc:449-459 @ 5992657f556bcd9d207a4aca187488462f027cab),
// filled once per font; the 水 glyph comes from IdeographicAdvanceWidth's
// probe.
func (d simpleFontData) IdeographicAdvanceHeight() (float64, bool) {
	a := d.ideographic
	a.heightOnce.Do(func() {
		if _, ok := d.IdeographicAdvanceWidth(); ok {
			a.height = d.platformData.GetHarfBuzzFace().VerticalData().AdvanceHeight(a.glyph)
		}
	})
	return a.height, a.ok
}

// IdeographicInlineSize is the optional inline advance of 水, the value the
// ic unit reads: IdeographicAdvanceWidth, or IdeographicAdvanceHeight when
// the orientation is upright. Mirrors SimpleFontData::IdeographicInlineSize
// (platform/fonts/simple_font_data.cc:461-475 @
// 5992657f556bcd9d207a4aca187488462f027cab). Not cached, unlike Blink's
// ideographic_inline_size_once_: it only selects one of the two cached
// advances.
func (d simpleFontData) IdeographicInlineSize() (float64, bool) {
	if d.platformData.orientation != css.FontOrientationVerticalUpright {
		return d.IdeographicAdvanceWidth()
	}
	return d.IdeographicAdvanceHeight()
}

// TextAutoSpaceInlineSize is the width of an auto-spacing: an eighth of
// IdeographicInlineSize, or of the font size with no 水 glyph
// (SimpleFontData::TextAutoSpaceInlineSize, platform/fonts/
// simple_font_data.cc:476 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (d simpleFontData) TextAutoSpaceInlineSize() float64 {
	size, ok := d.IdeographicInlineSize()
	if !ok {
		size = EffectiveFontSize(d.platformData.fontPath, d.platformData.size)
	}
	return size / 8
}

// TextAutoSpaceInlineSize is that of the primary font at the description's
// size and orientation (Font::TextAutoSpaceInlineSize, platform/fonts/
// font.cc:358 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (f *Font) TextAutoSpaceInlineSize(description FontDescription) float64 {
	return simpleFontData{
		platformData: fontPlatformData{f.FontPathForCharacter(kSpace), description.Size, description.Orientation},
		ideographic:  new(ideographicAdvance),
	}.TextAutoSpaceInlineSize()
}

// ShapeSpace is the space of the first font of the list that has one, at the
// description's size, which tab stops are measured with (FontFallbackList::
// PrimarySimpleFontDataForTabSize, platform/fonts/font_fallback_list.h:104-113).
// It is no small capital, has neither the description's features nor letter and
// word spacing, and has its horizontal advance in upright vertical text too
// (SimpleFontData::SpaceWidth and SpaceGlyph, platform/fonts/
// simple_font_data.h:149-150, set at simple_font_data.cc:239-241 and read by
// Font::TabWidth, font.cc:404-426 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// It is a shape result, where Blink returns a float: the run of a tab takes the
// glyph and the font from it too.
func (f *Font) ShapeSpace(description FontDescription) *ShapeResult {
	const space = string(kSpace)
	path := f.fontFallbackList.determinePrimarySimpleFontData(kSpace, true)
	result := newShapeResult(0, len(space), geometry.DirectionLTR)
	result.insertRun(ShapeResultRun{
		FontPath: path, FontSize: description.Size, NumCharacters: len(space), script: language.Common,
		Glyphs: horizontalGlyphShaper(description.Size, nil).shapeOrNotdef(path, space),
	})
	return result
}

// kSmallCapsFontSizeMultiplier is Blink's (platform/fonts/
// simple_font_data.cc:67 @ feb46ee808abee961e9321277b70b55697d3f8ad).
const kSmallCapsFontSizeMultiplier = 0.7

// smallCapsFontData returns the font for the synthesized small capitals of a
// text whose font at fontPath is one of f's: the same font at 0.7 of the
// computed size, in whole pixels (SimpleFontData::SmallCapsFontData and
// CreateScaledFontData, platform/fonts/simple_font_data.cc:293-300 and :311-319
// @ feb46ee808abee961e9321277b70b55697d3f8ad). The size is the computed one, so
// neither font-size-adjust nor the size-adjust descriptor of @font-face changes
// it.
func (f *Font) smallCapsFontData(fontPath string, description FontDescription) simpleFontData {
	fc := &f.fontFallbackList.fc
	computedSize := description.Size
	if fc.hasSizeAdjust() {
		computedSize = fc.sizeAdjust.computedSize
	}
	return scaledFontData(fontPath, math.Round(float64(float32(computedSize)*kSmallCapsFontSizeMultiplier)))
}

// scaledFontData is the font at fontPath at size, whatever sizes its path has it
// adjusted to: SimpleFontData::CreateScaledFontData, platform/fonts/
// simple_font_data.cc:311-319 @ feb46ee808abee961e9321277b70b55697d3f8ad, which
// works the size out itself.
func scaledFontData(fontPath string, size float64) simpleFontData {
	return simpleFontData{platformData: fontPlatformData{fontPath: withoutSizeAdjust(UnsizedFontPath(fontPath)), size: size}}
}

// HasXHeight reports that the font has a usable x-height. Mirrors
// FontMetrics::HasXHeight, has_x_height_ && x_height_ > 0
// (platform/fonts/font_metrics.h:107 @
// 5992657f556bcd9d207a4aca187488462f027cab). Blink clears has_x_height_ only
// when Skia's fXHeight is 0 (SimpleFontData::PlatformInit,
// simple_font_data.cc:147-168 @ the same SHA), where it stores
// ascent * 0.56 instead; louis14 stores the 0, so x_height_ > 0 carries both
// halves. Not ported: Skia's FreeType port synthesizes fXHeight when the OS/2
// sxHeight is 0 — the 'x' glyph's bounds, else the ascent
// (src/ports/SkFontHost_FreeType.cpp:1578-1671 @ Skia
// c0c46ee9f938fa32c086bea666199686ad7cf26e, Chromium DEPS at the SHA above)
// — while textshape's x-height falls back to the 'x' glyph only for OS/2
// version < 2 and never to the ascent.
func (d simpleFontData) HasXHeight() bool { return d.xHeight > 0 }

// ZeroInlineSize is the inline advance of "0", the font's FontMetrics
// ZeroWidth. Mirrors SimpleFontData::ZeroInlineSize (platform/fonts/
// simple_font_data.cc:561-598 @ 5992657f556bcd9d207a4aca187488462f027cab):
// with a "0" glyph, its advance (even 0), or upright its vertical advance —
// the HarfBuzzFace's OpenTypeVerticalData::AdvanceHeight (:572-576), the vmtx
// advance or, with no vmtx, the FontMetrics Height fallback; with no glyph,
// 0.5em, or 1em upright (ZeroInlineSizeFallback).
func (d simpleFontData) ZeroInlineSize() float64 {
	if d.zeroGlyph == 0 {
		// platform_data_->size(), the size the face is instantiated at.
		return css.ZeroInlineSizeFallback(EffectiveFontSize(d.platformData.fontPath, d.platformData.size), d.platformData.orientation)
	}
	if d.platformData.orientation != css.FontOrientationVerticalUpright {
		return d.zeroAdvance
	}
	return d.platformData.GetHarfBuzzFace().VerticalData().AdvanceHeight(d.zeroGlyph)
}

// BoundsForGlyph returns the box of g's outline from its origin, downwards, in
// the whole pixels it touches (SimpleFontData::BoundsForGlyphs, platform/fonts/
// simple_font_data.cc:538 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// SkFontGetBoundsForGlyphs rounds the boxes out in a font without subpixel
// positioning (platform/fonts/skia/skia_text_metrics.cc:177-196 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), as Chrome has it on Linux at a
// device scale of 1. FreeType has the outline's points in 1/64 of a pixel.
// harfBuzzFace.glyphBoundsY has the top alone, without that 1/64.
//
// Chrome's boxes are those of the hinted glyphs, and these are not: the tops and
// bottoms differ, and with them HanKerning's types in vertical text at some
// sizes up to 11px (TestHanKerningFontData_Sizes). They are of the size the
// advances have (hasWholePPEM).
func (d simpleFontData) BoundsForGlyph(g Glyph) textshape.RectF {
	scale := d.openedScale()
	if scale != 0 && d.hasWholePPEM() {
		scale = 1
	}
	bounds := getLayout().GlyphBounds(openFont(d.platformData.fontPath, d.platformData.size).FontID, uint32(g))
	roundOut := func(start, length float64) (float64, float64) {
		end := math.Ceil(math.Round((start+length)*scale*64) / 64)
		start = math.Floor(math.Round(start*scale*64) / 64)
		return start, end - start
	}
	bounds.X, bounds.Width = roundOut(bounds.X, bounds.Width)
	bounds.Y, bounds.Height = roundOut(bounds.Y, bounds.Height)
	return bounds
}

// openedScale is the ratio of the font's effective size to the whole number of
// pixels it is opened at (openFontAtSize), for a length measured in the opened
// font. It is 0 for a font that is opened at 0 pixels: all is empty in it.
func (d simpleFontData) openedScale() float64 {
	effectiveSize := EffectiveFontSize(d.platformData.fontPath, d.platformData.size)
	openedSize := math.Round(effectiveSize)
	if openedSize == 0 {
		return 0
	}
	return effectiveSize / openedSize
}

// hasWholePPEM reports whether the font's glyphs are those of its size rounded to
// whole pixels: Skia has a glyph's advance and its box from the one FreeType size,
// hinted without subpixel positioning, which a font can ask to be whole
// (hasIntegerPPEM).
func (d simpleFontData) hasWholePPEM() bool {
	return !SubpixelPositioning() && typefaceForPath(d.platformData.fontPath).integerPPEM
}

// widthForUnits returns a horizontal advance of units, of the font's upem to the
// em, in pixels: SkFont's width of the glyph. Skia cuts the size to 1/64 of a
// pixel (SkScalerContext_FreeType, src/ports/SkFontHost_FreeType.cpp:1038) and
// takes FreeType's linearHoriAdvance (:1384, Skia @
// c0c46ee9f938fa32c086bea666199686ad7cf26e). FreeType rounds the scale from units
// to 1/64 of a pixel to 16.16 bits (FT_Request_Metrics, src/base/ftobjs.c:3351)
// and the advance too (FT_Load_Glyph, :1137, FreeType @
// a5877f48fff8dd6cf8d53c505ce055499376aee2). The roundings matter where the
// width is half a pixel: an em of 1000 units at 4.5px is just under 4.5 pixels
// wide, so that Chrome rounds it to 4 pixels, not to 5.
//
// Without subpixel positioning it is the width of the hinted glyph instead
// (:1386-1387), which a font with an integer ppem has at the size rounded to
// whole pixels (hasWholePPEM). What the font's instructions do to the width is
// not modeled.
func (d simpleFontData) widthForUnits(units, upem float64) float64 {
	size := math.Trunc(EffectiveFontSize(d.platformData.fontPath, d.platformData.size) * 64)
	if d.hasWholePPEM() {
		size = math.Floor(size/64+0.5) * 64
	}
	unitScale := math.Round(size * (1 << 16) / upem)
	return math.Round(units*unitScale/64) / (1 << 16)
}

// horizontalAdvance returns the advance of g, which horizontalGlyphShaper's
// shapeItem gave, as HarfBuzz has it in Blink. The glyph's own advance is rounded
// to whole pixels in a font without subpixel positioning, as BoundsForGlyph's box
// is (SkFontGetGlyphWidthForHarfBuzz, platform/fonts/skia/skia_text_metrics.cc:32
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The kerning, which HarfBuzz adds to
// it, is not. shapeItem rounds neither and gives the sum: what is left without
// the glyph's own advance is the kerning.
func (d simpleFontData) horizontalAdvance(g ShapeResultGlyph) float64 {
	if !d.platformData.GetHarfBuzzFace().VerticalData().IsOpenType() {
		// No hmtx was read, so the glyph's own advance is not known.
		return math.Round(g.Advance * d.openedScale())
	}
	own, shaped := d.ownAdvance(Glyph(g.Glyph))
	return own + (g.Advance-shaped)*d.openedScale()
}

// ownAdvance returns the advance g has without kerning: own as Blink gives it to
// HarfBuzz, in whole pixels, and shaped as shapeItem has it, at the opened size
// to 1/64 of a pixel. FreeType, not the shaper, also rounds the advance of a
// variation position to font units (tt_hvadvance_adjust,
// src/truetype/ttgxvar.c:1451-1467 @ a5877f48fff8dd6cf8d53c505ce055499376aee2).
// The font has to be OpenType.
func (d simpleFontData) ownAdvance(g Glyph) (own, shaped float64) {
	units := typefaceForPath(d.platformData.fontPath).advanceWidthUnits(g)
	upem := float64(d.platformData.GetHarfBuzzFace().UnitsPerEmFromHeadTable())
	openedSize := math.Round(EffectiveFontSize(d.platformData.fontPath, d.platformData.size))
	return math.Round(d.widthForUnits(math.Floor(units+0.5), upem)), math.Round(units*openedSize*64/upem) / 64
}

// roundHorizontalPositions gives glyphs, a run horizontalGlyphShaper's shapeItem
// made of text, the advances and offsets they have without subpixel positioning.
//
// HarfBuzz subtracts from the offset of a mark placed on its base the advances
// from the base up to it, which are not the ones it has in Blink. What they
// differ by is made up for. In a right-to-left run a mark comes before its base
// and has nothing subtracted. This has no Blink analog: Blink gives HarfBuzz the
// rounded advances, and then rounds every offset and advance without a notion of a
// placed mark (RoundHarfBuzzBufferPositions, platform/fonts/shaping/
// harfbuzz_shaper.cc:299-310 @ feb46ee808abee961e9321277b70b55697d3f8ad). Any glyph
// with an offset counts as placed here, so one that the font moves without
// attaching it to another may be a pixel off.
func (d simpleFontData) roundHorizontalPositions(text string, glyphs []ShapeResultGlyph) {
	scale := d.openedScale()
	fallbackSpace := d.fallbackSpaces(text)
	// drift is how much more HarfBuzz subtracted since the base.
	drift, cluster := 0.0, -1
	for i := range glyphs {
		g := &glyphs[i]
		placed := g.OffsetX != 0 || g.OffsetY != 0
		if g.CharacterIndex != cluster || g.Advance != 0 && !placed {
			drift, cluster = 0, g.CharacterIndex
		}
		if placed {
			g.OffsetX, g.OffsetY = g.OffsetX*scale+drift, g.OffsetY*scale
		}
		// HarfBuzz sets the advance of most marks and of a default-ignorable
		// character to zero after it has asked the font for it.
		if g.Advance != 0 {
			var advance float64
			if own, shaped, ok := fallbackSpace(*g); ok {
				advance = own + (g.Advance-shaped)*scale
			} else {
				advance = d.horizontalAdvance(*g)
			}
			drift += g.Advance*scale - advance
			g.Advance = advance
		}
	}
	roundHarfBuzzBufferPositions(glyphs)
}

// shapedScale is the scale from a length of a shaped glyph to pixels. With
// subpixel positioning a shape result has the lengths of the opened font.
func (d simpleFontData) shapedScale() float64 {
	if SubpixelPositioning() {
		return d.openedScale()
	}
	return 1
}

// markContextuallySpaced marks the glyphs that the font's chws, or vchw in
// vertical text, set at half their widths as halved, as markHanKerned does those
// of HanKerning: the glyphs that lost more than a quarter of their own advance,
// which no kerning takes. A glyph without an advance is a hidden character or a
// mark.
func (d simpleFontData) markContextuallySpaced(glyphs []ShapeResultGlyph, isHorizontal bool) {
	face := d.platformData.GetHarfBuzzFace()
	vertical := face.VerticalData()
	if !vertical.IsOpenType() {
		return
	}
	scale, typeface := d.shapedScale(), typefaceForPath(d.platformData.fontPath)
	for i := range glyphs {
		g := &glyphs[i]
		advance, own := g.Advance, vertical.AdvanceHeight(Glyph(g.Glyph))
		if isHorizontal {
			advance, own = advance*scale, typeface.advanceWidthUnits(Glyph(g.Glyph))*vertical.sizePerUnit
		}
		if advance > 0 && advance < roundHarfBuzzPosition(own)*3/4 {
			g.isHanKerned = true
		}
	}
}

// hanKerningDataKey is what a hanKerningFontData depends on
// (SimpleFontData::HanKerningCacheEntry, platform/fonts/simple_font_data.h:214
// @ feb46ee808abee961e9321277b70b55697d3f8ad). size is the one asked for, not
// a whole number of pixels.
type hanKerningDataKey struct {
	fontPath     string
	size         float64
	locale       string
	isHorizontal bool
}

// hanKerningDataByFont holds HanKerningData's answers, *hanKerningFontData by
// hanKerningDataKey, until SetTextLayout or SetSubpixelPositioning. A font's path
// stands for its bytes, those of an @font-face font included
// (harfBuzzFontDataByPath).
// Blink keeps the last two entries in each SimpleFontData, which here is a
// value with nothing of its own to keep them in.
var hanKerningDataByFont sync.Map

// HanKerningData returns what HanKerning has to know of the font for text in
// the language locale (SimpleFontData::HanKerningData, platform/fonts/
// simple_font_data.cc:480 @ feb46ee808abee961e9321277b70b55697d3f8ad). The
// answer is kept, unless the font did not open or SetTextLayout changed the
// layout while it was read: then it is none, and the next call reads again. A
// change that was undone by the end of the read is not noticed.
func (d simpleFontData) HanKerningData(locale string, isHorizontal bool) *hanKerningFontData {
	key := hanKerningDataKey{d.platformData.fontPath, d.platformData.size, locale, isHorizontal}
	if data, ok := hanKerningDataByFont.Load(key); ok {
		return data.(*hanKerningFontData)
	}
	layout := getLayout()
	data, ok := newHanKerningFontData(d, locale, isHorizontal)
	if !ok || getLayout() != layout {
		return &hanKerningFontData{}
	}
	kept, _ := hanKerningDataByFont.LoadOrStore(key, &data)
	return kept.(*hanKerningFontData)
}
