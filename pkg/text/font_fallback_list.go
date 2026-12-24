package text

import (
	"louis14/pkg/css"
	"louis14/pkg/text/fontselection"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// FontDataForRangeSet is a font with the set of characters it may be used
// for: Blink's FontDataForRangeSet (font_data_for_range_set.h:39-78). The
// font path stands in for the SimpleFontData, "" for none; nil ranges are
// the entire range.
type FontDataForRangeSet struct {
	fontPath string
	ranges   []css.UnicodeRange
}

// FontPath is the path of the font, "" when there is none.
func (f FontDataForRangeSet) FontPath() string { return f.fontPath }

// HasFontData reports whether there is a font (:62).
func (f FontDataForRangeSet) HasFontData() bool { return f.fontPath != "" }

// Contains reports whether the font may be used for c (:55-57).
func (f FontDataForRangeSet) Contains(c rune) bool { return css.CoversCodepoint(f.ranges, c) }

// IsEntireRange reports whether the font may be used for every character
// (:58-60).
func (f FontDataForRangeSet) IsEntireRange() bool { return len(f.ranges) == 0 }

// fontData is one entry of a FontFallbackList: Blink's FontData, either a
// SimpleFontData (one face for the entire range) or the SegmentedFontData
// of an @font-face family (its faces, each with a unicode-range).
type fontData struct {
	faces     []FontDataForRangeSet
	segmented bool
}

func simpleFontDataOf(fontPath string) *fontData {
	return &fontData{faces: []FontDataForRangeSet{{fontPath: fontPath}}}
}

// FontDataForCharacter is the first face containing c, the first face when
// none does (SegmentedFontData::FontDataForCharacter,
// segmented_font_data.cc:33-40).
func (d *fontData) FontDataForCharacter(c rune) string {
	for _, face := range d.faces {
		if face.Contains(c) {
			return face.fontPath
		}
	}
	return d.faces[0].fontPath
}

// ContainsCharacter reports whether a face contains c
// (SegmentedFontData::ContainsCharacter, segmented_font_data.cc:42-49).
func (d *fontData) ContainsCharacter(c rune) bool {
	for _, face := range d.faces {
		if face.Contains(c) {
			return true
		}
	}
	return false
}

// kCAllFamiliesScanned is FontFallbackList::family_index_ once every family
// of font-family was looked at (font_fallback_list.cc:179).
const kCAllFamiliesScanned = -1

// FontFallbackList is the list of fonts of one font-family value, found one
// family at a time as they are asked for: Blink's FontFallbackList
// (font_fallback_list.{h,cc}). Finding a font here opens nothing; a font is
// opened when the shaper is handed it.
//
// The fields from families to synthStyle stand in for the FontDescription
// and the FontSelector Blink passes in.
type FontFallbackList struct {
	fc       FontConfig
	families []string
	// genericFamily is FontDescription::GenericFamily (genericFamilyOf).
	genericFamily genericFamilyType
	request       fontselection.FontSelectionRequest
	ahem          bool
	synthBold     bool
	synthStyle    css.FontSynthesisStyleValue

	fontList    []*fontData
	familyIndex int
	// declaredFamily records that a family scanned so far was named by an
	// @font-face rule (see getFontData).
	declaredFamily bool
}

func (fc FontConfig) newFontFallbackList(family string, request fontselection.FontSelectionRequest, ahem, synthBold bool, synthStyle css.FontSynthesisStyleValue) *FontFallbackList {
	entries := css.SplitTopLevelCommas(family)
	return &FontFallbackList{
		fc: fc, families: fontFamiliesOf(entries), genericFamily: genericFamilyOf(entries), request: request,
		ahem: ahem, synthBold: synthBold, synthStyle: synthStyle,
	}
}

// FontDataAt returns the font at realizedFontIndex of the list, nil past
// its end (FontFallbackList::FontDataAt, font_fallback_list.cc:197-224).
func (l *FontFallbackList) FontDataAt(realizedFontIndex int) *fontData {
	if realizedFontIndex < len(l.fontList) {
		return l.fontList[realizedFontIndex]
	}
	if l.familyIndex == kCAllFamiliesScanned {
		return nil
	}
	result := l.getFontData()
	if result != nil {
		l.fontList = append(l.fontList, result)
	}
	return result
}

// getFontData finds the font of the next family that has one
// (FontFallbackList::GetFontData, font_fallback_list.cc:149-195): the
// family's @font-face faces for the request, as a segmented font
// (FontSelector::GetFontData, :168-169), else the bundled family of that
// name (FontCache::GetFontData, :172-173). After the last family comes the
// standard font — Blink's -webkit-standard — for every list, whatever its
// generic family: a monospace list has it as any other has (:179-187 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :181-189 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). For the Ahem route of
// FontConfig.FontPath it is the font FontPath names. This entry stands for
// Blink's last resort font at the end of the list too (:189-192 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :191-194 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the list never ends without
// it.
//
// An empty family name has faces like any other but no system font
// (:156-171 @ feb46ee808abee961e9321277b70b55697d3f8ad, :158-173 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It must not reach
// familyNameFromSettings, for which "" is css.InitialFontFamily, the
// standard font.
//
// no Blink analog: when a family named by @font-face was passed over, the
// last entry is not synthesized bold or italic if font-synthesis forbids it
// (CSS Fonts 4 §6.6): louis14 has no synthetic bold, and a synthetic italic
// only for a bundled face (SyntheticItalic), so a bold or italic file of
// another family would be the synthesis.
func (l *FontFallbackList) getFontData() *fontData {
	bold, italic := bundledFaceFor(l.request)
	for l.familyIndex < len(l.families) {
		fam := l.families[l.familyIndex]
		l.familyIndex++
		if l.fc.Registry != nil {
			if faces := l.fc.Registry.segmentedFaces(fam, l.request, l.synthStyle, l.fc.hasSizeAdjust()); len(faces) > 0 {
				l.declaredFamily = true
				return &fontData{faces: faces, segmented: true}
			}
			if l.fc.Registry.IsDeclared(fam) {
				l.declaredFamily = true
			}
		}
		if fam == "" {
			continue // no system font for an empty name
		}
		if path := l.fc.resolveBuiltinFamily(l.fc.familyNameFromSettings(fam), bold, italic); path != "" {
			return simpleFontDataOf(path)
		}
	}
	l.familyIndex = kCAllFamiliesScanned

	bold, italic = l.lastFontFace()
	if !l.ahem {
		if path := l.fc.resolveBuiltinFamily(l.fc.familyNameFromSettings(css.InitialFontFamily), bold, italic); path != "" {
			return simpleFontDataOf(path)
		}
	}
	return simpleFontDataOf(l.fc.FontPath(bold, italic, false, l.ahem))
}

// lastFontFace is the bundled face of the fonts that follow the families
// of font-family — the UA initial family, the script fallback font and the
// last resort font: the request's, but not bold or italic where a family
// named by @font-face was passed over and font-synthesis forbids
// synthesizing it (getFontData). It is known once every family was scanned.
func (l *FontFallbackList) lastFontFace() (bold, italic bool) {
	bold, italic = bundledFaceFor(l.request)
	if l.declaredFamily {
		bold = bold && l.synthBold
		italic = italic && l.synthStyle != css.FontSynthesisStyleNone
	}
	return bold, italic
}

// determinePrimarySimpleFontData returns the path of the first font of the
// list that can serve lookupCharacter
// (FontFallbackList::DeterminePrimarySimpleFontDataCore,
// font_fallback_list.cc:88-147): a segmented font none of whose faces
// contains the character is skipped (:109-112).
//
// Not ported: should_contain_glyph (:118-122), set only by
// PrimarySimpleFontDataForTabSize, so a font lacking the probe glyph is
// selected, as in Blink, and handled downstream
// (simpleFontData.ZeroInlineSize, IdeographicAdvanceWidth); IsLoadingFallback
// (:127; louis14 loads @font-face synchronously).
//
// lookupCharacter 0 is a louis14-only lookup without a character, used by
// FontPathForFamilyWithSynthesis: the first font of the list,
// for a segmented one the face Blink finds for a space.
func (l *FontFallbackList) determinePrimarySimpleFontData(lookupCharacter rune) string {
	for fontIndex := 0; ; fontIndex++ {
		data := l.FontDataAt(fontIndex)
		if data == nil {
			// Unreachable: getFontData ends the list with a font.
			return ""
		}
		if lookupCharacter == 0 {
			return data.FontDataForCharacter(kSpace)
		}
		if data.segmented && !data.ContainsCharacter(lookupCharacter) {
			continue
		}
		return data.FontDataForCharacter(lookupCharacter)
	}
}
