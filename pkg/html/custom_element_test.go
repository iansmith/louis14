package html

import "testing"

// CustomElement::IsValidName (core/html/custom/custom_element.h:38-68 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): a hyphen after the first
// character, an ASCII lower alpha first, a valid element local name, no
// ASCII upper alpha, and not one of the hyphenated names of other specs.
func TestCustomElementIsValidName(t *testing.T) {
	for _, name := range []string{"x-foo", "a-", "x-foo-bar", "x-1", "x-é", "x.y-z", "x-:_"} {
		if !CustomElementIsValidName(name) {
			t.Errorf("CustomElementIsValidName(%q) = false", name)
		}
	}
	for _, name := range []string{
		"", "div", "x", "-x", "-", "1-x", "X-foo", "x-Foo", "é-x",
		"x- y", "x-\ty", "x-/", "x->", "x-\x00",
		"annotation-xml", "color-profile", "font-face", "font-face-src", "font-face-uri",
		"font-face-format", "font-face-name", "missing-glyph",
	} {
		if CustomElementIsValidName(name) {
			t.Errorf("CustomElementIsValidName(%q) = true", name)
		}
	}
}
