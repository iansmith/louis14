package render

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/layout"
	"louis14/pkg/text"
)

// usedFont is what a decoration's position and thickness take from its font,
// the primary one of a style, and what text-fit scales it by: Blink's UsedFont
// (core/layout/inline/used_font.{h,cc} @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The metrics are in pixels and not
// scaled.
type usedFont struct {
	size        float64 // Font::ComputedSize, before font-size-adjust
	ascent      float64 // FontMetrics::Ascent, a whole number
	typoDescent float64 // SimpleFontData::NormalizedTypoDescent
	// underlinePosition, down from the baseline, and underlineThickness are the
	// font's own, if hasUnderline.
	underlinePosition, underlineThickness float64
	hasUnderline                          bool
	scalingFactor                         float64
}

// usedFontKey is what a usedFont is made of, a decorating box's style and the
// text-fit scales.
type usedFontKey struct {
	decoratingBox         *css.Style
	fontScale, paintScale float64
}

// usedFont is the primary font of a decorating box's style, at fontScale times
// its size and painted at paintScale times that. Its metrics are at the size
// font-size-adjust gives, its size is the computed one. The lines of one
// decorating box share it for the render (usedFonts), as Blink's share the Font
// its ComputedStyle holds.
func (r *Renderer) usedFont(decoratingBox *css.Style, fontScale, paintScale float64) usedFont {
	key := usedFontKey{decoratingBox, fontScale, paintScale}
	if font, ok := r.usedFonts[key]; ok {
		return font
	}
	fontPath, fontSize := layout.PrimaryFontPath(decoratingBox, r.fonts), decoratingBox.GetUsedFontSize()*fontScale
	font := usedFont{size: decoratingBox.GetFontSize() * fontScale, scalingFactor: paintScale}
	font.ascent = text.FontAscentFromFont(fontSize, fontPath, r.fonts.Registry)
	_, font.typoDescent = text.NormalizedTypoAscentAndDescent(fontSize, fontPath)
	font.underlinePosition, font.underlineThickness, font.hasUnderline = text.UnderlineFromFont(fontSize, fontPath)
	if r.usedFonts == nil {
		r.usedFonts = make(map[usedFontKey]usedFont)
	}
	r.usedFonts[key] = font
	return font
}

// usedSize is UsedFont::UsedSize, in floats as Blink's: 17px scaled by 200/68
// are 50px, not just under.
func (f usedFont) usedSize() float32 {
	return float32(f.size * f.scalingFactor)
}

// scaledAscent is the ascent at the scaled size.
func (f usedFont) scaledAscent() float64 {
	return f.ascent * f.scalingFactor
}

// fixedAscent is UsedFont::FixedAscent, a LayoutUnit.
func (f usedFont) fixedAscent() float64 {
	return layoutunit.FromFloat64Trunc(f.scaledAscent()).Float64()
}

// scaledUnderlineThickness is UsedFont::UnderlineThickness, false for a font
// without one.
func (f usedFont) scaledUnderlineThickness() (float64, bool) {
	return f.underlineThickness * f.scalingFactor, f.hasUnderline
}
