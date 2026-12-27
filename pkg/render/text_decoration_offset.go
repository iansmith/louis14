package render

import (
	"math"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
)

// The offset of an underline from the top of its decorating box: Blink's
// TextDecorationOffset, core/layout/text_decoration_offset.cc, the same at
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, where the lines below are, and at
// feb46ee808abee961e9321277b70b55697d3f8ad.

// computeUnderlineOffsetAuto is an underline near the alphabetic baseline, with
// a gap when text-underline-offset is auto (ComputeUnderlineOffsetAuto,
// :16-35).
func computeUnderlineOffsetAuto(font usedFont, underlineOffset, thickness float64, isAuto bool) float64 {
	gap := 0.0
	if isAuto {
		gap = math.Max(1, math.Ceil(thickness/2))
	}
	return math.Trunc(font.scaledAscent() + gap + math.Round(underlineOffset))
}

// computeUnderlineOffsetFromFont is an underline at the position the font has
// for it, false for a font without one (ComputeUnderlineOffsetFromFont, :37-48).
func computeUnderlineOffsetFromFont(font usedFont, underlineOffset float64) (float64, bool) {
	if !font.hasUnderline {
		return 0, false
	}
	return math.Round((font.ascent+font.underlinePosition)*font.scalingFactor + underlineOffset), true
}

// computeUnderlineOffsetForUnder is an underline 1px below the em box
// (ComputeUnderlineOffsetForUnder with BottomOfEmHeight, :52-89, which
// SimpleFontData::VerticalPosition has at the typographic descent,
// platform/fonts/simple_font_data.cc:417-433 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func computeUnderlineOffsetForUnder(font usedFont, underlineOffset float64) float64 {
	typoDescent := layoutunit.FromFloat64Round(font.typoDescent).Float64()
	offset := layoutunit.FromFloat64Round((font.ascent + typoDescent) * font.scalingFactor)
	return float64(offset.Add(layoutunit.FromFloat64Round(underlineOffset)).Floor()) + 1
}

// computeUnderlineOffset is TextDecorationOffset::ComputeUnderlineOffset
// (:91-120).
func computeUnderlineOffset(position css.TextUnderlinePosition, font usedFont, underlineOffset, thickness float64, isAuto bool) float64 {
	switch position {
	case css.TextUnderlinePositionUnder:
		return computeUnderlineOffsetForUnder(font, underlineOffset)
	case css.TextUnderlinePositionFromFont:
		if offset, ok := computeUnderlineOffsetFromFont(font, underlineOffset); ok {
			return offset
		}
	}
	return computeUnderlineOffsetAuto(font, underlineOffset, thickness, isAuto)
}
