package svg

import "math"

// SvgCharacterData is what the x, y, dx, dy and rotate attributes of the
// text positioning elements resolve to for one addressable character, with
// whether that character starts an anchored chunk. A value no attribute
// gave is the empty value, so the zero SvgCharacterData is not "nothing
// set": build one with NewSvgCharacterData. Mirrors Blink's SvgCharacterData
// (core/layout/svg/svg_character_data.h:29-55 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; a bare `:N` in this file is that
// file at that commit).
type SvgCharacterData struct {
	X, Y, Dx, Dy, Rotate float64
	AnchoredChunk        bool
}

// NewSvgCharacterData returns a SvgCharacterData with every value unset and
// no anchored chunk, as SvgCharacterData's constructor does (:50-55 of the
// same file).
func NewSvgCharacterData() SvgCharacterData {
	empty := svgCharacterDataEmptyValue()
	return SvgCharacterData{X: empty, Y: empty, Dx: empty, Dy: empty, Rotate: empty}
}

// svgCharacterDataEmptyValue is the value of an unset x, y, dx, dy or
// rotate: SvgCharacterData::EmptyValue (:33).
func svgCharacterDataEmptyValue() float64 { return math.NaN() }

// isSvgCharacterDataEmptyValue mirrors SvgCharacterData::IsEmptyValue
// (:34).
func isSvgCharacterDataEmptyValue(value float64) bool { return math.IsNaN(value) }

func (d SvgCharacterData) HasX() bool      { return !isSvgCharacterDataEmptyValue(d.X) }
func (d SvgCharacterData) HasY() bool      { return !isSvgCharacterDataEmptyValue(d.Y) }
func (d SvgCharacterData) HasDx() bool     { return !isSvgCharacterDataEmptyValue(d.Dx) }
func (d SvgCharacterData) HasDy() bool     { return !isSvgCharacterDataEmptyValue(d.Dy) }
func (d SvgCharacterData) HasRotate() bool { return !isSvgCharacterDataEmptyValue(d.Rotate) }
