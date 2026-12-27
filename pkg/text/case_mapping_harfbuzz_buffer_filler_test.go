package text

import (
	"reflect"
	"testing"
)

// What is shaped for a part of a text in another case
// (CaseMappingHarfBuzzBufferFiller, platform/fonts/shaping/
// case_mapping_harfbuzz_buffer_filler.cc:24-106 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestCaseMappingBufferFiller(t *testing.T) {
	for _, tc := range []struct {
		name, text, locale string
		intend             caseMapIntend
		start, end         int
		want               caseMappedText
	}{
		{"same case", "aßb", "", caseMapKeepSameCase, 0, 4, caseMappedText{text: "aßb"}},
		{"upper case", "abC", "", caseMapUpperCase, 0, 2, caseMappedText{text: "ABC"}},
		{"lower case", "ABc", "", caseMapLowerCase, 0, 2, caseMappedText{text: "abc"}},
		// ı has two bytes and I one; both are one UTF-16 unit.
		{"other length in UTF-8 only", "aıb", "", caseMapUpperCase, 0, 4,
			caseMappedText{"AIB", []caseMappedOffset{{0, 0}, {1, 1}, {3, 2}, {4, 3}}}},
		// The mapping of the whole text sees that the sigma is the last letter.
		{"final sigma", "ΟΣ", "", caseMapLowerCase, 0, 4, caseMappedText{text: "ος"}},
		// ß is as long as SS in UTF-8 but not in UTF-16. The characters around
		// the part, up to five on a side, keep their case.
		{"slow case", "abcdefßghijklmn", "", caseMapUpperCase, 6, 9,
			caseMappedText{"bcdefSSGhijkl", []caseMappedOffset{{6, 5}, {8, 7}, {9, 8}}}},
		// Each character alone: the sigma is not the last letter of anything.
		{"final sigma in the slow case", "ΟΣİ", "", caseMapLowerCase, 0, 4,
			caseMappedText{"οσİ", []caseMappedOffset{{0, 0}, {2, 2}, {4, 4}}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := NewHarfBuzzShaper(tc.text).caseMappingFor(tc.locale)
			for _, call := range []string{"first", "second"} {
				if got := f.fill(tc.intend, tc.start, tc.end); !reflect.DeepEqual(got, tc.want) {
					t.Errorf("%s call: %+v, want %+v", call, got, tc.want)
				}
			}
		})
	}
}

// The glyphs of one character are one cluster, as safe to break before as the
// first character it became, in either direction; features for a part of the
// text are for all that its characters became.
func TestCaseMappedTextOffsets(t *testing.T) {
	const text = "aßb"
	mapped := NewHarfBuzzShaper(text).caseMappingFor("").fill(caseMapUpperCase, 0, len(text)) // ASSB
	glyph := func(index int, unsafe bool) ShapeResultGlyph {
		return ShapeResultGlyph{CharacterIndex: index, unsafeToBreakBefore: unsafe}
	}
	for _, tc := range []struct {
		name      string
		backward  bool
		glyphs    []ShapeResultGlyph
		wantAfter []ShapeResultGlyph
	}{
		{"first unsafe", false,
			[]ShapeResultGlyph{glyph(0, false), glyph(1, true), glyph(2, false), glyph(3, false)},
			[]ShapeResultGlyph{glyph(0, false), glyph(1, true), glyph(1, true), glyph(3, false)}},
		{"second unsafe", false,
			[]ShapeResultGlyph{glyph(0, false), glyph(1, false), glyph(2, true), glyph(3, true)},
			[]ShapeResultGlyph{glyph(0, false), glyph(1, false), glyph(1, false), glyph(3, true)}},
		{"backward", true,
			[]ShapeResultGlyph{glyph(3, false), glyph(2, false), glyph(1, true), glyph(0, false)},
			[]ShapeResultGlyph{glyph(3, false), glyph(1, true), glyph(1, true), glyph(0, false)}},
		// One glyph for A and the first S: the second S, of the same cluster
		// as the first, is in that of the glyph.
		{"ligature with the character before", false,
			[]ShapeResultGlyph{glyph(0, false), glyph(2, true), glyph(3, false)},
			[]ShapeResultGlyph{glyph(0, false), glyph(0, false), glyph(3, false)}},
		{"ligature with the character before, backward", true,
			[]ShapeResultGlyph{glyph(3, false), glyph(2, false), glyph(0, true)},
			[]ShapeResultGlyph{glyph(3, false), glyph(0, true), glyph(0, true)}},
	} {
		mapped.setSourceClusters(tc.glyphs, tc.backward)
		if !reflect.DeepEqual(tc.glyphs, tc.wantAfter) {
			t.Errorf("%s: %+v, want %+v", tc.name, tc.glyphs, tc.wantAfter)
		}
	}

	// ﬁ has three bytes, FI two.
	mapped = NewHarfBuzzShaper("aﬁb").caseMappingFor("").fill(caseMapUpperCase, 0, len("aﬁb"))
	want := []FontFeatureRange{{Start: 0, End: 1}, {Start: 1, End: 3}, {Start: 3, End: 4}}
	if got := mapped.mappedFeatures([]FontFeatureRange{{Start: 0, End: 1}, {Start: 1, End: 4}, {Start: 4, End: 5}}); !reflect.DeepEqual(got, want) {
		t.Errorf("features = %+v, want %+v", got, want)
	}
}
