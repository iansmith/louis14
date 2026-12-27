package text

import (
	"slices"
	"unicode"
	"unicode/utf16"

	"louis14/pkg/geometry/layoutunit"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/ @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159) unless another commit
// is named.
//
// Offsets are UTF-8 bytes of the text here and UTF-16 units in Blink.

// EastAsianSpacingType is a character's East_Asian_Spacing property (UTR #59):
// EastAsianSpacingType (text/east_asian_spacing_type.h @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type EastAsianSpacingType uint8

const (
	EastAsianSpacingOther EastAsianSpacingType = iota
	EastAsianSpacingNarrow
	EastAsianSpacingConditional
	EastAsianSpacingWide
)

// GetEastAsianSpacingType is unicode::GetEastAsianSpacingType
// (text/character.cc:119).
func GetEastAsianSpacingType(c rune) EastAsianSpacingType {
	// No character has two types. Most of a text that needs its types is wide.
	for spacingType := EastAsianSpacingWide; spacingType > EastAsianSpacingOther; spacingType-- {
		if unicode.Is(eastAsianSpacing[spacingType], c) {
			return spacingType
		}
	}
	return EastAsianSpacingOther
}

// MayNeedEastAsianSpacing is a quick check without the table: true for every
// EastAsianSpacingWide character and some others
// (unicode::MayNeedEastAsianSpacing, text/character.h:347).
func MayNeedEastAsianSpacing(c rune) bool {
	const objectReplacementCharacter = 0xFFFC
	// U+02C7 is the first wide character. Of the ranges without one, U+1200 to
	// U+3004 is the largest that includes General Punctuation (:351-353).
	return c >= 0x02C7 && c != objectReplacementCharacter && !(0x1200 <= c && c <= 0x3004)
}

// OffsetWithSpacing is a spacing to add before the character at Offset
// (fonts/shaping/shape_result.h:107).
type OffsetWithSpacing struct {
	Offset  int
	Spacing float64
}

// characterData returns the position data of the byte at offset
// (ShapeResult::CharacterData, fonts/shaping/shape_result.cc:585).
func (r *ShapeResult) characterData(offset int) *shapeResultCharacterData {
	return &r.characterPosition[r.visualIndex(offset-r.startIndex)]
}

// clusterEnd is the offset after the cluster that the character at offset is
// in. Blink has no such function: its CachedOffsetForPosition returns the last
// unit of a cluster, and this package's the first byte.
func (r *ShapeResult) clusterEnd(offset int) int {
	for offset++; offset < r.EndIndex() && !r.characterData(offset).isClusterBase; {
		offset++
	}
	return offset
}

// HasAutoSpacingAfter reports whether an auto-spacing follows the byte at
// offset, which is the last one of its character then
// (ShapeResult::HasAutoSpacingAfter, fonts/shaping/shape_result.cc:1251).
func (r *ShapeResult) HasAutoSpacingAfter(offset int) bool {
	return r.characterPosition != nil && offset >= r.StartIndex() && offset < r.EndIndex() &&
		r.characterData(offset).hasAutoSpacingAfter
}

// HasAutoSpacingBefore reports whether an auto-spacing is before the character
// at offset (ShapeResult::HasAutoSpacingBefore, fonts/shaping/
// shape_result.cc:1262).
func (r *ShapeResult) HasAutoSpacingBefore(offset int) bool { return r.HasAutoSpacingAfter(offset - 1) }

// ApplyTextAutoSpacing adds the spacings, which are in ascending order of
// their offsets, to the glyphs before them. It changes the result: callers that
// share theirs pass a copy. Call it after ApplySpacing, which drops the
// position data, where HasAutoSpacingAfter's flags are. Copies of the result
// have the wider glyphs, and not the flags (ShapeResult::ApplyTextAutoSpacing
// and ApplyTextAutoSpacingCore, fonts/shaping/shape_result.cc:1266-1407).
func (r *ShapeResult) ApplyTextAutoSpacing(offsets []OffsetWithSpacing) {
	r.EnsurePositionData()
	if len(offsets) > 0 && offsets[0].Offset == r.StartIndex() {
		// The item before has the other direction. A spacing in its advance
		// could be at the wrong place after a line break, so the first
		// character moves (:1297-1338). Blink does nothing right to left.
		if !r.isRTL() {
			r.moveFirstCharacter(offsets[0].Spacing)
		}
		offsets = offsets[1:]
	}
	if r.isRTL() {
		offsets = slices.Clone(offsets)
		slices.Reverse(offsets)
	}

	for i := 0; i < len(r.Runs) && len(offsets) > 0; i++ {
		run := r.visualRun(i)
		if offset := offsets[0].Offset; offset < run.StartIndex || offset > run.EndIndex() {
			continue
		}
		for j := 0; j < len(run.Glyphs) && len(offsets) > 0; j++ {
			offset := offsets[0]
			next := run.EndIndex()
			if j+1 < len(run.Glyphs) {
				next = run.Glyphs[j+1].CharacterIndex
			}
			// Whether the spacing is after this glyph. Characters can have several
			// glyphs, or none of their own.
			var isBefore bool
			switch {
			case !r.isRTL():
				// The last glyph before the first one at or after the offset.
				isBefore = next >= offset.Offset
			case offset.Offset == run.EndIndex():
				// Blink takes the visually last glyph of the run, which is that of
				// its first character (:1378-1381).
				isBefore = j == len(run.Glyphs)-1
			default:
				// The visually last glyph at or after the offset. An offset
				// before the run, after one in it, is Blink's too: its
				// offset_in_run is unsigned and wraps around (:1395-1397, with a
				// DCHECK). Chrome 159 draws the spacing there.
				isBefore = next < offset.Offset || offset.Offset < run.StartIndex
			}
			if isBefore {
				run.Glyphs[j].Advance += offset.Spacing
				run.Width += offset.Spacing
				r.characterData(offset.Offset - 1).hasAutoSpacingAfter = true
				offsets = offsets[1:]
			}
		}
	}
	r.recalcCharacterPositions()
}

// moveFirstCharacter puts spacing before the first character of a
// left-to-right result. As in Blink, it replaces the offset of the glyphs: an
// upright one is no longer drawn from its vertical origin.
func (r *ShapeResult) moveFirstCharacter(spacing float64) {
	for i := range r.Runs {
		run := &r.Runs[i]
		if len(run.Glyphs) == 0 {
			continue
		}
		last := 0
		for j := range run.Glyphs {
			g := &run.Glyphs[j]
			if g.CharacterIndex != run.StartIndex {
				break
			}
			if run.isHorizontal() {
				g.OffsetX, g.OffsetY = spacing, 0
			} else {
				g.OffsetX, g.OffsetY = 0, spacing
				r.hasVerticalOffsets = r.hasVerticalOffsets || spacing != 0
			}
			last = j
		}
		run.Glyphs[last].Advance += spacing
		run.Width += spacing
		return
	}
}

// UnapplyAutoSpacing returns the result of start to breakOffset without the
// auto-spacing before breakOffset, for the end of a line. As in Blink it takes
// spacingWidth from the visually last glyph, which right to left is not always
// the one that has it (ShapeResult::UnapplyAutoSpacing, fonts/shaping/
// shape_result.cc:1409).
func (r *ShapeResult) UnapplyAutoSpacing(spacingWidth float64, start, breakOffset int) *ShapeResult {
	sub := r.SubRange(start, breakOffset)
	for i := len(sub.Runs) - 1; i >= 0; i-- {
		run := sub.visualRun(i)
		if len(run.Glyphs) == 0 {
			continue
		}
		run.Glyphs[len(run.Glyphs)-1].Advance -= spacingWidth
		run.Width -= spacingWidth
		sub.Width -= spacingWidth
		break
	}
	return sub
}

// AdjustOffsetForAutoSpacing returns the end of the cluster at offset, which
// has an auto-spacing after it, if the cluster ends at or before position
// without that; else it returns offset. text is the whole text
// (ShapeResult::AdjustOffsetForAutoSpacing, fonts/shaping/
// shape_result.cc:1437-1475).
func (r *ShapeResult) AdjustOffsetForAutoSpacing(text string, spacingWidth float64, offset int, position layoutunit.LayoutUnit) int {
	end := r.clusterEnd(offset)
	var fits bool
	if r.isRTL() {
		fits = r.fitsWithoutAutoSpacingRTL(text, spacingWidth, offset, end, position)
	} else {
		right := r.Width
		if end < r.EndIndex() {
			right = r.characterData(end).xPosition.Float64()
		}
		fits = right <= position.Float64()+spacingWidth
	}
	if fits {
		return end
	}
	return offset
}

// fitsWithoutAutoSpacingRTL is Blink's right-to-left check of the cluster from
// offset to end. It is wrong, and Chrome 159 shows it: at 125px wide, its first
// line of 国国国国X国 in Ahem 40px, line-break: anywhere and unicode-bidi:
// bidi-override, is 160px. The offset it adds one to and looks up in
// character_position_ (:1462-1463) is a logical one, and character_position_
// is in visual order. So it does here, in UTF-16 units.
func (r *ShapeResult) fitsWithoutAutoSpacingRTL(text string, spacingWidth float64, offset, end int, position layoutunit.LayoutUnit) bool {
	// Blink's offset is that of the first unit of the cluster right to left,
	// and the spacing is after the last one, so longer clusters stay as they
	// are.
	if utf16Length(text[offset:end]) != 1 {
		return false
	}
	left := position.Float64() - spacingWidth
	if end == r.EndIndex() {
		return r.Width <= -left
	}
	// The character with the unit of that visual offset.
	visual := r.EndIndex()
	for units := utf16Length(text[r.StartIndex():end]); units >= 0; {
		var c rune
		c, visual = characterBefore(text, visual)
		units -= utf16.RuneLen(c)
	}
	return r.characterData(visual).xPosition.Float64() >= left
}
