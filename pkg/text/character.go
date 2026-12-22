package text

// IsCollapsibleSpace reports whether c is a collapsible white space
// character of CSS Text 3 §4.1 (space, LF, tab, CR): the characters
// white-space collapsing and the line's leading and trailing space handling
// act on. No other Unicode space is one: U+00A0, U+2003 and U+3000 are kept
// as written. Mirrors Character::IsCollapsibleSpace
// (platform/text/character.h:150-153 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsCollapsibleSpace(c rune) bool {
	return c == ' ' || c == '\n' || c == '\t' || c == '\r'
}

// IsASCIISpace reports whether c is ASCII white space: space, tab, LF, VT,
// FF or CR. Mirrors WTF's IsASCIISpace (platform/wtf/text/ascii_ctype.h).
// Unverified at a9f50e522efa9005e6ec765a9a785c74f5c2c86b: platform/wtf is
// not in the pinned local checkout, so the set is as layout/svg already
// had it.
func IsASCIISpace(c rune) bool {
	return c == ' ' || (c >= '\t' && c <= '\r')
}

// IsOtherSpaceSeparator reports whether c is the other space separator
// Blink knows, U+3000 IDEOGRAPHIC SPACE: it is not collapsible, and it
// hangs at the end of a line. Mirrors Character::IsOtherSpaceSeparator
// (platform/text/character.h:155-158 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsOtherSpaceSeparator(c rune) bool {
	return c == kIdeographicSpace
}
