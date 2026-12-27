package text

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode"

	"louis14/pkg/css"

	"mazarin/textshape"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/ @
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159) unless another commit
// is named.

// notoCJKData is the Noto Sans CJK subset with the given name at size pixels
// (CreateNotoCjk, fonts/shaping/han_kerning_test.cc:19). They have the features
// halt and vhal. The file "chws" is the same as "halt", without chws.
func notoCJKData(t *testing.T, name string, size float64) simpleFontData {
	t.Helper()
	return fontDataAt(notoCJKFont(t, name).PrimaryFontPath(), size)
}

func notoCJKFont(t *testing.T, name string) *Font {
	t.Helper()
	return wptFont(t, "Noto Sans CJK", "noto/cjk/NotoSansCJKjp-Regular-subset-"+name+".otf")
}

// patchedHaltFontPath is the path of the font "halt" after patch changed it.
func patchedHaltFontPath(t *testing.T, family string, patch func(font []byte)) string {
	t.Helper()
	return registerTestFace(t, NewFontRegistry(), family, "noto/cjk/NotoSansCJKjp-Regular-subset-halt.otf", func(url string) ([]byte, error) {
		data, err := os.ReadFile("../visualtest/testdata/wpt-css3/fonts/" + url)
		if err == nil {
			patch(data)
		}
		return data, err
	})
}

// fontFrom is the font from pattern on, which has to be in it once.
func fontFrom(t *testing.T, font, pattern []byte) []byte {
	t.Helper()
	if n := bytes.Count(font, pattern); n != 1 {
		t.Fatalf("%q is in the font %d times", pattern, n)
	}
	return font[bytes.Index(font, pattern):]
}

// contextualSpacingData is the font "halt" with its feature from, palt or vpal,
// renamed to chws or vchw. As that it halves every full-width punctuation mark,
// whatever is beside it.
func contextualSpacingData(t *testing.T, from, feature string) simpleFontData {
	t.Helper()
	return fontDataAt(patchedHaltFontPath(t, "Noto Sans CJK "+from+" as "+feature, func(font []byte) {
		copy(fontFrom(t, font, []byte(from)), feature)
	}), testFontSize)
}

// narrowDotsFontPath is the font "halt" with the horizontal advances of 、。，．
// three quarters of an em, set in its hmtx table.
func narrowDotsFontPath(t *testing.T) string {
	t.Helper()
	halt := notoCJKData(t, "halt", testFontSize).platformData.fontPath
	return patchedHaltFontPath(t, "Noto Sans CJK narrow dots", func(font []byte) {
		// A table's record is its tag, checksum, offset and length.
		hmtx := binary.BigEndian.Uint32(fontFrom(t, font, []byte("hmtx"))[8:])
		for _, c := range "、。，．" {
			advance := font[hmtx+sizeofLongMetricsEntry*uint32(GlyphForCharacter(halt, testFontSize, c)):]
			if got := binary.BigEndian.Uint16(advance); got != 1000 {
				t.Fatalf("%c is %d units wide", c, got)
			}
			binary.BigEndian.PutUint16(advance, 750)
		}
	})
}

// kernedDotsFontPath is the font "halt" with 、 kerned by a fortieth of an em
// before 。, in the pairs of its feature kern.
func kernedDotsFontPath(t *testing.T) string {
	t.Helper()
	halt := notoCJKData(t, "halt", testFontSize).platformData.fontPath
	return patchedHaltFontPath(t, "Noto Sans CJK kerned dots", func(font []byte) {
		// The first subtable of the lookup, a PairPosFormat1 with an XAdvance
		// for the first glyph: its header with the offset of its one PairSet,
		// its Coverage of one glyph, and the number of pairs in the PairSet
		// with the first pair, a second glyph and a value.
		subtable := []byte{0, 1, 0, 12, 0, 4, 0, 0, 0, 1, 0, 18, 0, 1, 0, 1, 0, 89, 0, 2, 0, 13, 0, 8}
		at := fontFrom(t, font, subtable)
		kern := int16(-25)
		binary.BigEndian.PutUint16(at[16:], uint16(GlyphForCharacter(halt, testFontSize, '、')))
		binary.BigEndian.PutUint16(at[18:], 1)
		binary.BigEndian.PutUint16(at[20:], uint16(GlyphForCharacter(halt, testFontSize, '。')))
		binary.BigEndian.PutUint16(at[22:], uint16(kern))
	})
}

// useOwnFontSlots gives the test a layout with a provider of its own. A provider
// has textshape.MaxFonts slots, and each size of a font takes one for good: the
// tests that go through many sizes leave those of the shared provider to the
// others. The fonts have to be registered after the call.
func useOwnFontSlots(t *testing.T) {
	t.Helper()
	setProvider := func(provider textshape.GlyphProvider, layout textshape.TextLayout) {
		closeFontInstances()
		sharedLayoutMu.Lock()
		sharedProvider = provider
		sharedLayoutMu.Unlock()
		SetTextLayout(layout)
	}
	provider, layout := CurrentProvider(), SharedTextLayout()
	t.Cleanup(func() { setProvider(provider, layout) })
	// The next use of the layout makes new ones.
	setProvider(nil, nil)
}

func fontDataAt(fontPath string, size float64) simpleFontData {
	return simpleFontData{platformData: fontPlatformData{fontPath: fontPath, size: size}}
}

// hanKerningOf is the kerning of the whole text at the initial value of
// text-spacing-trim.
func hanKerningOf(text string) *HanKerning {
	return NewHanKerning(text, 0, len(text), css.TextSpacingTrimNormal)
}

var horizontalHanKerning = HanKerningOptions{IsHorizontal: true}

// kerned writes the characters that features halve, each with its offset.
func kerned(text string, features []FontFeatureRange) string {
	var characters []string
	for _, f := range features {
		characters = append(characters, fmt.Sprintf("%s=%d %s@%d", f.Tag[:], f.Value, text[f.Start:f.End], f.Start))
	}
	return strings.Join(characters, ", ")
}

func TestGetHanKerningCharType(t *testing.T) {
	for want, characters := range map[HanKerningCharType]string{
		// CharacterTest.HanKerning (text/character_test.cc:352 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and the rest of
		// SetHanKerning (text/character_property_data_generator.cc:143-167).
		HanKerningOpenQuote:   "‘“",
		HanKerningCloseQuote:  "’”",
		HanKerningMiddle:      "\u00B7\u2027\u3000\u30FB",
		HanKerningDot:         "、。，．",
		HanKerningColon:       "：",
		HanKerningSemicolon:   "；",
		HanKerningOpen:        "〈「〔〝（［｛｟",
		HanKerningClose:       "〉」〕〞〟）］｝｠",
		HanKerningOpenNarrow:  "([{‚„｢︵",
		HanKerningCloseNarrow: ")]}｣︶",
		HanKerningOther:       "a国 〜!！«\U0001F600",
	} {
		for _, c := range characters {
			if got := GetHanKerningCharType(c); got != want {
				t.Errorf("GetHanKerningCharType(%U) = %v, want %v", c, got, want)
			}
		}
	}
}

// TestGetHanKerningCharType_AllCharacters has the numbers of characters a
// separate program found by the rules of SetHanKerning
// (text/character_property_data_generator.cc:143-167) in the data files of
// Unicode 17.0.0. Blink asks for the type of a UTF-16 unit
// (HanKerning::GetCharType, fonts/shaping/han_kerning.cc:142): no character
// that takes two of them may have one.
func TestGetHanKerningCharType_AllCharacters(t *testing.T) {
	var counts [hanKerningInvalid + 1]int
	for c := rune(0); c <= unicode.MaxRune; c++ {
		charType := GetHanKerningCharType(c)
		counts[charType]++
		if charType != HanKerningOther && c > 0xFFFF {
			t.Errorf("GetHanKerningCharType(%U) = %v, want HanKerningOther", c, charType)
		}
	}
	for charType, want := range map[HanKerningCharType]int{
		HanKerningOpen: 14, HanKerningClose: 15, HanKerningMiddle: 4, HanKerningOpenNarrow: 65, HanKerningCloseNarrow: 62,
		HanKerningDot: 4, HanKerningColon: 1, HanKerningSemicolon: 1, HanKerningOpenQuote: 2, HanKerningCloseQuote: 2,
		hanKerningInvalid: 0,
	} {
		if counts[charType] != want {
			t.Errorf("%d characters of type %v, want %d", counts[charType], charType, want)
		}
	}
}

func TestMaybeHanKerning(t *testing.T) {
	for _, tc := range []struct {
		characters          string
		open, close, middle bool
	}{
		{characters: "（「“‘", open: true},
		{characters: "）」”’", close: true},
		{characters: "・\u3000\u00B7", middle: true},
		// Whether these are closing depends on the font.
		{characters: "、。：；"},
		{characters: "()国a"},
	} {
		for _, c := range tc.characters {
			if got := MaybeHanKerningOpen(c); got != tc.open {
				t.Errorf("MaybeHanKerningOpen(%U) = %v", c, got)
			}
			if got := MaybeHanKerningClose(c); got != tc.close {
				t.Errorf("MaybeHanKerningClose(%U) = %v", c, got)
			}
			if got := MaybeHanKerningMiddle(c); got != tc.middle {
				t.Errorf("MaybeHanKerningMiddle(%U) = %v", c, got)
			}
		}
	}
	// The ends of the ranges of text/character.h:142-143.
	for c, want := range map[rune]bool{
		0x2017: false, 0x2018: true, 0x301F: true, 0x3020: false, 0xFF07: false, 0xFF08: true, 0xFF60: true, 0xFF61: false,
	} {
		if got := maybeHanKerningOpenOrCloseFast(c); got != want {
			t.Errorf("maybeHanKerningOpenOrCloseFast(%U) = %v", c, got)
		}
	}
}

// HanKerningTest.MayApply (fonts/shaping/han_kerning_test.cc:28): the quick
// check finds every opening and closing character.
func TestHanKerningMayApply(t *testing.T) {
	data := notoCJKData(t, "halt", testFontSize).HanKerningData("ja", true)
	found := 0
	for c := rune(0); c <= 0xFFFF; c++ {
		switch data.getCharType(c) {
		case HanKerningOpen, HanKerningOpenQuote, HanKerningClose, HanKerningCloseQuote:
			found++
			if !HanKerningMayApply(string(c)) {
				t.Errorf("HanKerningMayApply(%U) = false", c)
			}
		}
	}
	// The 14 and 15 of the table, and the 4 dots.
	if found != 33 {
		t.Errorf("%d characters are Open or Close, want 33", found)
	}

	for text, want := range map[string]bool{"": false, "abc (d) é": false, "国国": false, "国、": true, "a（": true} {
		if got := HanKerningMayApply(text); got != want {
			t.Errorf("HanKerningMayApply(%q) = %v", text, got)
		}
	}
	// The constructor looks at the segment only, and at the property
	// (fonts/shaping/han_kerning.h:57-65).
	const text = "国（国"
	for _, tc := range []struct {
		start, end int
		trim       css.TextSpacingTrim
		want       bool
	}{
		{0, 9, css.TextSpacingTrimNormal, true},
		{0, 9, css.TextSpacingTrimSpaceFirst, true},
		{0, 9, css.TextSpacingTrimTrimStart, true},
		{0, 9, css.TextSpacingTrimSpaceAll, false},
		{0, 3, css.TextSpacingTrimNormal, false},
		{6, 9, css.TextSpacingTrimNormal, false},
	} {
		if got := NewHanKerning(text, tc.start, tc.end, tc.trim).MayApply(); got != tc.want {
			t.Errorf("MayApply() of %d to %d with %s = %v", tc.start, tc.end, tc.trim, got)
		}
	}
}

// HanKerningTest.FontDataHorizontal and FontDataVertical
// (fonts/shaping/han_kerning_test.cc:55, :89), at Blink's 16px.
func TestHanKerningFontData(t *testing.T) {
	font := notoCJKData(t, "halt", testFontSize)
	for _, tc := range []struct {
		locale                string
		horizontal            bool
		dot, colon, semicolon HanKerningCharType
		quoteFullwidth        bool
	}{
		{"ja", true, HanKerningClose, HanKerningMiddle, HanKerningMiddle, false},
		{"zh-hans", true, HanKerningClose, HanKerningClose, HanKerningClose, true},
		{"zh-hant", true, HanKerningMiddle, HanKerningMiddle, HanKerningMiddle, true},
		{"ja", false, HanKerningClose, HanKerningMiddle, HanKerningOther, false},
		{"zh-hans", false, HanKerningClose, HanKerningOther, HanKerningOther, true},
		{"zh-hant", false, HanKerningMiddle, HanKerningOther, HanKerningOther, true},
	} {
		want := hanKerningFontData{
			hasAlternateSpacing: true, isQuoteFullwidth: tc.quoteFullwidth,
			typeForDot: tc.dot, typeForColon: tc.colon, typeForSemicolon: tc.semicolon,
		}
		if got := *font.HanKerningData(tc.locale, tc.horizontal); got != want {
			t.Errorf("%s, horizontal %v: %+v, want %+v", tc.locale, tc.horizontal, got, want)
		}
	}
}

// The types Chrome 159.0.8154.59 on Linux gives the characters of the same
// font at sizes from 4 to 40 pixels, a quarter of a pixel apart: it rounds the
// glyphs' boxes out to whole pixels. Read from the widths of 、：； beside ）,
// of “ after （ and of ” before ）, with and without text-spacing-trim. A size
// has the types of the last size listed before it.
//
// louis14 has other types at the sizes in differs. Chrome's boxes are those of
// the hinted glyphs, whose tops and bottoms FreeType moves, and louis14 does not
// hint. That shows in vertical text only, up to 11px. FreeType 2.13.2 gives
// Chrome's types at every size with its light hinting, and louis14's without.
func TestHanKerningFontData_Sizes(t *testing.T) {
	useOwnFontSlots(t)
	fontPath := notoCJKData(t, "halt", testFontSize).platformData.fontPath
	letters := map[HanKerningCharType]string{HanKerningOther: "O", HanKerningOpen: "?", HanKerningClose: "C", HanKerningMiddle: "M"}
	for _, tc := range []struct {
		locale     string
		horizontal bool
		// Dot, colon, semicolon, and F for full-width quotes.
		chrome  map[float64]string
		differs map[float64]string
	}{
		{"ja", true, map[float64]string{4: "CMM-", 4.75: "CMO-", 5.25: "CMM-"}, nil},
		{"zh-hans", true, map[float64]string{4: "CCCF", 4.75: "CCC-", 5: "CCCF"}, nil},
		{"zh-hant", true, map[float64]string{4: "MMMF", 4.75: "OMO-", 5: "OMOF", 5.25: "OMMF", 5.75: "MMMF", 8.5: "OMMF", 8.75: "MMMF"}, nil},
		{"ja", false, map[float64]string{4: "CMO-", 5.5: "OMO-", 6.25: "CMO-"},
			map[float64]string{4.5: "COO-", 4.75: "COO-", 6: "CMO-"}},
		{"zh-hans", false, map[float64]string{4: "COO-", 4.25: "COOF", 5.25: "COO-", 5.5: "OOO-", 6.25: "COOF"},
			map[float64]string{4.25: "COO-", 4.5: "COO-", 4.75: "COO-", 5: "COO-", 6: "COO-", 7.75: "COO-", 8: "COO-"}},
		{"zh-hant", false, map[float64]string{4: "OOOF", 6: "MOOF", 6.25: "OOOF", 6.5: "MOOF", 7.5: "OOOF", 8: "MOOF", 9.75: "OOOF", 10: "MOOF", 11: "OOOF", 11.25: "MOOF"},
			map[float64]string{5.25: "OOO-", 5.5: "MOOF", 6: "OOOF", 7.5: "MOOF", 9.5: "OOOF", 11: "MOOF"}},
	} {
		chrome := ""
		for size := 4.0; size <= 40; size += 0.25 {
			if types, ok := tc.chrome[size]; ok {
				chrome = types
			}
			want := chrome
			if types, ok := tc.differs[size]; ok {
				want = types
			}
			data := fontDataAt(fontPath, size).HanKerningData(tc.locale, tc.horizontal)
			quote := "-"
			if data.isQuoteFullwidth {
				quote = "F"
			}
			got := letters[data.typeForDot] + letters[data.typeForColon] + letters[data.typeForSemicolon] + quote
			if got != want {
				t.Errorf("%s, horizontal %v, %vpx: %s, want %s", tc.locale, tc.horizontal, size, got, want)
			}
		}
	}
}

func checkTypeForDot(t *testing.T, fontPath string, size float64, want HanKerningCharType) {
	t.Helper()
	if got := fontDataAt(fontPath, size).HanKerningData("ja", true).typeForDot; got != want {
		t.Errorf("%vpx: %v, want %v", size, got, want)
	}
}

// A horizontal advance is a whole number of pixels, as the box is: the types
// Chrome 159.0.8154.59 on Linux gives dots that are three quarters of an em
// wide, read as in TestHanKerningFontData_Sizes. At 18px the advance is just
// below 13.5 pixels, by FreeType's scale, and is 13 pixels, not 14. It is so up
// to the next size in 1/64 of a pixel, between 18.01 and 18.02.
func TestHanKerningFontData_NarrowDots(t *testing.T) {
	useOwnFontSlots(t)
	fontPath := narrowDotsFontPath(t)
	// Where the type changes from HanKerningOther, that of 4px, to
	// HanKerningClose and back.
	chromeChanges := []float64{4.75, 6, 7.5, 8.75, 10, 11.75, 12.75, 14.5, 15.5, 17.5, 18.25, 20.25, 20.75, 23.25, 23.5}
	closed := false
	for size := 4.0; size <= 40; size += 0.25 {
		if slices.Contains(chromeChanges, size) {
			closed = !closed
		}
		want := HanKerningOther
		if closed {
			want = HanKerningClose
		}
		checkTypeForDot(t, fontPath, size, want)
	}
	checkTypeForDot(t, fontPath, 18.01, HanKerningOther)
	checkTypeForDot(t, fontPath, 18.02, HanKerningClose)
}

// The advance of the glyph is rounded, and not what kern takes off it
// (HarfBuzz's GPOS adds to what SkFontGetGlyphWidthForHarfBuzz gave it): 、 is
// narrower than the other dots however small the part of a pixel is, and the
// dots have no type. Chrome 159.0.8154.59 on Linux gives them none at any size
// from 4 to 40 pixels, read as in TestHanKerningFontData_Sizes, where the font
// without the pair has HanKerningClose.
func TestHanKerningFontData_KernedDots(t *testing.T) {
	useOwnFontSlots(t)
	fontPath := kernedDotsFontPath(t)
	for size := 4.0; size <= 40; size += 0.25 {
		checkTypeForDot(t, fontPath, size, HanKerningOther)
	}
}

func TestHanKerningFontData_Fonts(t *testing.T) {
	for _, horizontal := range []bool{true, false} {
		for feature, want := range map[string]bool{"chws": horizontal, "vchw": !horizontal} {
			if data := contextualSpacingData(t, "palt", feature).HanKerningData("ja", horizontal); !data.hasAlternateSpacing || data.hasContextualSpacing != want {
				t.Errorf("the font with %s, horizontal %v: %+v", feature, horizontal, data)
			}
		}
		// A font without halt is off, and so is one that does not open.
		for _, fontPath := range []string{bundled("Ahem.ttf"), "/no/such/font.ttf"} {
			if got := *fontDataAt(fontPath, testFontSize).HanKerningData("ja", horizontal); got != (hanKerningFontData{}) {
				t.Errorf("%s, horizontal %v: %+v, want no spacing", fontPath, horizontal, got)
			}
		}
		// A font with halt and none of the ten characters' glyphs still
		// kerns brackets: the characters without a glyph are Other.
		want := hanKerningFontData{hasAlternateSpacing: true}
		if got := *notoCJKData(t, "halt-min", testFontSize).HanKerningData("ja", horizontal); got != want {
			t.Errorf("the font without the ten characters, horizontal %v: %+v, want %+v", horizontal, got, want)
		}
	}
}

func TestHanKerningCharTypeFromBounds(t *testing.T) {
	box := func(glyph Glyph, advance, start, end float64) hanKerningGlyph {
		return hanKerningGlyph{glyph: glyph, advance: advance, start: start, end: end}
	}
	for _, tc := range []struct {
		name   string
		glyphs []hanKerningGlyph
		want   HanKerningCharType
	}{
		{"ends at half", []hanKerningGlyph{box(1, 16, 1, 8)}, HanKerningClose},
		{"starts at half", []hanKerningGlyph{box(1, 16, 8, 15)}, HanKerningOpen},
		{"in the middle", []hanKerningGlyph{box(1, 16, 4, 12)}, HanKerningMiddle},
		{"starts before a quarter", []hanKerningGlyph{box(1, 16, 3, 9)}, HanKerningOther},
		{"wider than half", []hanKerningGlyph{box(1, 16, 5, 14)}, HanKerningOther},
		{"no glyph", []hanKerningGlyph{box(0, 16, 1, 8)}, HanKerningOther},
		{"no glyphs", []hanKerningGlyph{box(0, 16, 1, 8), box(0, 16, 1, 8)}, HanKerningOther},
		{"missing ones are skipped", []hanKerningGlyph{box(0, 9, 0, 9), box(1, 16, 1, 8), box(0, 9, 0, 9), box(2, 16, 2, 7)}, HanKerningClose},
		{"two types", []hanKerningGlyph{box(1, 16, 1, 8), box(2, 16, 4, 12)}, HanKerningOther},
		{"two advances", []hanKerningGlyph{box(1, 16, 1, 7), box(2, 15, 1, 7)}, HanKerningOther},
	} {
		if got := hanKerningCharTypeFromBounds(tc.glyphs); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// forgetHanKerningData takes the key's data out of the cache at the end of a test
// that needs it not to be there at the start (go test -count=2).
func forgetHanKerningData(t *testing.T, key hanKerningDataKey) {
	t.Cleanup(func() { hanKerningDataByFont.Delete(key) })
}

func TestHanKerningData_Cache(t *testing.T) {
	font := notoCJKData(t, "halt", testFontSize)
	// Every key from several goroutines at once, at sizes no other test uses.
	const goroutines = 8
	var wg sync.WaitGroup
	got := make([][]*hanKerningFontData, goroutines)
	for i := range got {
		wg.Go(func() {
			for _, size := range []float64{71, 72} {
				for _, locale := range []string{"ja", "zh-hans", "zh-hant"} {
					for _, horizontal := range []bool{true, false} {
						got[i] = append(got[i], fontDataAt(font.platformData.fontPath, size).HanKerningData(locale, horizontal))
					}
				}
			}
		})
	}
	wg.Wait()
	for i := range got {
		if !slices.Equal(got[i], got[0]) {
			t.Errorf("the data goroutine %d got is made again", i)
		}
	}
	for i, data := range got[0] {
		if !data.hasAlternateSpacing || data.typeForDot == HanKerningOther {
			t.Errorf("data %d: %+v", i, data)
		}
	}
}

// Data that was read while SetTextLayout changed the layout is not kept: the
// font may not be open in the new one, which then says that it has no features
// and that its glyphs are empty.
func TestHanKerningData_LayoutChanges(t *testing.T) {
	font := notoCJKData(t, "halt", 74)
	forgetHanKerningData(t, hanKerningDataKey{font.platformData.fontPath, 74, "zh-hant", true})
	want := hanKerningFontData{hasAlternateSpacing: true, isQuoteFullwidth: true, typeForDot: HanKerningMiddle, typeForColon: HanKerningMiddle, typeForSemicolon: HanKerningMiddle}
	check := func(when string) {
		t.Helper()
		if got := *font.HanKerningData("zh-hant", true); got != want {
			t.Errorf("after %s: %+v, want %+v", when, got, want)
		}
	}

	// The new layout is set and the fonts opened in the old one are not
	// forgotten yet.
	key := fontIDKey{path: font.platformData.fontPath, size: 74}
	setFontID := func(metrics textshape.FontMetrics) {
		fontIDCacheMu.Lock()
		defer fontIDCacheMu.Unlock()
		fontIDCache[key] = metrics
	}
	metrics := openFont(key.path, 74)
	setFontID(textshape.FontMetrics{FontID: textshape.MaxFonts - 1})
	font.HanKerningData("zh-hant", true)
	setFontID(metrics)
	check("a font that is not open in the layout")

	// The layout is changed between two glyphs.
	font.platformData.size = 75
	forgetHanKerningData(t, hanKerningDataKey{font.platformData.fontPath, 75, "zh-hant", true})
	layout := SharedTextLayout()
	defer SetTextLayout(layout)
	SetTextLayout(&layoutReplacedAtBounds{textshape.NewTextLayoutWithProvider(CurrentProvider()), layout})
	font.HanKerningData("zh-hant", true)
	if SharedTextLayout() != layout {
		t.Fatal("test premise: the layout was changed")
	}
	check("a change of the layout")
}

// layoutReplacedAtBounds is a layout that replacement takes the place of when
// it is asked for a glyph's bounds.
type layoutReplacedAtBounds struct {
	textshape.TextLayout
	replacement textshape.TextLayout
}

func (l *layoutReplacedAtBounds) GlyphBounds(int32, uint32) textshape.RectF {
	SetTextLayout(l.replacement)
	return textshape.RectF{}
}

// SetTextLayout forgets what was read from the fonts, as they are opened again
// in the new layout.
func TestSetTextLayout_HanKerningData(t *testing.T) {
	font := notoCJKData(t, "halt", testFontSize)
	before := font.HanKerningData("ja", true)
	if font.HanKerningData("ja", true) != before {
		t.Fatal("test premise: the data is kept")
	}
	SetTextLayout(SharedTextLayout())
	if font.HanKerningData("ja", true) == before {
		t.Error("the data of the layout before is still there")
	}
}

// A font at a size of 0 has empty boxes (SimpleFontData::BoundsForGlyphs,
// platform/fonts/simple_font_data.cc:542), which end at the half of an advance
// of 0. So has one below half a pixel here, as it is opened at 0 pixels.
func TestHanKerningFontData_NoSize(t *testing.T) {
	for _, size := range []float64{0, 0.4} {
		if got := notoCJKData(t, "halt", size).BoundsForGlyph(5); got != (textshape.RectF{}) {
			t.Errorf("%vpx: the box of a glyph is %+v", size, got)
		}
	}
	want := hanKerningFontData{hasAlternateSpacing: true, typeForDot: HanKerningClose, typeForColon: HanKerningClose, typeForSemicolon: HanKerningClose}
	for _, horizontal := range []bool{true, false} {
		if got := *notoCJKData(t, "halt", 0).HanKerningData("ja", horizontal); got != want {
			t.Errorf("horizontal %v: %+v, want %+v", horizontal, got, want)
		}
	}
}

// The font's data is not made for a stretch without a character that may be
// halved, whatever the rest of the segment has
// (HanKerning::AppendFontFeatures, fonts/shaping/han_kerning.cc:237-241).
func TestHanKerningData_NotMadeWithoutCandidate(t *testing.T) {
	font := notoCJKData(t, "halt", 73)
	key := hanKerningDataKey{font.platformData.fontPath, 73, "ja", true}
	forgetHanKerningData(t, key)
	made := func() bool {
		_, ok := hanKerningDataByFont.Load(key)
		return ok
	}
	const text = "国国）"
	kerning := hanKerningOf(text)
	if features, ok := kerning.AppendFontFeatures(0, 6, font, "ja", horizontalHanKerning, nil); ok || features != nil {
		t.Errorf("AppendFontFeatures = %v, %v", features, ok)
	}
	if made() {
		t.Error("the data was made for text without a candidate")
	}
	if _, ok := kerning.AppendFontFeatures(6, 9, font, "ja", horizontalHanKerning, nil); !ok {
		t.Error("AppendFontFeatures of ） = false")
	}
	if !made() {
		t.Error("the data is not kept")
	}
}

func TestHanKerningShouldKern(t *testing.T) {
	for charType := HanKerningOther; charType <= hanKerningInvalid; charType++ {
		for last := HanKerningOther; last <= hanKerningInvalid; last++ {
			want := charType == HanKerningOpen &&
				slices.Contains([]HanKerningCharType{HanKerningOpen, HanKerningMiddle, HanKerningClose, HanKerningOpenNarrow}, last)
			if got := shouldKern(charType, last); got != want {
				t.Errorf("shouldKern(%v, %v) = %v", charType, last, got)
			}
			want = last == HanKerningClose &&
				slices.Contains([]HanKerningCharType{HanKerningClose, HanKerningMiddle, HanKerningCloseNarrow}, charType)
			if got := shouldKernLast(charType, last); got != want {
				t.Errorf("shouldKernLast(%v, %v) = %v", charType, last, got)
			}
		}
	}
}

// Which characters of a text are halved, in one font, and before which it is
// unsafe to break.
func TestHanKerningAppendFontFeatures(t *testing.T) {
	horizontal, vertical := horizontalHanKerning, HanKerningOptions{}
	lineStart, applyStart, applyEnd := horizontal, horizontal, horizontal
	lineStart.IsLineStart, applyStart.ApplyStart, applyEnd.ApplyEnd = true, true, true
	halt := notoCJKData(t, "halt", testFontSize)
	chws, vchw := contextualSpacingData(t, "palt", "chws"), contextualSpacingData(t, "palt", "vchw")
	for _, tc := range []struct {
		name    string
		text    string
		options HanKerningOptions
		// start and end are the stretch; the segment is the whole text.
		start, end int
		want       string
		unsafe     []int
		// inside: both characters of the pairs are in the stretch, so that a
		// font with chws does them itself.
		inside bool
	}{
		// HanKerningTest.ResetFeatures (fonts/shaping/han_kerning_test.cc:170).
		{"close and open", "国）（国", horizontal, 0, 12, "halt=1 （@6", []int{6}, true},
		{"vertical", "国）（国", vertical, 0, 12, "vhal=1 （@6", []int{6}, true},
		{"opens", "（（", horizontal, 0, 6, "halt=1 （@3", []int{3}, true},
		{"closes", "））", horizontal, 0, 6, "halt=1 ）@0", []int{3}, true},
		{"middle dot after and before", "）・（", horizontal, 0, 9, "halt=1 ）@0, halt=1 （@6", []int{3, 6}, true},
		{"two byte middle dot", "）·（", horizontal, 0, 8, "halt=1 ）@0, halt=1 （@5", []int{3, 5}, true},
		{"narrow brackets", "）)(（", horizontal, 0, 8, "halt=1 ）@0, halt=1 （@5", []int{3, 5}, true},
		{"nothing to halve", "（国）国", horizontal, 0, 12, "", nil, false},
		{"dots are closing in Japanese", "。）", horizontal, 0, 6, "halt=1 。@0", []int{3}, true},

		// The edges of the stretch: the characters around it count.
		{"the character before", "）（国", horizontal, 3, 9, "halt=1 （@3", []int{3}, false},
		{"two bytes before", "·（国", horizontal, 2, 8, "halt=1 （@2", []int{2}, false},
		{"four bytes before", "\U0001F600（国", horizontal, 4, 10, "", nil, false},
		{"line start", "）（国", lineStart, 3, 9, "", nil, false},
		{"the character after", "国））", horizontal, 0, 6, "halt=1 ）@3", nil, false},
		{"two bytes after", "国）·", horizontal, 0, 6, "halt=1 ）@3", nil, false},
		{"one byte after", "国）)", horizontal, 0, 6, "halt=1 ）@3", nil, false},
		{"an open after", "国）（", horizontal, 0, 6, "", nil, false},
		{"apply start", "（国", applyStart, 0, 6, "halt=1 （@0", []int{0}, false},
		{"apply start at a line start", "国（国", HanKerningOptions{IsHorizontal: true, IsLineStart: true, ApplyStart: true}, 3, 9, "halt=1 （@3", []int{3}, false},
		{"apply end", "国）国", applyEnd, 0, 6, "halt=1 ）@3", nil, false},
		{"one character", "））・", horizontal, 3, 6, "halt=1 ）@3", nil, false},
	} {
		contextual := chws
		if !tc.options.IsHorizontal {
			contextual = vchw
		}
		for name, font := range map[string]simpleFontData{"halt": halt, "chws": contextual} {
			kerning := hanKerningOf(tc.text)
			features, ok := kerning.AppendFontFeatures(tc.start, tc.end, font, "ja", tc.options, nil)
			if !ok {
				t.Errorf("%s, %s: AppendFontFeatures = false", name, tc.name)
			}
			want, unsafe := tc.want, tc.unsafe
			if name == "chws" && tc.inside {
				want, unsafe = "", nil
			}
			if got := kerned(tc.text, features); got != want {
				t.Errorf("%s, %s: halved %q, want %q", name, tc.name, got, want)
			}
			if got := kerning.UnsafeToBreakBefore(); !slices.Equal(got, unsafe) {
				t.Errorf("%s, %s: unsafe to break before %v, want %v", name, tc.name, got, unsafe)
			}
			kerning.ClearUnsafeToBreakBefore()
			if got := kerning.UnsafeToBreakBefore(); len(got) != 0 {
				t.Errorf("%s, %s: %v after ClearUnsafeToBreakBefore", name, tc.name, got)
			}
		}
	}
}

// A feature of the text that also changes the widths turns the kerning off
// (HanKerning::AppendFontFeatures, fonts/shaping/han_kerning.cc:247-251).
func TestHanKerningAppendFontFeatures_ExclusiveFeatures(t *testing.T) {
	const text = "国）（国"
	font := notoCJKData(t, "halt", testFontSize)
	for _, tc := range []struct {
		feature string
		value   uint32
		want    bool
	}{
		{"halt", 1, false}, {"hwid", 1, false}, {"palt", 1, false}, {"pwid", 1, false}, {"qwid", 1, false},
		{"twid", 2, false}, {"valt", 1, false}, {"vhal", 1, false}, {"vpal", 1, false},
		{"halt", 0, true}, {"palt", 0, true}, {"vpal", 0, true},
		{"TEST", 1, true}, {"fwid", 1, true}, {"chws", 1, true}, {"vert", 1, true},
	} {
		kerning := hanKerningOf(text)
		own := []textshape.FontFeature{ff("kern", 1), ff(tc.feature, tc.value)}
		features, ok := kerning.AppendFontFeatures(0, len(text), font, "ja", horizontalHanKerning, own)
		if ok != tc.want || (len(features) == 1) != tc.want || (len(kerning.UnsafeToBreakBefore()) == 1) != tc.want {
			t.Errorf("with %s=%d: %v, %v, unsafe to break before %v", tc.feature, tc.value, features, ok, kerning.UnsafeToBreakBefore())
		}
	}
}

// A font without halt leaves the text as it is.
func TestHanKerningAppendFontFeatures_FontWithoutHalt(t *testing.T) {
	const text = "）（"
	kerning := hanKerningOf(text)
	features, ok := kerning.AppendFontFeatures(0, len(text), fontDataAt(bundled("Ahem.ttf"), testFontSize), "ja", horizontalHanKerning, nil)
	if ok || features != nil || kerning.UnsafeToBreakBefore() != nil {
		t.Errorf("AppendFontFeatures = %v, %v, unsafe to break before %v", features, ok, kerning.UnsafeToBreakBefore())
	}
}

// The language decides the type of the dots, the colons and the quotes.
func TestHanKerningAppendFontFeatures_Locale(t *testing.T) {
	font := notoCJKData(t, "halt", testFontSize)
	for _, tc := range []struct{ locale, text, want string }{
		// As Chrome 159.0.8154.59 halves them.
		{"ja", "）。）", "halt=1 ）@0, halt=1 。@3"},
		{"zh-hant", "）。）", "halt=1 ）@0"},
		{"ja", "）：）", "halt=1 ）@0"},
		{"zh", "）：）", "halt=1 ）@0, halt=1 ：@3"},
		{"en", "）：）", "halt=1 ）@0"},
		{"ar", "）：）", "halt=1 ）@0"},
		{"ko-KR", "）：）", "halt=1 ）@0"},
		{"ja", "（“（", "halt=1 （@6"},
		{"zh-hans", "（“（", "halt=1 “@3, halt=1 （@6"},
	} {
		features, _ := hanKerningOf(tc.text).AppendFontFeatures(0, len(tc.text), font, tc.locale, horizontalHanKerning, nil)
		if got := kerned(tc.text, features); got != tc.want {
			t.Errorf("%s %q: halved %q, want %q", tc.locale, tc.text, got, tc.want)
		}
	}
}

// The font halves what the features name: the widths of Chrome 159.0.8154.59.
func TestHanKerning_ShapedAdvances(t *testing.T) {
	const text = "国）（国"
	font := notoCJKData(t, "halt", testFontSize)
	ranges, _ := hanKerningOf(text).AppendFontFeatures(0, len(text), font, "ja", horizontalHanKerning, nil)
	var features []textshape.FontFeature
	for _, r := range ranges {
		features = append(features, textshape.FontFeature{
			Tag: r.Tag, Value: r.Value, Start: uint32(characterOffset(text, r.Start)), End: uint32(characterOffset(text, r.End)),
		})
	}
	glyphs, ok := horizontalGlyphShaper(testFontSize, features).shape(font.platformData.fontPath, text, false)
	if !ok {
		t.Fatal("the font cannot be shaped with")
	}
	var advances []float64
	for _, g := range glyphs {
		advances = append(advances, g.Advance)
	}
	if want := []float64{16, 16, 8, 16}; !slices.Equal(advances, want) {
		t.Errorf("advances %v, want %v", advances, want)
	}
}

// When the first font has no glyph for a part of the text, the pairs at the
// edges of what the next font shapes are decided with the types the first one
// gave the characters it kept (HanKerning::PrepareFallback,
// fonts/shaping/han_kerning.cc:339-359). Here the next font has no glyph for
// the dot, which is Other to it.
func TestHanKerningPrepareFallback(t *testing.T) {
	first, next := notoCJKData(t, "halt", testFontSize), notoCJKData(t, "halt-min", testFontSize)
	for _, tc := range []struct {
		text       string
		start, end int
		want       string
	}{
		{"。（国", 3, 9, "halt=1 （@3"},
		{"国）。", 0, 6, "halt=1 ）@3"},
	} {
		for _, fallback := range []bool{false, true} {
			kerning, want := hanKerningOf(tc.text), ""
			kerning.AppendFontFeatures(0, len(tc.text), first, "ja", horizontalHanKerning, nil)
			if fallback {
				kerning.PrepareFallback()
				want = tc.want
			}
			features, ok := kerning.AppendFontFeatures(tc.start, tc.end, next, "ja", horizontalHanKerning, nil)
			if got := kerned(tc.text, features); got != want || !ok {
				t.Errorf("%q, fallback %v: halved %q, %v, want %q", tc.text, fallback, got, ok, want)
			}
		}
	}
}

// PrepareFallback fills in the stretch last looked at, and the characters
// beside it that were used and have no type yet.
func TestHanKerningPrepareFallback_Types(t *testing.T) {
	const text = "国。）：国"
	first, next := notoCJKData(t, "halt", testFontSize), notoCJKData(t, "halt-min", testFontSize)
	kerning := hanKerningOf(text)
	kerning.AppendFontFeatures(6, 9, first, "ja", horizontalHanKerning, nil)
	kerning.PrepareFallback()
	if got, want := typesOf(kerning, text), []HanKerningCharType{hanKerningInvalid, HanKerningClose, HanKerningClose, HanKerningMiddle, hanKerningInvalid}; !slices.Equal(got, want) {
		t.Errorf("types %v, want %v", got, want)
	}
	// The types beside the stretch stay; those of the stretch are the font's.
	kerning.AppendFontFeatures(6, 9, next, "ja", horizontalHanKerning, nil)
	kerning.PrepareFallback()
	if got, want := typesOf(kerning, text), []HanKerningCharType{hanKerningInvalid, HanKerningClose, HanKerningClose, HanKerningMiddle, hanKerningInvalid}; !slices.Equal(got, want) {
		t.Errorf("types after the next font %v, want %v", got, want)
	}
	kerning.AppendFontFeatures(0, len(text), next, "ja", horizontalHanKerning, nil)
	kerning.PrepareFallback()
	if got, want := typesOf(kerning, text), []HanKerningCharType{HanKerningOther, HanKerningOther, HanKerningClose, HanKerningOther, HanKerningOther}; !slices.Equal(got, want) {
		t.Errorf("types of the next font %v, want %v", got, want)
	}
}

// typesOf returns the types kerning keeps for the characters of text.
func typesOf(kerning *HanKerning, text string) []HanKerningCharType {
	var types []HanKerningCharType
	for offset := range text {
		if offset < len(kerning.charTypes) {
			types = append(types, kerning.charTypes[offset])
		}
	}
	return types
}
