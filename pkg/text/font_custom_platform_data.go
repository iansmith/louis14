package text

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"

	"github.com/go-text/typesetting/font/opentype"
	"mazarin/textshape"
)

// variedPathSeparator precedes each axis of a varied path.
const variedPathSeparator = "\x1e"

// variedPathTagLength is the length of an axis' tag in a varied path. It is
// written in hexadecimal digits, as a tag may have a "/".
const variedPathTagLength = 8

// variedFontPath returns the path that stands for the variable font at
// fontPath, whose axes are given, at the position the settings name, the last
// one of a tag. The other axes are at their defaults, written out too, so
// that a position has one path; settings that name none of the axes give the
// path of no settings. louis14 passes a font to its measuring and painting
// functions as a path, where Blink passes a SimpleFontData, whose SkTypeface
// is at the position: FontCustomPlatformData::GetFontPlatformData clones the
// font's typeface to it (platform/fonts/font_custom_platform_data.cc:105 and
// :261 @ feb46ee808abee961e9321277b70b55697d3f8ad, :102 and :231 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), whatever the settings. Skia
// clamps each value to its axis.
//
// What is looked up by path and is of the font's file or of its @font-face
// rule ignores the position (baseFontPath). A font without axes keeps its
// path.
func variedFontPath(fontPath string, axes []variationAxis, settings []css.FontVariationAxis) string {
	if len(axes) == 0 {
		return fontPath
	}
	path := []byte(fontPath)
	for _, axis := range axes {
		value := axis.defaultValue
		for _, setting := range settings {
			if setting.Tag == axis.tag.String() {
				value = axis.clampToRange(float32(setting.Value))
			}
		}
		path = fmt.Appendf(path, "%s%0*x%g", variedPathSeparator, variedPathTagLength, uint32(axis.tag), value)
	}
	return string(path)
}

// isVariedFontPath reports whether fontPath is a varied path, sized or not.
func isVariedFontPath(fontPath string) bool {
	return strings.Contains(fontPath, variedPathSeparator)
}

// fontVariationsOfPath returns the position of a varied path without sizes.
func fontVariationsOfPath(fontPath string) []textshape.FontVariation {
	_, position, _ := strings.Cut(fontPath, variedPathSeparator)
	var variations []textshape.FontVariation
	for axis := range strings.SplitSeq(position, variedPathSeparator) {
		tag, _ := strconv.ParseUint(axis[:variedPathTagLength], 16, 32)
		value, _ := strconv.ParseFloat(axis[variedPathTagLength:], 32)
		variations = append(variations, textshape.FontVariation{
			Tag:   [4]byte([]byte(opentype.Tag(tag).String())),
			Value: float32(value),
		})
	}
	return variations
}

// baseFontPath is the path of the font a varied or sized path stands for,
// without its position and sizes.
func baseFontPath(fontPath string) string {
	path, _, _ := strings.Cut(UnsizedFontPath(fontPath), variedPathSeparator)
	return path
}

// getFontPlatformData returns the path that face's font is used as in the
// list for a style whose size is size: at its variation position when the font
// is variable (FontCustomPlatformData::GetFontPlatformData, platform/fonts/
// font_custom_platform_data.cc:105-262 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :102-232 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, which has no ital axis).
//
// Only an @font-face font is asked for here. FontCache::
// CreateFontPlatformData does not read the settings for a system font
// (platform/fonts/skia/font_cache_skia.cc:312-362 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (l *FontFallbackList) getFontPlatformData(face FontDataForRangeSet, size float64) string {
	axes := typefaceForPath(face.fontPath).axes
	if len(axes) == 0 {
		return face.fontPath
	}
	settings := l.fontSelectionAxes(axes, face.face.capabilities)
	// The size of optical sizing is FontDescription::AdjustedSpecifiedSize
	// (platform/fonts/font_description.cc:276-282 @
	// feb46ee808abee961e9321277b70b55697d3f8ad). The axis is at its default
	// for font-optical-sizing: none, as variedFontPath leaves it, and where
	// the settings name it.
	if l.fc.opticalSizing {
		settings = append(settings, css.FontVariationAxis{Tag: "opsz", Value: EffectiveFontSize(face.fontPath, size)})
	}
	// The face's own font-variation-settings descriptor sets the axes that the
	// style's property does not (CSSFontFace::GetFontData, core/css/
	// css_font_face.cc:153-156, and FontDescription::
	// MergeFontVariationSettingsWithDescriptor, platform/fonts/
	// font_description.cc:578-606, both @
	// feb46ee808abee961e9321277b70b55697d3f8ad; :151-154 and :588-616 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	return variedFontPath(face.fontPath, axes, slices.Concat(settings, face.face.variationSettings, l.fc.variationSettings))
}

// fontSelectionAxes returns the settings that font-weight, font-stretch and
// font-style come to in a font with these axes. A value is within the range of
// its descriptor, or within the axis' when that is absent or `auto`
// (font_custom_platform_data.cc:140-222 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (l *FontFallbackList) fontSelectionAxes(axes []variationAxis, capabilities fontselection.FontSelectionCapabilities) []css.FontVariationAxis {
	var settings []css.FontVariationAxis
	set := func(tag string, value float64) {
		settings = append(settings, css.FontVariationAxis{Tag: tag, Value: value})
	}
	useItalAxis := l.fc.italicKeyword && slices.ContainsFunc(axes, func(axis variationAxis) bool {
		return axis.tag.String() == "ital" && axis.minValue <= 1 && axis.maxValue >= 1
	})
	for _, axis := range axes {
		axisRange := fontselection.FontSelectionRange{
			Minimum: fontselection.NewFontSelectionValue(float64(axis.minValue)),
			Maximum: fontselection.NewFontSelectionValue(float64(axis.maxValue)),
		}
		// position is the request's value in the descriptor's range.
		position := func(descriptor fontselection.FontSelectionRange, request fontselection.FontSelectionValue) float64 {
			if descriptor.IsRangeSetFromAuto() {
				descriptor = axisRange
			}
			return descriptor.ClampToRange(request).Float64()
		}
		switch axis.tag.String() {
		case "wght":
			set("wght", position(capabilities.Weight, l.request.Weight))
		case "wdth":
			set("wdth", position(capabilities.Width, l.request.Width))
		case "slnt":
			// It stays at its default beside an ital axis that is used. CSS and
			// OpenType have opposite directions of slant.
			if !useItalAxis {
				set("slnt", position(capabilities.Slope.Negated(), -l.request.Slope))
			}
		case "ital":
			if useItalAxis {
				set("ital", 1)
			} else {
				set("ital", 0)
			}
		}
	}
	return settings
}
