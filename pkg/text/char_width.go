package text

import "math"

// CharWidths are the widths of a font that size a text field, in pixels.
type CharWidths struct {
	// Avg is SimpleFontData::AvgCharWidth.
	Avg float64
	// Max is SimpleFontData::MaxCharWidth: the width of the font's bounds, a
	// whole number of pixels.
	Max float64
	// Zero is FontMetrics::ZeroWidth, the advance of "0".
	Zero float64
}

// CharWidths returns the widths of f's primary font as d instantiates it.
// Mirrors SimpleFontData::PlatformInit (platform/fonts/simple_font_data.cc:
// 194-212 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with the average that
// Skia reads from the OS/2 table. A font whose average is 0 has the advance of
// its "x" for it, or its x-height without that glyph, which FontMetrics makes
// 0.56 of the ascent in a font that has none (:145-168, same SHA).
func (f *Font) CharWidths(d FontDescription) CharWidths {
	data := newSimpleFontData(fontPlatformData{fontPath: f.FontPathForCharacter(kSpace), size: d.Size, orientation: d.Orientation})
	size := data.platformData.scaledSize()
	if size == 0 {
		return CharWidths{}
	}
	face := typefaceForPath(data.platformData.fontPath)
	widths := CharWidths{Zero: data.ZeroInlineSize()}
	if face.loaded {
		scale := size / float64(face.upem)
		widths.Avg = float64(face.avgCharWidth) * scale
		widths.Max = math.Floor(float64(face.xMax-face.xMin)*scale + 0.5)
	}
	if widths.Avg != 0 {
		return widths
	}
	if g, advance := glyphAdvance(data.platformData.fontPath, d.Size, 'x'); g != 0 {
		widths.Avg = advance
	} else if data.HasXHeight() {
		widths.Avg = data.xHeight
	} else {
		widths.Avg = FontAscentFromFont(d.Size, data.platformData.fontPath, nil) * 0.56
	}
	return widths
}

// scaledSize is the size of p in hundredths of a pixel, as Blink's fonts have
// it (FontDescription::EffectiveFontSize, platform/fonts/font_description.cc:
// 262-274 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (p fontPlatformData) scaledSize() float64 {
	return math.Floor(float64(float32(EffectiveFontSize(p.fontPath, p.size))*fontCacheKeyPrecision)) / fontCacheKeyPrecision
}
