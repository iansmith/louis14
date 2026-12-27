package text

import (
	"slices"
	"sort"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"louis14/pkg/wtf"
)

// caseMapIntend is CaseMapIntend (platform/fonts/shaping/
// case_mapping_harfbuzz_buffer_filler.h @
// feb46ee808abee961e9321277b70b55697d3f8ad): the case to shape a text in.
type caseMapIntend uint8

const (
	caseMapKeepSameCase caseMapIntend = iota
	caseMapUpperCase
	caseMapLowerCase
)

// caseMappedText is what to shape for a part of a text: text has that part in
// another case, and characters around it.
type caseMappedText struct {
	text string
	// offsets has where each character of the part is in text, ascending, and
	// last the end of the part; nil when text has every character where the
	// source does.
	offsets []caseMappedOffset
}

// caseMappedOffset is one place in the source and in the text of a
// caseMappedText.
type caseMappedOffset struct{ source, mapped int }

// mappedOffset is where the character at offset source of the source starts in
// m.text.
func (m caseMappedText) mappedOffset(source int) int {
	if m.offsets == nil {
		return source
	}
	i := sort.Search(len(m.offsets), func(i int) bool { return m.offsets[i].source >= source })
	return m.offsets[min(i, len(m.offsets)-1)].mapped
}

// mappedFeatures returns features, which are for parts of the source, for the
// same parts of m.text.
func (m caseMappedText) mappedFeatures(features []FontFeatureRange) []FontFeatureRange {
	if m.offsets == nil || len(features) == 0 {
		return features
	}
	mapped := make([]FontFeatureRange, len(features))
	for i, f := range features {
		f.Start, f.End = m.mappedOffset(f.Start), m.mappedOffset(f.End)
		mapped[i] = f
	}
	return mapped
}

// setSourceClusters makes the CharacterIndex of glyphs, shaped from m.text in
// the direction backward tells, that of the source. The characters one character
// became are one cluster in Blink, so a glyph that is not of the first of them
// takes the cluster of the glyph before it, and is as safe to break before. That
// glyph may be a ligature with the character before.
func (m caseMappedText) setSourceClusters(glyphs []ShapeResultGlyph, backward bool) {
	if m.offsets == nil {
		return
	}
	cluster, unsafeToBreakBefore := m.offsets[0].source, false
	for i := range glyphs {
		if backward {
			i = len(glyphs) - 1 - i
		}
		g := &glyphs[i]
		at, found := slices.BinarySearchFunc(m.offsets, g.CharacterIndex, func(offset caseMappedOffset, index int) int {
			return offset.mapped - index
		})
		if found {
			cluster, unsafeToBreakBefore = m.offsets[at].source, g.unsafeToBreakBefore
		}
		g.CharacterIndex, g.unsafeToBreakBefore = cluster, unsafeToBreakBefore
	}
}

// caseMappingBufferFiller gives the text to shape for parts of a text in
// another case. Mirrors CaseMappingHarfBuzzBufferFiller (platform/fonts/shaping/
// case_mapping_harfbuzz_buffer_filler.cc:24-106 @
// feb46ee808abee961e9321277b70b55697d3f8ad), which maps the whole text for each
// part of it; this does it once for all.
type caseMappingBufferFiller struct {
	text    string
	caseMap wtf.CaseMap
	// whole has the text mapped as a whole, by caseMapIntend.
	whole [caseMapLowerCase + 1]struct {
		isMapped bool
		// ok is false when the mapped text has another length than the text.
		ok     bool
		mapped caseMappedText
	}
}

func (f *caseMappingBufferFiller) mapCase(intend caseMapIntend, text string) string {
	if intend == caseMapUpperCase {
		return f.caseMap.ToUpper(text, nil)
	}
	return f.caseMap.ToLower(text, nil)
}

// fill returns what to shape for text[start:end] in the case of intend. A text
// that keeps its length, in UTF-16 units, is mapped as a whole, and a unit
// stands for the one in its place. Otherwise each character is mapped alone,
// whatever is beside it (fillSlowCase).
func (f *caseMappingBufferFiller) fill(intend caseMapIntend, start, end int) caseMappedText {
	if intend == caseMapKeepSameCase {
		return caseMappedText{text: f.text}
	}
	whole := &f.whole[intend]
	if !whole.isMapped {
		whole.isMapped = true
		if mapped := f.mapCase(intend, f.text); utf16Length(mapped) == utf16Length(f.text) {
			whole.ok, whole.mapped = true, caseMappedText{text: mapped, offsets: offsetsOfUTF16Units(f.text, mapped)}
		}
	}
	if whole.ok {
		return whole.mapped
	}
	return f.fillSlowCase(intend, start, end)
}

// fillSlowCase is FillSlowCase (platform/fonts/shaping/
// case_mapping_harfbuzz_buffer_filler.cc:70-106 @
// feb46ee808abee961e9321277b70b55697d3f8ad): the characters around the part are
// those of the text, in their own case.
func (f *caseMappingBufferFiller) fillSlowCase(intend caseMapIntend, start, end int) caseMappedText {
	params, textStart := withContext(f.text, start, end)
	var b strings.Builder
	b.WriteString(f.text[textStart:start])
	offsets := make([]caseMappedOffset, 0, params.ItemLength+1)
	for i := start; i < end; {
		_, size := utf8.DecodeRuneInString(f.text[i:end])
		offsets = append(offsets, caseMappedOffset{i, b.Len()})
		b.WriteString(f.mapCase(intend, f.text[i:i+size]))
		i += size
	}
	offsets = append(offsets, caseMappedOffset{end, b.Len()})
	b.WriteString(params.Text[end-textStart:])
	return caseMappedText{text: b.String(), offsets: offsets}
}

// offsetsOfUTF16Units returns the caseMappedText.offsets of mapped, which is
// source in another case and as long in UTF-16 units.
func offsetsOfUTF16Units(source, mapped string) []caseMappedOffset {
	offsets := make([]caseMappedOffset, 0, len(source)+1)
	same := len(source) == len(mapped)
	units, mappedUnits, offset := 0, 0, 0
	for i, c := range source {
		for mappedUnits < units {
			mappedChar, size := utf8.DecodeRuneInString(mapped[offset:])
			mappedUnits += utf16.RuneLen(mappedChar)
			offset += size
		}
		offsets = append(offsets, caseMappedOffset{i, offset})
		same = same && i == offset
		units += utf16.RuneLen(c)
	}
	if same {
		return nil
	}
	return append(offsets, caseMappedOffset{len(source), len(mapped)})
}
