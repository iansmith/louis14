// Package character holds the ports of Blink's Character
// (platform/text/character.h) that pkg/css calls. pkg/text, which holds the
// others, imports pkg/css and so cannot be imported by it.
package character

// FullwidthVariant is not implemented yet.
func FullwidthVariant(codePoint rune) rune { return codePoint }

// FullSizeKanaVariant is not implemented yet.
func FullSizeKanaVariant(codePoint rune) rune { return codePoint }
