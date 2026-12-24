// Package character holds the ports of Blink's Character
// (platform/text/character.h @ feb46ee808abee961e9321277b70b55697d3f8ad)
// that pkg/css calls. pkg/text, which holds the others, imports pkg/css and
// so cannot be imported by it.
package character

// fullwidthKatakana holds the full-width form of each half-width Katakana
// character and punctuation mark, U+FF61..U+FF9F.
var fullwidthKatakana = [...]rune{
	0x3002, 0x300c, 0x300d, 0x3001, 0x30fb, 0x30f2, 0x30a1, 0x30a3,
	0x30a5, 0x30a7, 0x30a9, 0x30e3, 0x30e5, 0x30e7, 0x30c3, 0x30fc,
	0x30a2, 0x30a4, 0x30a6, 0x30a8, 0x30aa, 0x30ab, 0x30ad, 0x30af,
	0x30b1, 0x30b3, 0x30b5, 0x30b7, 0x30b9, 0x30bb, 0x30bd, 0x30bf,
	0x30c1, 0x30c4, 0x30c6, 0x30c8, 0x30ca, 0x30cb, 0x30cc, 0x30cd,
	0x30ce, 0x30cf, 0x30d2, 0x30d5, 0x30d8, 0x30db, 0x30de, 0x30df,
	0x30e0, 0x30e1, 0x30e2, 0x30e4, 0x30e6, 0x30e8, 0x30e9, 0x30ea,
	0x30eb, 0x30ec, 0x30ed, 0x30ef, 0x30f3, 0x3099, 0x309a,
}

// halfwidthHangul holds the runs of half-width Hangul letters, each with
// the full-width form of its first letter; the forms of a run follow in
// the same order. Blink lists the 52 pairs one by one.
var halfwidthHangul = [...]struct{ first, last, fullwidth rune }{
	{0xffa0, 0xffa0, 0x3164},
	{0xffa1, 0xffbe, 0x3131},
	{0xffc2, 0xffc7, 0x314f},
	{0xffca, 0xffcf, 0x3155},
	{0xffd2, 0xffd7, 0x315b},
	{0xffda, 0xffdc, 0x3161},
}

// FullwidthVariant is unicode::FullwidthVariant (platform/text/
// character.cc:400-493 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// Character::FullwidthVariant, :388 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the full-width form of
// codePoint for text-transform: full-width, and codePoint itself where it
// has none.
func FullwidthVariant(codePoint rune) rune {
	// ASCII printable characters (U+0021..U+007E) to full-width
	// (U+FF01..U+FF5E).
	if codePoint >= 0x21 && codePoint <= 0x7e {
		return codePoint + 0xfee0
	}
	if codePoint >= 0xff61 && codePoint <= 0xff9f {
		return fullwidthKatakana[codePoint-0xff61]
	}
	for _, run := range halfwidthHangul {
		if codePoint >= run.first && codePoint <= run.last {
			return run.fullwidth + codePoint - run.first
		}
	}
	switch codePoint {
	case ' ': // Space
		return 0x3000
	case 0x00a2: // Cent sign
		return 0xffe0
	case 0x00a3: // Pound sign
		return 0xffe1
	case 0x00ac: // Not sign
		return 0xffe2
	case 0x00af: // Macron
		return 0xffe3
	case 0x00a6: // Broken bar
		return 0xffe4
	case 0x00a5: // Yen sign
		return 0xffe5
	case 0x20a9: // Won sign
		return 0xffe6
	case 0x2985: // Left white parenthesis
		return 0xff5f
	case 0x2986: // Right white parenthesis
		return 0xff60
	case 0xffe8: // Halfwidth forms light vertical
		return 0x2502
	case 0xffe9: // Halfwidth leftwards arrow
		return 0x2190
	case 0xffea: // Halfwidth upwards arrow
		return 0x2191
	case 0xffeb: // Halfwidth rightwards arrow
		return 0x2192
	case 0xffec: // Halfwidth downwards arrow
		return 0x2193
	case 0xffed: // Halfwidth black square
		return 0x25a0
	case 0xffee: // Halfwidth white circle
		return 0x25cb
	}
	return codePoint
}

// FullSizeKanaVariant is unicode::FullSizeKanaVariant (platform/text/
// character.cc:495-617 @ feb46ee808abee961e9321277b70b55697d3f8ad;
// Character::FullSizeKanaVariant, :483 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the full-size kana of a small
// kana for text-transform: full-size-kana, and codePoint itself where it
// is no small kana.
func FullSizeKanaVariant(codePoint rune) rune {
	switch codePoint {
	case 0x3041: // Hiragana small a
		return 0x3042
	case 0x3043: // Hiragana small i
		return 0x3044
	case 0x3045: // Hiragana small u
		return 0x3046
	case 0x3047: // Hiragana small e
		return 0x3048
	case 0x3049: // Hiragana small o
		return 0x304a
	case 0x3063: // Hiragana small tu
		return 0x3064
	case 0x3083: // Hiragana small ya
		return 0x3084
	case 0x3085: // Hiragana small yu
		return 0x3086
	case 0x3087: // Hiragana small yo
		return 0x3088
	case 0x308e: // Hiragana small wa
		return 0x308f
	case 0x3095: // Hiragana small ka
		return 0x304b
	case 0x3096: // Hiragana small ke
		return 0x3051
	case 0x30a1: // Katakana small a
		return 0x30a2
	case 0x30a3: // Katakana small i
		return 0x30a4
	case 0x30a5: // Katakana small u
		return 0x30a6
	case 0x30a7: // Katakana small e
		return 0x30a8
	case 0x30a9: // Katakana small o
		return 0x30aa
	case 0x30c3: // Katakana small tu
		return 0x30c4
	case 0x30e3: // Katakana small ya
		return 0x30e4
	case 0x30e5: // Katakana small yu
		return 0x30e6
	case 0x30e7: // Katakana small yo
		return 0x30e8
	case 0x30ee: // Katakana small wa
		return 0x30ef
	case 0x30f5: // Katakana small ka
		return 0x30ab
	case 0x30f6: // Katakana small ke
		return 0x30b1
	case 0x31f0: // Katakana small ku
		return 0x30af
	case 0x31f1: // Katakana small si
		return 0x30b7
	case 0x31f2: // Katakana small su
		return 0x30b9
	case 0x31f3: // Katakana small to
		return 0x30c8
	case 0x31f4: // Katakana small nu
		return 0x30cc
	case 0x31f5: // Katakana small ha
		return 0x30cf
	case 0x31f6: // Katakana small hi
		return 0x30d2
	case 0x31f7: // Katakana small hu
		return 0x30d5
	case 0x31f8: // Katakana small he
		return 0x30d8
	case 0x31f9: // Katakana small ho
		return 0x30db
	case 0x31fa: // Katakana small mu
		return 0x30e0
	case 0x31fb: // Katakana small ra
		return 0x30e9
	case 0x31fc: // Katakana small ri
		return 0x30ea
	case 0x31fd: // Katakana small ru
		return 0x30eb
	case 0x31fe: // Katakana small re
		return 0x30ec
	case 0x31ff: // Katakana small ro
		return 0x30ed
	case 0x1b132: // Hiragana small ko
		return 0x3053
	case 0x1b150: // Hiragana small wi
		return 0x3090
	case 0x1b151: // Hiragana small we
		return 0x3091
	case 0x1b152: // Hiragana small wo
		return 0x3092
	case 0x1b155: // Katakana small ko
		return 0x30b3
	case 0x1b164: // Katakana small wi
		return 0x30f0
	case 0x1b165: // Katakana small we
		return 0x30f1
	case 0x1b166: // Katakana small wo
		return 0x30f2
	case 0x1b167: // Katakana small n
		return 0x30f3
	case 0xff67: // Halfwidth katakana small a
		return 0xff71
	case 0xff68: // Halfwidth katakana small i
		return 0xff72
	case 0xff69: // Halfwidth katakana small u
		return 0xff73
	case 0xff6a: // Halfwidth katakana small e
		return 0xff74
	case 0xff6b: // Halfwidth katakana small o
		return 0xff75
	case 0xff6c: // Halfwidth katakana small ya
		return 0xff94
	case 0xff6d: // Halfwidth katakana small yu
		return 0xff95
	case 0xff6e: // Halfwidth katakana small yo
		return 0xff96
	case 0xff6f: // Halfwidth katakana small tu
		return 0xff82
	}
	return codePoint
}
