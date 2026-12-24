package css

import "slices"

// The font-size keywords: Blink's FontSizeFunctions
// (core/css/font_size_functions.h, .cc; the lines cited here are the same @
// feb46ee808abee961e9321277b70b55697d3f8ad and @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).

const (
	// defaultFixedFontSize is Settings::GetDefaultFixedFontSize, the medium
	// size of the generic monospace family, beside initialFontSize, the
	// medium of every other family
	// (third_party/blink/public/common/web_preferences/web_preferences.h:59-60
	// @ feb46ee808abee961e9321277b70b55697d3f8ad and @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	defaultFixedFontSize = 13.0
	// fontSizeTableMin is kFontSizeTableMin (font_size_functions.cc:45), the
	// medium size of strictFontSizeTable's first row.
	fontSizeTableMin = 9
	// initialKeywordSize is FontSizeFunctions::InitialKeywordSize
	// (font_size_functions.h:74-75): the keyword size of medium.
	initialKeywordSize = 4
)

// fontSizeKeywords are the absolute-size keywords in the order of their
// keyword sizes, 1 to 8 (FontSizeFunctions::KeywordSize,
// font_size_functions.h:57-66).
var fontSizeKeywords = [...]string{"xx-small", "x-small", "small", "medium", "large", "x-large", "xx-large", "xxx-large"}

// strictFontSizeTable is kStrictFontSizeTable (font_size_functions.cc:71-80):
// the px size of each keyword, one row per medium size from fontSizeTableMin
// to 16. louis14 tracks no document quirks mode (the parser drops the
// DOCTYPE), so kQuirksFontSizeTable (:55-64) is not ported.
var strictFontSizeTable = [...][len(fontSizeKeywords)]float64{
	{9, 9, 9, 9, 11, 14, 18, 27},
	{9, 9, 9, 10, 12, 15, 20, 30},
	{9, 9, 10, 11, 13, 17, 22, 33},
	{9, 9, 10, 12, 14, 18, 24, 36},
	{9, 10, 12, 13, 16, 20, 26, 39}, // fixed font default (13)
	{9, 10, 12, 14, 17, 21, 28, 42},
	{9, 10, 13, 15, 18, 23, 30, 45},
	{9, 10, 13, 16, 18, 24, 32, 48}, // proportional font default (16)
}

// keywordSize is FontSizeFunctions::KeywordSize with IsValidValueID
// (font_size_functions.h:57-72): 1 (xx-small) to 8 (xxx-large) for an
// absolute-size keyword, lower-cased, and whether value is one.
// -webkit-xxx-large is xxx-large.
func keywordSize(value string) (uint8, bool) {
	if value == "-webkit-xxx-large" {
		value = "xxx-large"
	}
	i := slices.Index(fontSizeKeywords[:], value)
	return uint8(i + 1), i >= 0
}

// fontSizeForKeyword is FontSizeFunctions::FontSizeForKeyword
// (font_size_functions.cc:221-243) in standards mode: the px size of a keyword
// size (1 to 8) at the medium size of the family's kind, which picks the row
// (RowFromMediumFontSizeInRange, :91-110). Both medium sizes are constants
// inside the table, so the scale factors for a medium size outside it
// (kFontSizeFactors, :88-89) have no caller and are not ported.
func fontSizeForKeyword(keyword uint8, isMonospace bool) float64 {
	row := initialFontSize - fontSizeTableMin
	if isMonospace {
		row = defaultFixedFontSize - fontSizeTableMin
	}
	return strictFontSizeTable[int(row)][keyword-1]
}
