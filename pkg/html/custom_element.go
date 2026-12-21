package html

import "strings"

// CustomElementIsValidName reports whether name is a valid custom element
// name: it has a hyphen after its first character, starts with an ASCII
// lower alpha, is a valid element local name, has no ASCII upper alpha and
// is not a hyphenated element name of another specification. Mirrors
// CustomElement::IsValidName (core/html/custom/custom_element.h:38-68 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 has no embedder names.
func CustomElementIsValidName(name string) bool {
	if len(name) < 2 || !strings.Contains(name[1:], "-") {
		return false
	}
	if name[0] < 'a' || name[0] > 'z' {
		return false
	}
	// Document::IsValidElementLocalName for a name that starts with an ASCII
	// alpha (ParseElementLocalName, core/dom/document.cc:590-605 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): no NUL, ASCII whitespace,
	// "/" or ">".
	if strings.ContainsAny(name, "\x00\t\n\f\r />") {
		return false
	}
	if strings.ContainsFunc(name, func(r rune) bool { return 'A' <= r && r <= 'Z' }) {
		return false
	}
	return !customElementIsHyphenatedSpecElementName(name)
}

// customElementIsHyphenatedSpecElementName mirrors
// CustomElement::IsHyphenatedSpecElementName (core/html/custom/
// custom_element.cc:68-85 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func customElementIsHyphenatedSpecElementName(name string) bool {
	switch name {
	case "annotation-xml", "color-profile", "font-face", "font-face-src", "font-face-uri",
		"font-face-format", "font-face-name", "missing-glyph":
		return true
	}
	return false
}
