package css

import "math"

// The specified font-size of a computed style: Blink's FontBuilder
// (core/css/resolver/font_builder.cc @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; its lines differ between the two,
// so each citation below gives both) and the FontDescription::Size it works
// on.

// fontDescriptionSize is FontDescription::Size
// (platform/fonts/font_description.h:176-188 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :175-187 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It is declared here, not beside
// text.FontDescription, because pkg/text imports pkg/css.
type fontDescriptionSize struct {
	// keyword is FontDescription::KeywordSize: 1 to 8 for a size that is a
	// keyword (keywordSize), else 0.
	keyword uint8
	// isAbsolute is FontDescription::IsAbsoluteSize: the size does not depend
	// on the user's default sizes, so it does not follow the family.
	isAbsolute bool
	// value is FontDescription::SpecifiedSize, in px.
	value float64
}

// initialFontDescriptionSize is the size of the initial style, the parent of
// the root element: the keyword medium at the standard family's size, as
// FontBuilder::CreateInitialFont sets it (font_builder.cc:687-704 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :686-703 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var initialFontDescriptionSize = fontDescriptionSize{keyword: initialKeywordSize, value: initialFontSize}

// largerSize is FontDescription::LargerSize, the size `font-size: larger`
// gives below size (platform/fonts/font_description.cc:185-187 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :193-195 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func largerSize(size fontDescriptionSize) fontDescriptionSize {
	return fontDescriptionSize{value: size.value * 1.2, isAbsolute: size.isAbsolute}
}

// smallerSize is FontDescription::SmallerSize (font_description.cc:189-191 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :197-199 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func smallerSize(size fontDescriptionSize) fontDescriptionSize {
	return fontDescriptionSize{value: size.value / 1.2, isAbsolute: size.isAbsolute}
}

// computedFontSize is the size a computed font-size was written from, with
// the property text written from it: the cascade keeps font-size as text and
// computes it more than once (convertFontSize), so the size is kept beside
// the text and describes it only until the property is written again
// (Style.Set), with source to tell a text written past Set. No Blink analog:
// Blink converts a declared value once and keeps the size in the
// FontDescription.
type computedFontSize struct {
	// size is the declared or inherited size as
	// StyleBuilderConverter::ConvertFontSize gives it, before
	// updateSpecifiedSize.
	size   fontDescriptionSize
	source string
}

// setComputedFontSize writes text, a computed font-size, and keeps size, the
// size it was computed from, beside it.
func (s *Style) setComputedFontSize(size fontDescriptionSize, text string) {
	s.Set("font-size", text)
	s.fontSize = computedFontSize{size: size, source: text}
}

// getSize is FontDescription::GetSize (platform/fonts/font_description.h:
// 210-212 @ feb46ee808abee961e9321277b70b55697d3f8ad, :209-211 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the specified size with its
// keyword and whether it is absolute. A style with no font-size has the
// initial size; a font-size written outside the cascade is a plain size.
func (s *Style) getSize() fontDescriptionSize {
	text, ok := s.Get("font-size")
	if !ok {
		return initialFontDescriptionSize
	}
	size := fontDescriptionSize{value: s.GetFontSize()}
	if s.fontSize.source == text {
		size.keyword, size.isAbsolute = s.fontSize.size.keyword, s.fontSize.size.isAbsolute
	}
	return size
}

// checkForGenericFamilyChange is FontBuilder::CheckForGenericFamilyChange
// (font_builder.cc:329-363 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :328-362 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the specified size of
// an element whose family is monospace when its parent's is not, or the
// reverse. A size that is not absolute follows the default size of the
// family's kind: a keyword is fetched again from the table, any other size is
// scaled by the ratio of the two defaults.
func checkForGenericFamilyChange(size fontDescriptionSize, isMonospace, parentIsMonospace bool) float64 {
	if size.isAbsolute || isMonospace == parentIsMonospace {
		return size.value
	}
	if size.keyword != 0 {
		return fontSizeForKeyword(size.keyword, isMonospace)
	}
	const fixedScaleFactor = defaultFixedFontSize / initialFontSize
	if parentIsMonospace {
		return size.value / fixedScaleFactor
	}
	return size.value * fixedScaleFactor
}

// updateSpecifiedSize is FontBuilder::UpdateSpecifiedSize
// (font_builder.cc:365-377 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :364-376 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the specified size, in
// px, of the size a font-size converted to, for an element of the given
// family below a parent of the given family. A keyword with no size yet takes
// its size from the table.
func updateSpecifiedSize(size fontDescriptionSize, isMonospace, parentIsMonospace bool) float64 {
	if size.value == 0 && size.keyword != 0 {
		size.value = fontSizeForKeyword(size.keyword, isMonospace)
	}
	return checkForGenericFamilyChange(size, isMonospace, parentIsMonospace)
}

// ResolveFirstLineFont builds the font of s, an element's style on a first
// line, below parent, its parent's style on that line. A font-size,
// font-weight or line-height the element declares itself (declared, by
// property) computes again, so smaller, em, % and bolder are of the fonts on
// that line; a font-size or font-weight it does not declare it inherits from
// parent. s's font-family must be final. Blink resolves each element on a
// first line again with the parent's first-line style as its parent
// (kPseudoIdFirstLineInherited,
// blink::LayoutObject::FirstLineStyleWithoutFallback,
// core/layout/layout_object.cc:4856-4948 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :4320-4415 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (s *Style) ResolveFirstLineFont(parent *Style, declared map[string]bool, fs FontSelector) {
	if declared["font-size"] {
		s.restoreDeclared("font-size")
	} else {
		s.Set("font-size", "inherit")
	}
	if declared["font-weight"] {
		s.restoreDeclared("font-weight")
	} else if val, ok := parent.Get("font-weight"); ok {
		s.Set("font-weight", val)
	}
	if declared["line-height"] {
		s.restoreDeclared("line-height")
	}
	s.fontSelector = fs
	applyFontAndLineHeight(s, parent)
}

// restoreDeclared writes back the value the element declared for property, to
// be computed again.
func (s *Style) restoreDeclared(property string) {
	if val, ok := s.Get(property); ok {
		s.Set(property, s.lengthForFont(property, val))
	}
}

// isPercentage is CSSPrimitiveValue::IsPercentage
// (core/css/css_primitive_value.cc:195-200 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :194-199 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) of a value: a <percentage>, or a
// math function whose category is one.
func isPercentage(value string) bool {
	stream := NewCSSParserTokenStream(value)
	return ConsumePercent(stream, ValueRangeAll) != nil && stream.AtEnd()
}

// convertFontSizeValue is StyleBuilderConverter::ConvertFontSize
// (core/css/resolver/style_builder_converter.cc:974-992 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :972-990 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and the
// StyleBuilderConverterBase::ConvertFontSize it ends in (:926-972, :924-970)
// for value, the font-size s declares below parent (nil: the initial style),
// whose size is parentSize. A keyword carries no size yet
// (updateSpecifiedSize gives it one); smaller and larger scale the parent's
// size; a percentage (isPercentage) is as absolute as the parent's size; any
// other value is absolute unless it is a font-relative length other than rem
// below a parent whose size is not absolute. A math function is clamped to
// font-size's non-negative range.
//
// `math` is the parent's size, as absolute as it is: MathScriptScaleFactor
// (:857-862, :855-860) is 1 between equal math-depths, and louis14 has no
// math-depth.
//
// It reports false for a value it cannot compute and for a negative size,
// which FontBuilder::SetSize ignores (font_builder.cc:273-290 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :272-289 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The size is capped at
// maximumAllowedFontSize, as SetSize caps it.
func convertFontSizeValue(s, parent *Style, value string, parentSize fontDescriptionSize) (fontDescriptionSize, bool) {
	v := trimCSSSpace(value)
	ident := asciiToLower(v)
	if keyword, ok := keywordSize(ident); ok {
		return fontDescriptionSize{keyword: keyword}, true
	}
	var size fontDescriptionSize
	switch {
	case ident == "math":
		size = parentSize
		size.keyword = 0
	case ident == "smaller":
		size = smallerSize(parentSize)
	case ident == "larger":
		size = largerSize(parentSize)
	case isPxLiteral(v):
		px, ok := ParseLength(v)
		if !ok {
			return size, false
		}
		size = fontDescriptionSize{value: px, isAbsolute: true}
	default:
		px, ok := computeLengthOrPercentage(v, fontSizeConversionData(s, parent))
		if !ok {
			return size, false
		}
		isMath := IsMathFunction(v)
		if isMath {
			px = math.Max(px, 0)
		}
		size = fontDescriptionSize{value: px, isAbsolute: parentSize.isAbsolute}
		if !size.isAbsolute && !isPercentage(v) {
			units := dimensionUnits(v)
			size.isAbsolute = isMath || len(units) != 1 || units[0] == "rem" || !isFontRelativeLength(units[0])
		}
	}
	if size.value < 0 {
		return size, false
	}
	size.value = math.Min(size.value, maximumAllowedFontSize)
	return size, true
}
