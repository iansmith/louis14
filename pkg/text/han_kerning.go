package text

import (
	"louis14/pkg/css"

	"mazarin/textshape"
)

type HanKerningCharType uint8

const (
	HanKerningOther HanKerningCharType = iota
	HanKerningOpen
	HanKerningClose
	HanKerningMiddle
	HanKerningOpenNarrow
	HanKerningCloseNarrow
	HanKerningDot
	HanKerningColon
	HanKerningSemicolon
	HanKerningOpenQuote
	HanKerningCloseQuote
	hanKerningInvalid
)

func HanKerningMayApply(text string) bool { return false }

type HanKerningOptions struct {
	IsHorizontal, IsLineStart, ApplyStart, ApplyEnd bool
}

type FontFeatureRange struct {
	Tag        [4]byte
	Value      uint32
	Start, End int
}

type HanKerning struct {
	charTypes []HanKerningCharType
}

func NewHanKerning(text string, start, end int, trim css.TextSpacingTrim) *HanKerning {
	return &HanKerning{}
}

func (k *HanKerning) MayApply() bool { return false }

func (k *HanKerning) UnsafeToBreakBefore() []int { return nil }

func (k *HanKerning) ClearUnsafeToBreakBefore() {}

func (k *HanKerning) AppendFontFeatures(start, end int, font simpleFontData, locale string, options HanKerningOptions, own []textshape.FontFeature) ([]FontFeatureRange, bool) {
	return nil, false
}

func (k *HanKerning) PrepareFallback() {}

type hanKerningFontData struct {
	hasAlternateSpacing, hasContextualSpacing, isQuoteFullwidth bool
	typeForDot, typeForColon, typeForSemicolon                  HanKerningCharType
}

type hanKerningGlyph struct {
	glyph               Glyph
	advance, start, end float64
}

func hanKerningCharTypeFromBounds(glyphs []hanKerningGlyph) HanKerningCharType {
	return HanKerningOther
}

func (data *hanKerningFontData) getCharType(c rune) HanKerningCharType {
	return HanKerningOther
}

func shouldKern(charType, last HanKerningCharType) bool { return false }

func shouldKernLast(charType, last HanKerningCharType) bool { return false }
