package text

import (
	"slices"
	"strings"
	"unicode/utf8"

	"louis14/pkg/css"

	"mazarin/textshape"

	"github.com/go-text/typesetting/language"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/ @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159) unless another commit
// is named.
//
// Offsets are UTF-8 bytes of the text here and UTF-16 units in Blink, where
// each character that matters here is one unit.

// HanKerningCharType is a character's class in the collapsing of full-width
// punctuation, https://drafts.csswg.org/css-text-4/#text-spacing-classes
// (HanKerningCharType, text/han_kerning_char_type.h:17).
type HanKerningCharType uint8

const (
	HanKerningOther HanKerningCharType = iota
	HanKerningOpen
	HanKerningClose
	HanKerningMiddle
	// Opening and closing punctuation that is not full-width.
	HanKerningOpenNarrow
	HanKerningCloseNarrow
	// The font makes these one of the types above
	// (hanKerningFontData.getCharType).
	HanKerningDot
	HanKerningColon
	HanKerningSemicolon
	HanKerningOpenQuote
	HanKerningCloseQuote
	// hanKerningInvalid is not a character's type: it marks one that is not
	// known (HanKerning.charTypes).
	hanKerningInvalid
)

// HanKerning finds the full-width punctuation of a segment of text that
// text-spacing-trim sets at half its width: inside pairs such as ）（, and at
// the edges of a line where the caller says so. A font's feature chws does the
// same for the pairs inside a run of it. HanKerning also does those at the
// edges of a run, and all of them in a font that has only halt, the half
// widths (HanKerning, fonts/shaping/han_kerning.h:46). In vertical text the
// features are vchw and vhal.
//
// Not ported: DidShapeSegment, ApplyKerning and changed_indexes_, behind the
// flag TextSpacingTrimFallback2, which Chrome does not turn on
// (runtime_enabled_features.json5:7019), and the exception for the font Yu
// Gothic UI on Windows (fonts/shaping/han_kerning.cc:412). The flag
// TextSpacingTrimFallbackChws is on in Chrome (runtime_enabled_features.
// json5:7025), so chws counts after a font fallback too (:281).
type HanKerning struct {
	text                     string
	mayApply                 bool
	segmentStart, segmentEnd int
	unsafeToBreakBefore      []int

	// What the last call of AppendFontFeatures looked at, for
	// PrepareFallback.
	lastStart, lastEnd             int
	isStartPrevUsed, isEndNextUsed bool
	lastFontData                   *hanKerningFontData
	// charTypes has the types PrepareFallback found, each at the offset of
	// its character's first byte, and hanKerningInvalid elsewhere. It is empty
	// until then.
	charTypes []HanKerningCharType
}

// NewHanKerning returns the kerning of the segment of text from start to end
// (HanKerning::HanKerning, fonts/shaping/han_kerning.h:57). All text comes here,
// so this is small enough to be inlined, which keeps the HanKerning off the heap.
func NewHanKerning(text string, start, end int, trim css.TextSpacingTrim) *HanKerning {
	return &HanKerning{text: text, segmentStart: start, segmentEnd: end, mayApply: mayApplyToSegment(text, start, end, trim)}
}

func mayApplyToSegment(text string, start, end int, trim css.TextSpacingTrim) bool {
	return trim != css.TextSpacingTrimSpaceAll && HanKerningMayApply(text[start:end])
}

// MayApply reports whether there may be something to kern in the segment. If
// not, AppendFontFeatures is not to be called.
func (k *HanKerning) MayApply() bool { return k.mayApply }

// HanKerningMayApply is a quick check whether text may have a character that
// can be set at half its width (HanKerning::MayApply, fonts/shaping/
// han_kerning.h:152).
func HanKerningMayApply(text string) bool {
	// All text comes here, and most of it has only characters before U+2018,
	// which start with lower bytes than its 0xE2: those need no decoding.
	for i := range len(text) {
		if text[i] < 0xE2 {
			continue
		}
		return strings.ContainsFunc(text[i:], maybeHanKerningOpenOrCloseFast)
	}
	return false
}

// UnsafeToBreakBefore returns the offsets before which the text cannot be
// broken without shaping it again, for ShapeResult.AddUnsafeToBreak: those the
// calls of AppendFontFeatures found since ClearUnsafeToBreakBefore, in the
// order of the calls and ascending within one.
func (k *HanKerning) UnsafeToBreakBefore() []int { return k.unsafeToBreakBefore }

// ClearUnsafeToBreakBefore empties UnsafeToBreakBefore. The slice that
// returned is used again.
func (k *HanKerning) ClearUnsafeToBreakBefore() { k.unsafeToBreakBefore = k.unsafeToBreakBefore[:0] }

// HanKerningOptions is HanKerning::Options (fonts/shaping/han_kerning.h:50).
// Blink's is_horizontal is true by default: here the caller has to set it.
type HanKerningOptions struct {
	IsHorizontal bool
	// IsLineStart: the stretch starts a line, so that the character before it
	// does not count.
	IsLineStart bool
	// ApplyStart and ApplyEnd halve the first and the last character of the
	// stretch, whatever they are.
	ApplyStart, ApplyEnd bool
}

// FontFeatureRange is a font feature with its value for a part of the text
// (FontFeatureRange, fonts/shaping/font_features.h:47 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Start and End are byte
// offsets of the whole text. textshape.FontFeature has them as characters of
// the text that is handed to the shaper, which may be a part of the whole one.
type FontFeatureRange struct {
	Tag        [4]byte
	Value      uint32
	Start, End int
}

// exclusiveFeatures are the features that change the widths chws, or vchw,
// changes and that a font is not to apply together with it
// (ExclusiveFeatures, fonts/shaping/han_kerning.cc:23).
var exclusiveFeatures = [][4]byte{
	{'h', 'a', 'l', 't'}, {'h', 'w', 'i', 'd'}, {'p', 'a', 'l', 't'}, {'p', 'w', 'i', 'd'}, {'q', 'w', 'i', 'd'},
	{'t', 'w', 'i', 'd'}, {'v', 'a', 'l', 't'}, {'v', 'h', 'a', 'l'}, {'v', 'p', 'a', 'l'},
}

// AppendFontFeatures returns the features that kern the stretch of the segment
// from start to end when it is shaped in font: halt, or vhal in vertical text,
// for each character to set at half its width. own is the features the text has
// already. The features are for this stretch only, and only the ones to add,
// where Blink appends them to own. They may be none; it is false if the stretch
// is not to be kerned at all, with nothing for PrepareFallback to keep. With
// ApplyEnd the last character may have its feature twice, as in Blink
// (HanKerning::AppendFontFeatures, fonts/shaping/han_kerning.cc:221).
func (k *HanKerning) AppendFontFeatures(start, end int, font simpleFontData, locale string, options HanKerningOptions, own []textshape.FontFeature) ([]FontFeatureRange, bool) {
	if (start != k.segmentStart || end != k.segmentEnd) && !HanKerningMayApply(k.text[start:end]) {
		return nil, false
	}
	data := font.HanKerningData(locale, options.IsHorizontal)
	if !data.hasAlternateSpacing {
		return nil, false
	}
	if slices.ContainsFunc(own, func(f textshape.FontFeature) bool {
		return f.Value != 0 && slices.Contains(exclusiveFeatures, f.Tag)
	}) {
		return nil, false
	}

	k.lastStart, k.lastEnd = start, end
	k.isStartPrevUsed, k.isEndNextUsed = false, false
	k.lastFontData = data

	tag := alternateSpacingFeature(options.IsHorizontal)
	var features []FontFeatureRange
	halve := func(offset int) {
		features = append(features, FontFeatureRange{Tag: tag, Value: 1, Start: offset, End: k.next(offset)})
	}
	unsafeToBreakBefore := func(offset int) { k.unsafeToBreakBefore = append(k.unsafeToBreakBefore, offset) }

	// The first character.
	lastType := k.getCharType(start, data)
	if options.ApplyStart {
		halve(start)
		unsafeToBreakBefore(start)
	} else if start > 0 && !options.IsLineStart {
		k.isStartPrevUsed = true
		if shouldKern(lastType, k.getCachedCharType(k.previous(start), data)) {
			halve(start)
			unsafeToBreakBefore(start)
		}
	}

	// The pairs inside the stretch, unless the font's chws does them.
	last := k.previous(end)
	if data.hasContextualSpacing {
		lastType = data.getCharType(characterAt(k.text, last))
	} else {
		for previous, i := start, k.next(start); i < end; previous, i = i, k.next(i) {
			charType := k.getCharType(i, data)
			if shouldKernLast(charType, lastType) {
				halve(previous)
				unsafeToBreakBefore(i)
			} else if shouldKern(charType, lastType) {
				halve(i)
				unsafeToBreakBefore(i)
			}
			lastType = charType
		}
	}

	// The last character.
	if options.ApplyEnd {
		halve(last)
	} else if end < len(k.text) {
		k.isEndNextUsed = true
		var charType HanKerningCharType
		if data.hasContextualSpacing {
			charType = data.getCharType(characterAt(k.text, end))
		} else {
			charType = k.getCachedCharType(end, data)
		}
		if shouldKernLast(charType, lastType) {
			halve(last)
		}
	}
	return features, true
}

// PrepareFallback keeps the types that the font of the last call of
// AppendFontFeatures gives the characters it looked at. It is called when that
// font lacks glyphs for some of them: the next font shapes only these, and the
// characters beside them have their types from the font that does have them
// (HanKerning::PrepareFallback, fonts/shaping/han_kerning.cc:339).
func (k *HanKerning) PrepareFallback() {
	if k.charTypes == nil {
		k.charTypes = slices.Repeat([]HanKerningCharType{hanKerningInvalid}, len(k.text))
	}
	start, end := k.lastStart, k.lastEnd
	if previous := k.previous(start); k.isStartPrevUsed && k.charTypes[previous] == hanKerningInvalid {
		start = previous
	}
	if k.isEndNextUsed && k.charTypes[end] == hanKerningInvalid {
		end = k.next(end)
	}
	for i, c := range k.text[start:end] {
		k.charTypes[start+i] = k.lastFontData.getCharType(c)
	}
}

// getCharType returns the type of the character at offset in the font of data,
// and keeps it for the stretches beside it if PrepareFallback was called
// (HanKerning::GetCharType with Priority::kText, fonts/shaping/
// han_kerning.cc:209, and GetCharTypeWithCache, :170).
func (k *HanKerning) getCharType(offset int, data *hanKerningFontData) HanKerningCharType {
	charType := data.getCharType(characterAt(k.text, offset))
	if k.charTypes != nil {
		k.charTypes[offset] = charType
	}
	return charType
}

// getCachedCharType is getCharType for a character outside the stretch: the
// type that is kept goes before the one in the font of data
// (Priority::kCache).
func (k *HanKerning) getCachedCharType(offset int, data *hanKerningFontData) HanKerningCharType {
	if k.charTypes != nil && k.charTypes[offset] != hanKerningInvalid {
		return k.charTypes[offset]
	}
	return k.getCharType(offset, data)
}

// next returns the offset of the character after the one at offset.
func (k *HanKerning) next(offset int) int {
	_, size := utf8.DecodeRuneInString(k.text[offset:])
	return offset + size
}

// previous returns the offset of the character that ends at offset.
func (k *HanKerning) previous(offset int) int {
	_, start := characterBefore(k.text, offset)
	return start
}

// shouldKern reports whether a character of type charType is halved after one
// of type last (HanKerning::ShouldKern, fonts/shaping/han_kerning.h:164).
func shouldKern(charType, last HanKerningCharType) bool {
	return charType == HanKerningOpen &&
		(last == HanKerningOpen || last == HanKerningMiddle || last == HanKerningClose || last == HanKerningOpenNarrow)
}

// shouldKernLast reports whether a character of type last is halved before one
// of type charType (HanKerning::ShouldKernLast, fonts/shaping/
// han_kerning.h:170).
func shouldKernLast(charType, last HanKerningCharType) bool {
	return last == HanKerningClose &&
		(charType == HanKerningClose || charType == HanKerningMiddle || charType == HanKerningCloseNarrow)
}

// hanKerningFontData is what HanKerning has to know of a font, for a language
// and a direction of the line (HanKerning::FontData, fonts/shaping/
// han_kerning.h:90). simpleFontData.HanKerningData keeps it.
type hanKerningFontData struct {
	// hasAlternateSpacing: the font has halt, or vhal in vertical text.
	// Without it nothing is kerned.
	hasAlternateSpacing bool
	// hasContextualSpacing: it also has chws, or vchw.
	hasContextualSpacing bool
	// isQuoteFullwidth: the quotes are full-width, as Chinese fonts have them;
	// in Japanese ones they are proportional.
	isQuoteFullwidth bool
	// The types of 、。，．, of ： and of ；. Fonts put the ink of these on
	// the left or in the middle, by language and direction.
	typeForDot, typeForColon, typeForSemicolon HanKerningCharType
}

// getCharType returns the type of c in the font: none of those that depend on
// it (HanKerning::GetCharType, fonts/shaping/han_kerning.cc:142).
func (data *hanKerningFontData) getCharType(c rune) HanKerningCharType {
	switch charType := GetHanKerningCharType(c); charType {
	case HanKerningDot:
		return data.typeForDot
	case HanKerningColon:
		return data.typeForColon
	case HanKerningSemicolon:
		return data.typeForSemicolon
	case HanKerningOpenQuote:
		if data.isQuoteFullwidth {
			return HanKerningOpen
		}
		return HanKerningOpenNarrow
	case HanKerningCloseQuote:
		if data.isQuoteFullwidth {
			return HanKerningClose
		}
		return HanKerningCloseNarrow
	default:
		return charType
	}
}

// hanKerningProbe is the characters whose types depend on the font: the dots,
// the colon, the semicolon, the opening and the closing quotes (kChars,
// fonts/shaping/han_kerning.cc:434).
const hanKerningProbe = "\u3001\u3002\uFF0C\uFF0E" + "\uFF1A" + "\uFF1B" + "\u201C\u2018" + "\u201D\u2019"

// hanScripts has the script to shape with for each script of GetScriptForHan,
// as IcuScriptToHbScript gives it (fonts/shaping/harfbuzz_shaper.cc:278): the
// same for both kinds of Chinese. The Japanese one is not the Hiragana that
// openTypeScript makes of it for text. OpenType has no script of that name, so
// that the font's default one is used.
var hanScripts = map[string]language.Script{
	ScriptKatakanaOrHiragana: language.Katakana_Or_Hiragana,
	ScriptHangul:             language.Hangul,
	ScriptSimplifiedHan:      language.Han,
	ScriptTraditionalHan:     language.Han,
}

// alternateSpacingFeature is the feature that sets a full-width glyph at half
// its width.
func alternateSpacingFeature(isHorizontal bool) [4]byte {
	if isHorizontal {
		return [4]byte{'h', 'a', 'l', 't'}
	}
	return [4]byte{'v', 'h', 'a', 'l'}
}

// contextualSpacingFeature is the feature with which a font sets full-width
// punctuation next to each other at half its width itself.
func contextualSpacingFeature(isHorizontal bool) [4]byte {
	if isHorizontal {
		return [4]byte{'c', 'h', 'w', 's'}
	}
	return [4]byte{'v', 'c', 'h', 'w'}
}

// newHanKerningFontData reads the data from the font: false if it is not open
// in the layout. The characters are shaped, as their glyphs depend on the
// language and the direction (HanKerning::FontData::FontData, fonts/shaping/
// han_kerning.cc:400).
func newHanKerningFontData(font simpleFontData, locale string, isHorizontal bool) (data hanKerningFontData, ok bool) {
	fontPath, size := font.platformData.fontPath, font.platformData.size
	m := openFont(fontPath, size)
	// openFont may still have the ID of the layout before (SetTextLayout).
	if m.FontID < 0 || getLayout().CachedFontMetrics(m.FontID) != m {
		return data, false
	}
	shaper := uprightVerticalGlyphShaper
	if isHorizontal {
		shaper = horizontalGlyphShaper
	}
	// Whether the table has the feature, for any script
	// (OpenTypeFeatures::OpenTypeFeatures, fonts/opentype/
	// open_type_features.cc:14).
	hasFeature := func(tag [4]byte) bool {
		return getLayout().HasFeature(m.FontID, textshape.GPOS, tag, 0, [4]byte{})
	}
	if !hasFeature(alternateSpacingFeature(isHorizontal)) {
		return data, true
	}
	data.hasContextualSpacing = hasFeature(contextualSpacingFeature(isHorizontal))

	shaped, ok := shaper(size, nil).shapeItem(fontPath, textshape.ShapingParams{
		Text: hanKerningProbe, ExplicitDirection: true,
		Script: textshape.Script(hanScripts[GetScriptForHan(locale)]), Language: locale,
	})
	if !ok {
		return data, false
	}
	// Each character has to have one glyph, even if that is .notdef.
	if len(shaped) != utf8.RuneCountInString(hanKerningProbe) {
		return data, true
	}
	scale := font.openedScale()
	glyphs := make([]hanKerningGlyph, len(shaped))
	for i, g := range shaped {
		if g.CharacterIndex != i {
			return data, true
		}
		bounds := font.BoundsForGlyph(Glyph(g.Glyph))
		start, length, advance := bounds.Y+g.OffsetY, bounds.Height, g.Advance
		if isHorizontal {
			start, length = bounds.X+g.OffsetX*scale, bounds.Width
			advance = font.horizontalAdvance(g)
		}
		glyphs[i] = hanKerningGlyph{glyph: Glyph(g.Glyph), advance: advance, start: start, end: start + length}
	}
	data.hasAlternateSpacing = true
	data.typeForDot = hanKerningCharTypeFromBounds(glyphs[:4])
	data.typeForColon = hanKerningCharTypeFromBounds(glyphs[4:5])
	data.typeForSemicolon = hanKerningCharTypeFromBounds(glyphs[5:6])
	data.isQuoteFullwidth = hanKerningCharTypeFromBounds(glyphs[6:8]) == HanKerningOpen &&
		hanKerningCharTypeFromBounds(glyphs[8:]) == HanKerningClose
	return data, true
}

// hanKerningGlyph is a glyph with its advance and the ends of its box along
// the line, from where the glyph is painted.
type hanKerningGlyph struct {
	glyph               Glyph
	advance, start, end float64
}

// hanKerningCharTypeFromBounds returns the type of the characters that glyphs
// belong to, by which half of its advance each leaves free. It is
// HanKerningOther if they differ in that or in their advances. Glyphs the font
// lacks do not count (CharTypeFromBounds, fonts/shaping/han_kerning.cc:88).
func hanKerningCharTypeFromBounds(glyphs []hanKerningGlyph) HanKerningCharType {
	found := false
	var advance float64
	charType := HanKerningOther
	for _, g := range glyphs {
		if g.glyph == 0 {
			continue
		}
		if !found {
			found, advance, charType = true, g.advance, g.charType()
		} else if g.advance != advance || g.charType() != charType {
			return HanKerningOther
		}
	}
	return charType
}

// charType is hanKerningCharTypeFromBounds for one glyph (CharTypeFromBounds,
// fonts/shaping/han_kerning.cc:48).
func (g hanKerningGlyph) charType() HanKerningCharType {
	half := g.advance / 2
	switch {
	case g.end <= half:
		return HanKerningClose
	case g.start >= half:
		return HanKerningOpen
	case g.end-g.start <= half && g.start >= half/2:
		return HanKerningMiddle
	}
	return HanKerningOther
}
