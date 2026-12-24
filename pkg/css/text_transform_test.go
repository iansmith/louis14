package css

import (
	"slices"
	"testing"

	"louis14/pkg/wtf"
)

// TestTextTransform_Grammar pins that a text-transform declaration is
// checked when it is parsed, with ConsumeTextTransform's grammar
// (core/css/properties/css_parsing_utils.cc:9325-9383 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :9318 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b):
// `none | [capitalize | uppercase | lowercase] || full-width ||
// full-size-kana | math-auto`. An invalid declaration is dropped, so an
// earlier valid one of the block still applies, and the value is kept in
// the order case keyword, full-width, full-size-kana.
func TestTextTransform_Grammar(t *testing.T) {
	const (
		upper = TextTransformUppercase
		width = TextTransformFullWidth
		kana  = TextTransformFullSizeKana
	)
	for _, tc := range []struct {
		name, decls string
		want        TextTransform
		wantValue   string
	}{
		{"none", "text-transform: none", TextTransformNone, "none"},
		{"capitalize", "text-transform: capitalize", TextTransformCapitalize, "capitalize"},
		{"uppercase", "text-transform: uppercase", upper, "uppercase"},
		{"lowercase", "text-transform: lowercase", TextTransformLowercase, "lowercase"},
		{"full-width", "text-transform: full-width", width, "full-width"},
		{"full-size-kana", "text-transform: full-size-kana", kana, "full-size-kana"},
		{"math-auto", "text-transform: math-auto", TextTransformMathAuto, "math-auto"},
		{"keywords are ASCII case-insensitive", "text-transform: UpperCase", upper, "uppercase"},
		{"a case keyword with full-width", "text-transform: uppercase full-width", upper | width, "uppercase full-width"},
		{"the order of the keywords is free", "text-transform: full-size-kana full-width uppercase", upper | width | kana, "uppercase full-width full-size-kana"},
		{"full-width before full-size-kana", "text-transform: full-size-kana full-width", width | kana, "full-width full-size-kana"},
		{"a later valid declaration wins", "text-transform: uppercase; text-transform: lowercase", TextTransformLowercase, "lowercase"},
		{"an unknown keyword", "text-transform: uppercase; text-transform: bogus", upper, "uppercase"},
		{"an unknown keyword after a known one", "text-transform: uppercase; text-transform: lowercase bogus", upper, "uppercase"},
		{"two case keywords", "text-transform: uppercase; text-transform: capitalize lowercase", upper, "uppercase"},
		{"full-width twice", "text-transform: uppercase; text-transform: full-width full-width", upper, "uppercase"},
		{"none with a keyword", "text-transform: uppercase; text-transform: none full-width", upper, "uppercase"},
		{"a keyword with none", "text-transform: uppercase; text-transform: full-width none", upper, "uppercase"},
		{"math-auto with a keyword", "text-transform: uppercase; text-transform: math-auto full-width", upper, "uppercase"},
		{"a keyword with math-auto", "text-transform: uppercase; text-transform: lowercase math-auto", upper, "uppercase"},
		{"a length", "text-transform: uppercase; text-transform: 10px", upper, "uppercase"},
		{"a string", `text-transform: uppercase; text-transform: "lowercase"`, upper, "uppercase"},
		{"commas", "text-transform: uppercase; text-transform: lowercase, full-width", upper, "uppercase"},
		{"an invalid declaration alone leaves the initial value", "text-transform: bogus", TextTransformNone, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			style := ParseInlineStyle(tc.decls, nil)
			value, _ := style.Get("text-transform")
			if got := style.GetTextTransform(); got != tc.want || value != tc.wantValue {
				t.Errorf("%q: GetTextTransform() = %#x (value %q), want %#x (value %q)", tc.decls, got, value, tc.want, tc.wantValue)
			}
		})
	}
}

// textTransformStyle is a style with text-transform, a content language
// and white-space.
func textTransformStyle(transform, locale, whiteSpace string) *Style {
	style := NewStyle()
	style.Set("text-transform", transform)
	if locale != "" {
		style.Set("-webkit-locale", `"`+locale+`"`)
	}
	if whiteSpace != "" {
		style.Set("white-space", whiteSpace)
	}
	return style
}

// TestApplyTextTransform is ComputedStyle::ApplyTextTransform
// (core/style/computed_style.cc:1969-2034 @
// feb46ee808abee961e9321277b70b55697d3f8ad; :1968 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the case keyword first, with
// the case mapping of the content language, then full-width, then
// full-size-kana; math-auto alone and for a text of one character only.
// The offsets of the map are byte offsets.
func TestApplyTextTransform(t *testing.T) {
	type entry struct{ source, target int }
	sameEntry := func(got wtf.TextOffsetMapEntry, want entry) bool {
		return got.Source == want.source && got.Target == want.target
	}
	for _, tc := range []struct {
		name                          string
		transform, locale, whiteSpace string
		text                          string
		previous                      rune // the character before the text; a space if zero
		want                          string
		wantMap                       []entry
	}{
		{name: "none", transform: "none", text: "aß", want: "aß"},
		{name: "uppercase", transform: "uppercase", text: "abc", want: "ABC"},
		// ß (2 bytes) is SS (2 bytes): no entry.
		{name: "uppercase sharp s", transform: "uppercase", text: "aßb", want: "ASSB"},
		{name: "uppercase ligature", transform: "uppercase", text: "aﬁb", want: "AFIB", wantMap: []entry{{4, 3}}},
		{name: "uppercase supplementary", transform: "uppercase", text: "\U00010428", want: "\U00010400"},
		{name: "lowercase", transform: "lowercase", text: "ABC ΑΣ", want: "abc ας"},
		{name: "lowercase dotted I", transform: "lowercase", text: "İ", want: "i\u0307", wantMap: []entry{{2, 3}}},
		{name: "capitalize", transform: "capitalize", text: "abc def", want: "Abc Def"},
		{name: "capitalize after a letter", transform: "capitalize", text: "abc def", previous: 'x', want: "abc Def"},
		{name: "capitalize after a digit", transform: "capitalize", text: "abc", previous: '1', want: "Abc"},
		{name: "capitalize keeps the other letters", transform: "capitalize", text: "aBC dEF", want: "ABC DEF"},
		{name: "capitalize ligature", transform: "capitalize", text: "ﬁn", want: "Fin", wantMap: []entry{{3, 2}}},
		{name: "uppercase Turkish", transform: "uppercase", locale: "tr", text: "iı", want: "İI", wantMap: []entry{{1, 2}, {3, 3}}},
		{name: "uppercase Azeri with a region", transform: "uppercase", locale: "az-Latn-AZ", text: "i", want: "İ", wantMap: []entry{{1, 2}}},
		{name: "lowercase Turkish", transform: "lowercase", locale: "tr", text: "Iİ", want: "ıi", wantMap: []entry{{1, 2}, {3, 3}}},
		{name: "uppercase Greek", transform: "uppercase", locale: "el", text: "άδικος", want: "ΑΔΙΚΟΣ"},
		{name: "uppercase Greek without the language", transform: "uppercase", text: "ά", want: "Ά"},
		{name: "lowercase Lithuanian", transform: "lowercase", locale: "lt", text: "Ì", want: "i\u0307\u0300", wantMap: []entry{{2, 5}}},
		{name: "capitalize Dutch", transform: "capitalize", locale: "nl", text: "ijsland", want: "IJsland"},
		{name: "capitalize without Dutch", transform: "capitalize", locale: "en", text: "ijsland", want: "Ijsland"},
		// Collapsible spaces stay: a full-width space does not collapse.
		{name: "full-width", transform: "full-width", text: "a b", want: "ａ ｂ", wantMap: []entry{{1, 3}, {3, 7}}},
		{name: "full-width with preserved spaces", transform: "full-width", whiteSpace: "pre", text: "a b", want: "ａ\u3000ｂ", wantMap: []entry{{1, 3}, {2, 6}, {3, 9}}},
		{name: "full-width with break-spaces", transform: "full-width", whiteSpace: "break-spaces", text: " ", want: "\u3000", wantMap: []entry{{1, 3}}},
		{name: "full-width with pre-line", transform: "full-width", whiteSpace: "pre-line", text: " ", want: " "},
		{name: "full-width leaves a supplementary character", transform: "full-width", text: "\U0001f600a", want: "\U0001f600ａ", wantMap: []entry{{5, 7}}},
		{name: "full-width half-width katakana", transform: "full-width", text: "ｱ", want: "ア"},
		// Byte for byte: each byte of ß goes with one S.
		{name: "uppercase full-width", transform: "uppercase full-width", text: "aß", want: "ＡＳＳ", wantMap: []entry{{1, 3}, {2, 6}, {3, 9}}},
		{name: "full-size-kana", transform: "full-size-kana", text: "ぁァ", want: "あア"},
		{name: "full-size-kana supplementary", transform: "full-size-kana", text: "a\U0001b132b", want: "aこb", wantMap: []entry{{5, 4}}},
		{name: "full-width full-size-kana", transform: "full-width full-size-kana", text: "ｧ", want: "ア"},
		{name: "uppercase full-size-kana composes the maps", transform: "uppercase full-size-kana", text: "ﬁ\U0001b132", want: "FIこ", wantMap: []entry{{3, 2}, {7, 5}}},
		{name: "math-auto", transform: "math-auto", text: "x", want: "\U0001d465", wantMap: []entry{{1, 4}}},
		{name: "math-auto Greek", transform: "math-auto", text: "α", want: "\U0001d6fc", wantMap: []entry{{2, 4}}},
		{name: "math-auto of two characters", transform: "math-auto", text: "xy", want: "xy"},
		{name: "math-auto of a supplementary character", transform: "math-auto", text: "\U00010428", want: "\U00010428"},
		{name: "math-auto of a digit", transform: "math-auto", text: "1", want: "1"},
		{name: "empty", transform: "uppercase", text: "", want: ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			style := textTransformStyle(tc.transform, tc.locale, tc.whiteSpace)
			previous := tc.previous
			if previous == 0 {
				previous = ' '
			}
			var offsetMap wtf.TextOffsetMap
			got := style.ApplyTextTransform(tc.text, previous, &offsetMap)
			if got != tc.want {
				t.Errorf("ApplyTextTransform(%q) = %q, want %q", tc.text, got, tc.want)
			}
			if !slices.EqualFunc(offsetMap.Entries(), tc.wantMap, sameEntry) {
				t.Errorf("ApplyTextTransform(%q): map %v, want %v", tc.text, offsetMap.Entries(), tc.wantMap)
			}
			// The map is optional.
			if got := style.ApplyTextTransform(tc.text, previous, nil); got != tc.want {
				t.Errorf("ApplyTextTransform(%q) without a map = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}
