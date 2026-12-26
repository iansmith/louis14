package layout

import (
	"slices"
	"testing"
)

// TestResolveBidiLevels_Unidirectional: ICU gives every character of a text
// with one direction its paragraph's level, controls and trailing spaces
// included (directionFromFlags and ubidi_setPara's cases UBIDI_LTR and
// UBIDI_RTL, source/common/ubidi.cpp:1007-1018, 2686-2693 @
// d3c612f4414600bd06a68db89944df130b5bc248). The expected levels are those of
// ICU 74's ubidi_getLevels; Chrome 159's fragments of the rtl spans agree.
func TestResolveBidiLevels_Unidirectional(t *testing.T) {
	const (
		lre, rle, pdf = "\u202a", "\u202b", "\u202c"
		lro, rlo      = "\u202d", "\u202e"
		lri, rli      = string(leftToRightIsolate), string(rightToLeftIsolate)
		fsi, pdi      = string(firstStrongIsolate), string(popDirectionalIsolate)
		alefBet       = "\u05d0\u05d1"
		arabicDigits  = "\u0661\u0662"
		overridden    = rlo + "   XXX   " + pdf
	)
	ltr := func(d *InlineItemsData) { ResolveBidiLevels(d, DirectionLTR) }
	rtl := func(d *InlineItemsData) { ResolveBidiLevels(d, DirectionRTL) }
	plaintext := ResolveBidiLevelsPlaintext
	tests := []struct {
		name    string
		resolve func(*InlineItemsData)
		text    string
		// want is each rune's level.
		want string
	}{
		{"overridden spaces and Latin", rtl, overridden, "11111111111"},
		{"overridden tab", rtl, rlo + "XX\tXX  " + pdf, "111111111"},
		{"overridden Arabic digits", rtl, rlo + " " + arabicDigits + " " + pdf, "111111"},
		{"embedded Hebrew", rtl, rle + "  " + alefBet + "  " + pdf, "11111111"},
		{"isolated Hebrew", rtl, rli + alefBet + pdi, "1111"},
		{"first-strong isolate of Hebrew", rtl, fsi + alefBet + pdi, "1111"},
		// An embedding that holds no character adds no direction.
		{"empty ltr embedding", rtl, lre + pdf + rle + alefBet + pdf, "111111"},
		{"two paragraphs, both rtl", rtl, overridden + "\n" + alefBet, "11111111111111"},
		{"plaintext rtl paragraphs", plaintext, alefBet + "\n" + rle + "  " + alefBet + "  " + pdf, "11111111111"},
		{"ltr embedding of Latin", ltr, "ab " + lre + "cd" + pdf + " ef", "0000000000"},
		{"Arabic digits alone", ltr, arabicDigits, "00"},
		// ICU counts a first-strong isolate that no character has decided
		// as ltr only when it is still open at the text's end, not at a
		// paragraph separator ("first-strong isolate open at the end"
		// has the former).
		{"first-strong isolate open at a separator", rtl, rle + "  " + alefBet + pdf + fsi + "\n" + alefBet, "1111111111"},
		// Each character of a text of one direction has the first
		// paragraph's level, whatever its own paragraph's.
		{"plaintext paragraphs of two base levels", plaintext, "\u05d0\n" + lro, "111"},

		// One direction is decided for the whole text, not a paragraph:
		// another paragraph's keeps this one's trailing spaces apart.
		{"Latin in the next paragraph", rtl, overridden + "\nabc", "333333311111222"},
		{"European digits in the next paragraph", rtl, overridden + "\n12", "33333331111122"},
		{"Arabic digits in the next paragraph", rtl, overridden + "\n" + arabicDigits, "33333331111122"},
		{"embedded Arabic digits", rtl, rle + " " + arabicDigits + " " + pdf, "334411"},
		{"overridden ltr spaces", rtl, lro + "   " + pdf + alefBet + rle + " \u05d2 " + pdf, "222211133311"},
		{"ltr embedding of a space", rtl, lre + " " + pdf + rle + alefBet + pdf, "2233331"},
		{"ltr isolate of spaces", rtl, lri + "  " + pdi + "\u05d0", "12211"},
		{"first-strong isolate of neutrals", rtl, fsi + " ! " + pdi, "12211"},
		{"first-strong isolate open at the end", rtl, rle + "  " + alefBet + pdf + fsi, "3333311"},
		{"Arabic digits around a space", ltr, "\u0661 \u0662", "212"},
		// ICU sees the surrogates of a supplementary character as BN, a
		// possible neutral next to an Arabic number.
		{"Arabic digit after a supplementary letter", ltr, "\U00010000\u0661", "02"},
		// X6a: a PDI that matches no isolate pops nothing, so the override
		// stays on for what follows and counts towards the direction.
		{"stray PDI in an rtl override", ltr, rlo + pdi + "abc", "11111"},
		{"stray PDI after an isolate", ltr, lri + "a" + pdi + rlo + pdi, "02000"},
		// X10: the end of a sequence whose last character is an isolate
		// initiator without a PDI takes the paragraph level.
		{"space before an isolate never closed", ltr, "\u05d0 " + rli + "\u05d0 \u05d0", "100111"},
		{"space before an isolate never closed, rtl", rtl, "a " + lri + "\u05d0", "2113"},
		{"isolate never closed after a stray PDI", ltr, lre + "\u05d0" + pdi + rli + "a", "33224"},
		// P2: a PDI that matches no isolate does not end a paragraph's search
		// for its first strong character, but an FSI's ends at its own PDI.
		{"plaintext stray PDI before Hebrew", plaintext, pdi + "\u05d0", "11"},
		{"plaintext stray PDI inside an override", plaintext, rlo + " " + pdi + rlo + "\u05d0", "11111"},
		{"plaintext first-strong isolate before Hebrew", plaintext, fsi + " " + pdi + "\u05d0", "1211"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := &InlineItemsData{
				TextContent: tt.text,
				Items:       []*InlineItem{{Type: InlineItemText, EndOffset: len(tt.text)}},
			}
			tt.resolve(data)
			got := make([]byte, len(data.RuneLevels))
			for i, level := range data.RuneLevels {
				got[i] = byte('0' + level)
			}
			if string(got) != tt.want {
				t.Errorf("levels of %+q = %s, want %s", tt.text, got, tt.want)
			}
		})
	}
}

// TestResolveBidiLevels_UnidirectionalLTRWithOutOfFlow: Blink disables bidi
// for a text that is ltr only before it adds the characters that stand for
// floats and out-of-flow boxes (InlineNode::SegmentBidiRuns,
// inline_node.cc:1347-1359 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so
// such a box among Arabic digits is at level 0, and so are the digits.
func TestResolveBidiLevels_UnidirectionalLTRWithOutOfFlow(t *testing.T) {
	const text = "\u0661\u0662\u0663\u0664" // two bytes each
	data := &InlineItemsData{TextContent: text, Items: []*InlineItem{
		{Type: InlineItemText, EndOffset: 4},
		{Type: InlineItemOutOfFlow, StartOffset: 4, EndOffset: 4},
		{Type: InlineItemText, StartOffset: 4, EndOffset: 8},
	}}
	ResolveBidiLevels(data, DirectionLTR)
	if want := []int{0, 0, 0, 0}; !slices.Equal(data.RuneLevels, want) {
		t.Errorf("rune levels = %v, want %v", data.RuneLevels, want)
	}
	for i, item := range data.Items {
		if item.BidiLevel != 0 {
			t.Errorf("item %d level = %d, want 0", i, item.BidiLevel)
		}
	}
}
