package css

import (
	"math"
	"slices"
	"strings"

	"github.com/go-text/typesetting/segmenter"
)

// Port of Blink's CounterStyle (core/css/counter_style.{h,cc} @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Line numbers below are
// counter_style.cc's at that commit unless another file is named.

// CounterStyleSystem is Blink's CounterStyleSystem (counter_style.h:21-40).
type CounterStyleSystem int

const (
	CounterStyleSystemCyclic CounterStyleSystem = iota
	CounterStyleSystemFixed
	CounterStyleSystemSymbolic
	CounterStyleSystemAlphabetic
	CounterStyleSystemNumeric
	CounterStyleSystemAdditive
	CounterStyleSystemHebrew
	CounterStyleSystemSimpChineseInformal
	CounterStyleSystemSimpChineseFormal
	CounterStyleSystemTradChineseInformal
	CounterStyleSystemTradChineseFormal
	CounterStyleSystemKoreanHangulFormal
	CounterStyleSystemKoreanHanjaInformal
	CounterStyleSystemKoreanHanjaFormal
	CounterStyleSystemLowerArmenian
	CounterStyleSystemUpperArmenian
	CounterStyleSystemEthiopicNumeric
	CounterStyleSystemUnresolvedExtends
)

// counterLengthLimit is kCounterLengthLimit (:50-54): representations
// longer than this use the fallback style. Blink counts UTF-16 code units;
// every limit check here counts symbols, as Blink's do.
const counterLengthLimit = 120

// counterStyleDecimal is keywords::kDecimal, the style every fallback ends at.
const counterStyleDecimal = "decimal"

// IsPredefinedSymbolMarkerName is IsPredefinedSymbolMarkerName
// (core/css/ua_counter_style_map.cc:16-26 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the names of the predefined
// symbolic counter styles, which no author rule can redefine.
func IsPredefinedSymbolMarkerName(name string) bool {
	switch ListStyleType(name) {
	case ListStyleTypeDisc, ListStyleTypeSquare, ListStyleTypeCircle,
		ListStyleTypeDisclosureOpen, ListStyleTypeDisclosureClosed:
		return true
	}
	return false
}

// CounterStyle is a valid counter style defined in a counter style map
// (counter_style.h:51-221). The speak-as members are accessibility-only and
// have no counterpart here.
type CounterStyle struct {
	rule *CounterStyleRule

	// system is the actual system, 'extends' resolved; it is
	// CounterStyleSystemUnresolvedExtends until then.
	system      CounterStyleSystem
	extendsName string

	fallbackName  string
	fallbackStyle *CounterStyle

	// symbols is 'symbols' for the non-additive systems, or the symbols of
	// 'additive-symbols', whose weights are additiveWeights.
	symbols         []string
	additiveWeights []int

	// rangeBounds is 'range'; empty means 'auto'.
	rangeBounds []CounterStyleRange

	prefix, suffix                 string
	negativePrefix, negativeSuffix string
	padSymbol                      string
	padLength                      int
	// firstSymbolValue is for the 'fixed' system only.
	firstSymbolValue int
}

// newCounterStyle is CounterStyle::Create and the constructor (:682-785):
// nil when the rule's symbols are invalid for its system.
func newCounterStyle(rule *CounterStyleRule) *CounterStyle {
	if !rule.hasValidSymbols() {
		return nil
	}
	cs := &CounterStyle{
		rule:             rule,
		system:           rule.System,
		extendsName:      rule.ExtendsName,
		fallbackName:     counterStyleDecimal,
		suffix:           DefaultCounterStyleSuffix,
		negativePrefix:   "-",
		firstSymbolValue: 1,
	}
	if rule.System == CounterStyleSystemFixed {
		cs.firstSymbolValue = rule.FirstSymbolValue
	}
	if rule.Fallback != "" {
		cs.fallbackName = rule.Fallback
	}
	switch {
	case !counterStyleSystemHasSymbols(cs.system):
	case cs.system == CounterStyleSystemAdditive:
		for _, as := range rule.AdditiveSymbols {
			cs.additiveWeights = append(cs.additiveWeights, as.Value)
			cs.symbols = append(cs.symbols, as.Symbol)
		}
	default:
		cs.symbols = rule.Symbols
	}
	if rule.Negative != nil {
		cs.negativePrefix, cs.negativeSuffix = rule.Negative.Prefix, rule.Negative.Suffix
	}
	if rule.Pad != nil {
		cs.padLength, cs.padSymbol = rule.Pad.Length, rule.Pad.Symbol
	}
	cs.rangeBounds = rule.Range
	if rule.Prefix != nil {
		cs.prefix = *rule.Prefix
	}
	if rule.Suffix != nil {
		cs.suffix = *rule.Suffix
	}
	return cs
}

// counterStyleSystemHasSymbols is HasSymbols (:64-87).
func counterStyleSystemHasSymbols(system CounterStyleSystem) bool {
	return system <= CounterStyleSystemAdditive
}

// Name is the style's name (CounterStyle::GetName).
func (cs *CounterStyle) Name() string { return cs.rule.Name }

// Prefix and Suffix are the style's 'prefix' and 'suffix'
// (CounterStyle::GetPrefix, GetSuffix).
func (cs *CounterStyle) Prefix() string { return cs.prefix }
func (cs *CounterStyle) Suffix() string { return cs.suffix }

// GenerateRepresentationWithPrefixAndSuffix is the marker text of a list
// item (counter_style.h:98-100).
func (cs *CounterStyle) GenerateRepresentationWithPrefixAndSuffix(value int) string {
	return cs.prefix + cs.GenerateRepresentation(value) + cs.suffix
}

// resolveExtends is CounterStyle::ResolveExtends (:787-835).
func (cs *CounterStyle) resolveExtends(extended *CounterStyle) {
	cs.system = extended.system
	if cs.system == CounterStyleSystemFixed {
		cs.firstSymbolValue = extended.firstSymbolValue
	}
	if cs.rule.Fallback == "" {
		cs.fallbackName = extended.fallbackName
		cs.fallbackStyle = nil
	}
	cs.symbols = extended.symbols
	if cs.system == CounterStyleSystemAdditive {
		cs.additiveWeights = extended.additiveWeights
	}
	if cs.rule.Negative == nil {
		cs.negativePrefix, cs.negativeSuffix = extended.negativePrefix, extended.negativeSuffix
	}
	if cs.rule.Pad == nil {
		cs.padLength, cs.padSymbol = extended.padLength, extended.padSymbol
	}
	if !cs.rule.HasRange {
		cs.rangeBounds = extended.rangeBounds
	}
	if cs.rule.Prefix == nil {
		cs.prefix = extended.prefix
	}
	if cs.rule.Suffix == nil {
		cs.suffix = extended.suffix
	}
}

// rangeContains is CounterStyle::RangeContains (:837-874).
func (cs *CounterStyle) rangeContains(value int) bool {
	if len(cs.rangeBounds) > 0 {
		return slices.ContainsFunc(cs.rangeBounds, func(r CounterStyleRange) bool {
			return value >= r.Lower && value <= r.Upper
		})
	}
	// 'range' value is auto
	switch cs.system {
	case CounterStyleSystemSymbolic, CounterStyleSystemAlphabetic, CounterStyleSystemEthiopicNumeric:
		return value >= 1
	case CounterStyleSystemAdditive:
		return value >= 0
	case CounterStyleSystemHebrew:
		return value >= 0 && value <= 999999
	case CounterStyleSystemLowerArmenian, CounterStyleSystemUpperArmenian:
		return value >= 1 && value <= 99999999
	}
	return true
}

// needsNegativeSign is CounterStyle::NeedsNegativeSign (:876-903).
func (cs *CounterStyle) needsNegativeSign(value int) bool {
	return value < 0 && cs.system != CounterStyleSystemCyclic && cs.system != CounterStyleSystemFixed
}

// generateFallbackRepresentation is
// CounterStyle::GenerateFallbackRepresentation (:905-913): it may recurse,
// and on entering a loop it uses 'decimal'. inFallback holds the styles
// whose is_in_fallback_ Blink has set, kept off the style so that the
// predefined styles, which every document shares, stay immutable.
func (cs *CounterStyle) generateFallbackRepresentation(value int, inFallback map[*CounterStyle]bool) string {
	if inFallback[cs] {
		return decimalCounterStyle().generateRepresentation(value, nil)
	}
	if inFallback == nil {
		inFallback = map[*CounterStyle]bool{}
	}
	inFallback[cs] = true
	return cs.fallbackStyle.generateRepresentation(value, inFallback)
}

// GenerateRepresentation generates a counter representation
// (CounterStyle::GenerateRepresentation, :915-949;
// https://drafts.csswg.org/css-counter-styles/#generate-a-counter).
//
// A counter value is a 32-bit int in Blink and a Go int in louis14, so the
// value is clamped here, where the algorithms rely on that range.
func (cs *CounterStyle) GenerateRepresentation(value int) string {
	return cs.generateRepresentation(max(math.MinInt32, min(math.MaxInt32, value)), nil)
}

func (cs *CounterStyle) generateRepresentation(value int, inFallback map[*CounterStyle]bool) string {
	if cs.padLength > counterLengthLimit {
		return cs.generateFallbackRepresentation(value, inFallback)
	}
	initial, ok := cs.generateInitialRepresentation(value)
	if !ok {
		return cs.generateFallbackRepresentation(value, inFallback)
	}
	negative := cs.needsNegativeSign(value)
	var result strings.Builder
	if negative {
		result.WriteString(cs.negativePrefix)
	}
	if cs.padLength > 0 {
		initialLength := numGraphemeClusters(initial)
		if negative {
			initialLength += numGraphemeClusters(cs.negativePrefix) + numGraphemeClusters(cs.negativeSuffix)
		}
		for i := initialLength; i < cs.padLength; i++ {
			result.WriteString(cs.padSymbol)
		}
	}
	result.WriteString(initial)
	if negative {
		result.WriteString(cs.negativeSuffix)
	}
	return result.String()
}

// generateInitialRepresentation is
// CounterStyle::GenerateInitialRepresentation (:951-1004); false is Blink's
// null string, for a value the style cannot represent.
func (cs *CounterStyle) generateInitialRepresentation(value int) (string, bool) {
	if !cs.rangeContains(value) {
		return "", false
	}
	absValue := value
	if absValue < 0 {
		absValue = -absValue
	}
	nonEmpty := func(s string) (string, bool) { return s, s != "" }
	switch cs.system {
	case CounterStyleSystemCyclic:
		return cs.indexesToString(cyclicAlgorithm(value, len(cs.symbols)))
	case CounterStyleSystemFixed:
		return cs.indexesToString(fixedAlgorithm(value, cs.firstSymbolValue, len(cs.symbols)))
	case CounterStyleSystemNumeric:
		return cs.indexesToString(numericAlgorithm(absValue, len(cs.symbols)))
	case CounterStyleSystemSymbolic:
		return cs.indexesToString(symbolicAlgorithm(absValue, len(cs.symbols)))
	case CounterStyleSystemAlphabetic:
		return cs.indexesToString(alphabeticAlgorithm(absValue, len(cs.symbols)))
	case CounterStyleSystemAdditive:
		return cs.indexesToString(additiveAlgorithm(absValue, cs.additiveWeights))
	case CounterStyleSystemHebrew:
		return nonEmpty(hebrewAlgorithm(absValue))
	case CounterStyleSystemSimpChineseInformal:
		return cjkIdeographicAlgorithm(absValue, &simpChineseInformalTable, cjkInformal), true
	case CounterStyleSystemSimpChineseFormal:
		return cjkIdeographicAlgorithm(absValue, &simpChineseFormalTable, cjkFormal), true
	case CounterStyleSystemTradChineseInformal:
		return cjkIdeographicAlgorithm(absValue, &tradChineseInformalTable, cjkInformal), true
	case CounterStyleSystemTradChineseFormal:
		return cjkIdeographicAlgorithm(absValue, &tradChineseFormalTable, cjkFormal), true
	case CounterStyleSystemKoreanHangulFormal:
		return cjkIdeographicAlgorithm(absValue, &koreanHangulFormalTable, cjkFormal), true
	case CounterStyleSystemKoreanHanjaInformal:
		return cjkIdeographicAlgorithm(absValue, &koreanHanjaInformalTable, cjkInformal), true
	case CounterStyleSystemKoreanHanjaFormal:
		return cjkIdeographicAlgorithm(absValue, &koreanHanjaFormalTable, cjkFormal), true
	case CounterStyleSystemLowerArmenian:
		return nonEmpty(armenianAlgorithm(absValue, false))
	case CounterStyleSystemUpperArmenian:
		return nonEmpty(armenianAlgorithm(absValue, true))
	case CounterStyleSystemEthiopicNumeric:
		return nonEmpty(ethiopicNumericAlgorithm(absValue))
	}
	return "", false
}

// indexesToString is CounterStyle::IndexesToString (:1006-1017): no index
// is no representation.
func (cs *CounterStyle) indexesToString(symbolIndexes []int) (string, bool) {
	if len(symbolIndexes) == 0 {
		return "", false
	}
	var result strings.Builder
	for _, index := range symbolIndexes {
		result.WriteString(cs.symbols[index])
	}
	return result.String(), true
}

// numGraphemeClusters is WTF's NumGraphemeClusters, which the 'pad'
// descriptor counts in (:927-932).
func numGraphemeClusters(s string) int {
	if len(s) <= 1 {
		return len(s)
	}
	var seg segmenter.Segmenter
	seg.InitWithString(s)
	n := 0
	for it := seg.GraphemeIterator(); it.Next(); {
		n++
	}
	return n
}

// cyclicAlgorithm is CyclicAlgorithm (:122-130;
// https://drafts.csswg.org/css-counter-styles/#cyclic-system).
func cyclicAlgorithm(value, numSymbols int) []int {
	value = value%numSymbols - 1
	if value < 0 {
		value += numSymbols
	}
	return []int{value}
}

// fixedAlgorithm is FixedAlgorithm (:133-141).
func fixedAlgorithm(value, firstSymbolValue, numSymbols int) []int {
	if value < firstSymbolValue || value-firstSymbolValue >= numSymbols {
		return nil
	}
	return []int{value - firstSymbolValue}
}

// symbolicAlgorithm is SymbolicAlgorithm (:144-155).
func symbolicAlgorithm(value, numSymbols int) []int {
	if value == 0 {
		return nil
	}
	index := (value - 1) % numSymbols
	repetitions := (value + numSymbols - 1) / numSymbols
	if repetitions > counterLengthLimit {
		return nil
	}
	return slices.Repeat([]int{index}, repetitions)
}

// alphabeticAlgorithm is AlphabeticAlgorithm (:158-174).
func alphabeticAlgorithm(value, numSymbols int) []int {
	var result []int
	for value != 0 {
		value--
		result = append(result, value%numSymbols)
		value /= numSymbols
	}
	slices.Reverse(result)
	return result
}

// numericAlgorithm is NumericAlgorithm (:177-193).
func numericAlgorithm(value, numSymbols int) []int {
	if value == 0 {
		return []int{0}
	}
	var result []int
	for value != 0 {
		result = append(result, value%numSymbols)
		value /= numSymbols
	}
	slices.Reverse(result)
	return result
}

// additiveAlgorithm is AdditiveAlgorithm (:196-222).
func additiveAlgorithm(value int, weights []int) []int {
	if value == 0 {
		if last := len(weights) - 1; weights[last] == 0 {
			return []int{last}
		}
		return nil
	}
	var result []int
	for index := 0; value != 0 && index < len(weights) && weights[index] != 0; index++ {
		if repetitions := value / weights[index]; repetitions != 0 {
			if len(result)+repetitions > counterLengthLimit {
				return nil
			}
			result = append(result, slices.Repeat([]int{index}, repetitions)...)
		}
		value %= weights[index]
	}
	if value != 0 {
		return nil
	}
	return result
}

// cjkLang and cjkStyle are CJKLang and CJKStyle (:224-226).
const (
	cjkChinese = 1
	cjkKorean  = 2
)

type cjkStyle int

const (
	cjkFormal cjkStyle = iota
	cjkInformal
)

// The indexes of a CJK table (AbstractCJKChar, :233-255): the language,
// three group markers of two code units each, three digit markers, then the
// ten digits.
const (
	cjkNoChar            = 0
	cjkLangIndex         = 0
	cjkSecondGroupMarker = 1
	cjkThirdGroupMarker  = 3
	cjkFourthGroupMarker = 5
	cjkSecondDigitMarker = 7
	cjkThirdDigitMarker  = 8
	cjkFourthDigitMarker = 9
	cjkDigit0            = 10
)

// The CJK tables (:373-429), in the CSS3 order.
var (
	simpChineseInformalTable = [21]rune{
		cjkChinese, 0x4E07, 0x0000, 0x4EBF, 0x0000, 0x4E07, 0x4EBF,
		0x5341, 0x767E, 0x5343, 0x96F6, 0x4E00, 0x4E8C, 0x4E09,
		0x56DB, 0x4E94, 0x516D, 0x4E03, 0x516B, 0x4E5D, 0x0000}
	simpChineseFormalTable = [21]rune{
		cjkChinese, 0x4E07, 0x0000, 0x4EBF, 0x0000, 0x4E07, 0x4EBF,
		0x62FE, 0x4F70, 0x4EDF, 0x96F6, 0x58F9, 0x8D30, 0x53C1,
		0x8086, 0x4F0D, 0x9646, 0x67D2, 0x634C, 0x7396, 0x0000}
	tradChineseInformalTable = [21]rune{
		cjkChinese, 0x842C, 0x0000, 0x5104, 0x0000, 0x5146, 0x0000,
		0x5341, 0x767E, 0x5343, 0x96F6, 0x4E00, 0x4E8C, 0x4E09,
		0x56DB, 0x4E94, 0x516D, 0x4E03, 0x516B, 0x4E5D, 0x0000}
	tradChineseFormalTable = [21]rune{
		cjkChinese, 0x842C, 0x0000, 0x5104, 0x0000, 0x5146, 0x0000,
		0x62FE, 0x4F70, 0x4EDF, 0x96F6, 0x58F9, 0x8CB3, 0x53C3,
		0x8086, 0x4F0D, 0x9678, 0x67D2, 0x634C, 0x7396, 0x0000}
	koreanHangulFormalTable = [21]rune{
		cjkKorean, 0xB9CC, 0x0000, 0xC5B5, 0x0000, 0xC870, 0x0000,
		0xC2ED, 0xBC31, 0xCC9C, 0xC601, 0xC77C, 0xC774, 0xC0BC,
		0xC0AC, 0xC624, 0xC721, 0xCE60, 0xD314, 0xAD6C, 0x0000}
	koreanHanjaInformalTable = [21]rune{
		cjkKorean, 0x842C, 0x0000, 0x5104, 0x0000, 0x5146, 0x0000,
		0x5341, 0x767E, 0x5343, 0x96F6, 0x4E00, 0x4E8C, 0x4E09,
		0x56DB, 0x4E94, 0x516D, 0x4E03, 0x516B, 0x4E5D, 0x0000}
	koreanHanjaFormalTable = [21]rune{
		cjkKorean, 0x842C, 0x0000, 0x5104, 0x0000, 0x5146, 0x0000,
		0x62FE, 0x767E, 0x4EDF, 0x96F6, 0x58F9, 0x8CB3, 0x53C3,
		0x56DB, 0x4E94, 0x516D, 0x4E03, 0x516B, 0x4E5D, 0x0000}
)

// cjkIdeographicAlgorithm is CJKIdeoGraphicAlgorithm (:230-371).
func cjkIdeographicAlgorithm(number int, table *[21]rune, style cjkStyle) string {
	if number == 0 {
		return string(table[cjkDigit0])
	}
	lang := table[cjkLangIndex]
	koreanInformal := lang == cjkKorean && style == cjkInformal

	const groupLength = 9 // 4 digits, 3 digit markers, group marker of size 2.
	const bufferLength = 4 * groupLength
	var buffer [bufferLength]int

	for i := 0; i < 4; i++ {
		groupValue := number % 10000
		number /= 10000

		// Process least-significant group first, but put it in the buffer last.
		group := buffer[(3-i)*groupLength:]

		if groupValue != 0 && i != 0 {
			group[8] = cjkSecondGroupMarker + i
			group[7] = cjkSecondGroupMarker - 1 + i
		}

		// Put in the four digits and digit markers for any non-zero digits.
		digitValue := groupValue % 10
		trailingZero := lang == cjkChinese && digitValue == 0
		if digitValue != 0 {
			if dropOne := koreanInformal && digitValue == 1 && i > 0; !dropOne {
				group[6] = cjkDigit0 + digitValue
			}
		}
		// place puts the digit of one of the three upper places and its
		// marker, as the three blocks at :287-321 do; the thousands place
		// does not update trailingZero.
		place := func(digitValue, digitIndex, marker int, updateTrailingZero bool) {
			dropOne := koreanInformal && digitValue == 1
			if (digitValue != 0 && !dropOne) || (digitValue == 0 && !trailingZero) {
				group[digitIndex] = cjkDigit0 + digitValue
			}
			if updateTrailingZero {
				trailingZero = trailingZero && digitValue == 0
			}
			if digitValue != 0 {
				group[digitIndex+1] = marker
			}
		}
		if number != 0 || groupValue > 9 {
			place((groupValue/10)%10, 4, cjkSecondDigitMarker, true)
		}
		if number != 0 || groupValue > 99 {
			place((groupValue/100)%10, 2, cjkThirdDigitMarker, true)
		}
		if number != 0 || groupValue > 999 {
			place(groupValue/1000, 0, cjkFourthDigitMarker, false)
		}

		if trailingZero && i > 0 {
			group[6] = group[7]
			group[7] = group[8]
			group[8] = cjkDigit0
		}

		// Remove the tens digit, but leave the marker, for any group that has
		// a value of less than 20.
		if lang == cjkChinese && style == cjkInformal && groupValue < 20 {
			group[4] = cjkNoChar
		}

		if number == 0 {
			break
		}
	}

	// Convert into characters, omitting consecutive runs of Digit0 and
	// any trailing Digit0.
	var characters []rune
	last := cjkNoChar
	for _, a := range buffer {
		if a == cjkNoChar {
			continue
		}
		if a != cjkDigit0 || (lang == cjkChinese && last != cjkDigit0) {
			if newChar := table[a]; newChar != cjkNoChar {
				characters = append(characters, newChar)
				if lang == cjkKorean && (a == cjkSecondGroupMarker || a == cjkThirdGroupMarker || a == cjkFourthGroupMarker) {
					characters = append(characters, ' ')
				}
			}
		}
		last = a
	}
	if (lang == cjkChinese && last == cjkDigit0) || characters[len(characters)-1] == ' ' {
		characters = characters[:len(characters)-1]
	}
	return string(characters)
}

// hebrewAlgorithmUnder1000 is HebrewAlgorithmUnder1000 (:431-460).
func hebrewAlgorithmUnder1000(number int) string {
	var letters []rune
	for i := 0; i < number/400; i++ {
		letters = append(letters, 1511+3)
	}
	number %= 400
	if hundreds := number / 100; hundreds != 0 {
		letters = append(letters, rune(1511+hundreds-1))
	}
	number %= 100
	if number == 15 || number == 16 {
		letters = append(letters, 1487+9, rune(1487+number-9))
	} else {
		if tens := number / 10; tens != 0 {
			hebrewTens := [9]rune{1497, 1499, 1500, 1502, 1504, 1505, 1506, 1508, 1510}
			letters = append(letters, hebrewTens[tens-1])
		}
		if ones := number % 10; ones != 0 {
			letters = append(letters, rune(1487+ones))
		}
	}
	return string(letters)
}

// hebrewAlgorithm is HebrewAlgorithm (:462-481); "" is Blink's null string.
func hebrewAlgorithm(number int) string {
	switch {
	case number > 999999:
		return ""
	case number == 0:
		return "\u05D0\u05E4\u05E1"
	case number <= 999:
		return hebrewAlgorithmUnder1000(number)
	}
	const hebrewPunctuationGeresh = "\u05F3"
	return hebrewAlgorithmUnder1000(number/1000) + hebrewPunctuationGeresh + hebrewAlgorithmUnder1000(number%1000)
}

// armenianAlgorithmUnder10000 is ArmenianAlgorithmUnder10000 (:483-528).
func armenianAlgorithmUnder10000(number int, upper, addCircumflex bool) string {
	var letters []rune
	lowerOffset := 0x0030
	if upper {
		lowerOffset = 0
	}
	add := func(letter int) {
		letters = append(letters, rune(letter))
		if addCircumflex {
			letters = append(letters, 0x0302)
		}
	}
	if thousands := number / 1000; thousands == 7 {
		add(0x0552 + lowerOffset)
	} else if thousands != 0 {
		add(0x054C - 1 + lowerOffset + thousands)
	}
	if hundreds := (number / 100) % 10; hundreds != 0 {
		add(0x0543 - 1 + lowerOffset + hundreds)
	}
	if tens := (number / 10) % 10; tens != 0 {
		add(0x053A - 1 + lowerOffset + tens)
	}
	if ones := number % 10; ones != 0 {
		add(0x531 - 1 + lowerOffset + ones)
	}
	return string(letters)
}

// armenianAlgorithm is ArmenianAlgorithm (:530-536); "" is Blink's null
// string.
func armenianAlgorithm(number int, upper bool) string {
	if number == 0 || number > 99999999 {
		return ""
	}
	return armenianAlgorithmUnder10000(number/10000, upper, true) +
		armenianAlgorithmUnder10000(number%10000, upper, false)
}

// ethiopicNumericAlgorithm is EthiopicNumericAlgorithm (:539-584;
// https://drafts.csswg.org/css-counter-styles-3/#ethiopic-numeric-counter-style);
// "" is Blink's null string.
func ethiopicNumericAlgorithm(value int) string {
	// Ethiopic characters for 1-9, and for 10, 20, ..., 90.
	units := [9]rune{0x1369, 0x136A, 0x136B, 0x136C, 0x136D, 0x136E, 0x136F, 0x1370, 0x1371}
	tens := [9]rune{0x1372, 0x1373, 0x1374, 0x1375, 0x1376, 0x1377, 0x1378, 0x1379, 0x137A}
	const ethiopicNumberHundred, ethiopicNumberTenThousand = 0x137B, 0x137C
	if value == 0 {
		return ""
	}
	if value < 10 {
		return string(units[value-1])
	}

	// Generate characters in the reversed ordering
	var result []rune
	for oddGroup := false; value != 0; oddGroup = !oddGroup {
		groupValue := value % 100
		value /= 100
		if !oddGroup {
			// This adds an extra character for group 0. We'll remove it in the end.
			result = append(result, ethiopicNumberTenThousand)
		} else if groupValue != 0 {
			result = append(result, ethiopicNumberHundred)
		}
		mostSignificantGroup := value == 0
		removeDigits := groupValue == 0 || (groupValue == 1 && (mostSignificantGroup || oddGroup))
		if !removeDigits {
			if unit := groupValue % 10; unit != 0 {
				result = append(result, units[unit-1])
			}
			if ten := groupValue / 10; ten != 0 {
				result = append(result, tens[ten-1])
			}
		}
	}
	slices.Reverse(result)
	// Remove the extra character from group 0
	return string(result[:len(result)-1])
}
