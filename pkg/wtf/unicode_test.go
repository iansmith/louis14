package wtf

import "testing"

// TestUnicodeData: the generated tables hold Unicode 17 data, the version
// of the ICU that Chromium 159 has, and not that of Go's unicode package.
func TestUnicodeData(t *testing.T) {
	// U+1C89 CYRILLIC CAPITAL LETTER TJE, Unicode 16.
	if got := simpleLower(0x1c89); got != 0x1c8a {
		t.Errorf("simple lower of U+1C89 = %U, want U+1C8A", got)
	}
	if got := simpleUpper(0x1c8a); got != 0x1c89 {
		t.Errorf("simple upper of U+1C8A = %U, want U+1C89", got)
	}
	if got := simpleTitle(0x01c6); got != 0x01c5 {
		t.Errorf("simple title of U+01C6 = %U, want U+01C5", got)
	}
	if got := simpleUpper('1'); got != '1' {
		t.Errorf("simple upper of a digit = %U", got)
	}
	if !isCased('a') || isCased('1') || !isCased(0x10428) {
		t.Error("Cased is wrong for a, 1 or U+10428")
	}
	if !isCaseIgnorable('\'') || !isCaseIgnorable(0x0301) || isCaseIgnorable('a') {
		t.Error("Case_Ignorable is wrong for ', U+0301 or a")
	}
	if !isSoftDotted('i') || !isSoftDotted(0x012f) || isSoftDotted('I') {
		t.Error("Soft_Dotted is wrong for i, U+012F or I")
	}
	if dotTypeOf(0x0307) != dotAbove || dotTypeOf(0x0323) != dotOtherAccent || dotTypeOf('i') != dotSoftDotted || dotTypeOf('a') != dotNone {
		t.Error("the dot type is wrong for U+0307, U+0323, i or a")
	}
	// u_isalpha: general category L.
	for _, c := range []rune{'a', 0x00df, 0x4e00, 0x02b0, 0x10300, 0x20000} {
		if !isAlpha(c) {
			t.Errorf("%U is not a letter", c)
		}
	}
	for _, c := range []rune{' ', '1', 0x00a0, 0x0301, '@', 0x2160} {
		if isAlpha(c) {
			t.Errorf("%U is a letter", c)
		}
	}
	// General category M: Mn, Mc and Me. U+0897 is new in Unicode 16.
	for _, c := range []rune{0x0301, 0x0903, 0x20dd, 0x0897, 0x3099, 0xe0100} {
		if !IsGcMark(c) {
			t.Errorf("%U is not a mark", c)
		}
	}
	for _, c := range []rune{'a', ' ', 0x02b0, 0x309b, 0x3042} {
		if IsGcMark(c) {
			t.Errorf("%U is a mark", c)
		}
	}
	// ustrcase_isLNS: letters but uncased modifier letters, numbers,
	// symbols and private use characters.
	for _, c := range []rune{'a', '1', '+', 0xe000, 0x02b0, 0x2160} {
		if !isLNS(c) {
			t.Errorf("%U is not LNS", c)
		}
	}
	for _, c := range []rune{' ', '(', 0x0301, 0x00a1, 0x02bc} {
		if isLNS(c) {
			t.Errorf("%U is LNS", c)
		}
	}
}
