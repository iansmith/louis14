package wtf

// ItalicMathVariant is unicode::ItalicMathVariant (platform/wtf/text/
// math_transform.cc:42-133 @ feb46ee808abee961e9321277b70b55697d3f8ad; the
// same lines @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the italic
// character of the Mathematical Alphanumeric Symbols block for a Latin or
// Greek letter, and codePoint itself where there is none.
func ItalicMathVariant(codePoint rune) rune {
	const (
		mathItalicUpperA     = 0x1d434
		mathItalicSmallA     = 0x1d44e
		mathItalicUpperAlpha = 0x1d6e2
		mathItalicSmallAlpha = 0x1d6fc
	)
	switch {
	case codePoint == 0x03a2, codePoint == 0x03dc, codePoint == 0x03dd:
		// The hole at the capital theta of the block, and the digammas:
		// nothing at these code points is transformed.
		return codePoint
	case codePoint == 0x0131:
		return 0x1d6a4 // MATHEMATICAL ITALIC SMALL DOTLESS I
	case codePoint == 0x0237:
		return 0x1d6a5 // MATHEMATICAL ITALIC SMALL DOTLESS J
	case 'A' <= codePoint && codePoint <= 'Z':
		return mathItalicUpperA + codePoint - 'A'
	case codePoint == 'h':
		// The block has a hole at the italic small h: PLANCK CONSTANT.
		return 0x210e
	case 'a' <= codePoint && codePoint <= 'z':
		return mathItalicSmallA + codePoint - 'a'
	case 0x0391 <= codePoint && codePoint <= 0x03a9:
		return mathItalicUpperAlpha + codePoint - 0x0391
	case 0x03b1 <= codePoint && codePoint <= 0x03c9:
		return mathItalicSmallAlpha + codePoint - 0x03b1
	}
	// The symbols of the block that are not in the order of the alphabet.
	switch codePoint {
	case 0x03f4: // GREEK CAPITAL THETA SYMBOL
		return 0x1d6f3
	case 0x2207: // NABLA
		return 0x1d6fb
	case 0x2202: // PARTIAL DIFFERENTIAL
		return 0x1d715
	case 0x03f5: // GREEK LUNATE EPSILON SYMBOL
		return 0x1d716
	case 0x03d1: // GREEK THETA SYMBOL
		return 0x1d717
	case 0x03f0: // GREEK KAPPA SYMBOL
		return 0x1d718
	case 0x03d5: // GREEK PHI SYMBOL
		return 0x1d719
	case 0x03f1: // GREEK RHO SYMBOL
		return 0x1d71a
	case 0x03d6: // GREEK PI SYMBOL
		return 0x1d71b
	}
	return codePoint
}
