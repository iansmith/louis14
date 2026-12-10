package text

import "math"

// FontHeight is an ascent and a descent around a baseline, in line-relative
// terms: Ascent reaches toward the line-over side and Descent toward the
// line-under side. Inline layout unites the heights of a line's boxes to
// size the line box. Mirrors blink::FontHeight
// (third_party/blink/renderer/platform/fonts/font_height.h:17-58 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), in float64 pixels where Blink
// holds LayoutUnits.
type FontHeight struct {
	Ascent, Descent float64
}

// EmptyFontHeight is the height of nothing, which leaves any height it is
// united with unchanged: zero is a valid non-empty value. Mirrors
// blink::FontHeight::Empty (font_height.h:22-25 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with negative infinity for
// LayoutUnit::Min().
func EmptyFontHeight() FontHeight {
	return FontHeight{Ascent: math.Inf(-1), Descent: math.Inf(-1)}
}

// IsEmpty mirrors blink::FontHeight::IsEmpty (font_height.h:26-28 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (h FontHeight) IsEmpty() bool {
	return math.IsInf(h.Ascent, -1) && math.IsInf(h.Descent, -1)
}

// LineHeight mirrors blink::FontHeight::LineHeight (font_height.h:30 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (h FontHeight) LineHeight() float64 {
	return h.Ascent + h.Descent
}

// AddLeading adds the leading space to each side. Mirrors
// blink::FontHeight::AddLeading (platform/fonts/font_height.cc:9-13 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (h *FontHeight) AddLeading(leadingSpace FontHeight) {
	h.Ascent += leadingSpace.Ascent
	h.Descent += leadingSpace.Descent
}

// Move moves the height by delta in the line progression direction (toward
// line-under). Mirrors blink::FontHeight::Move (font_height.cc:15-19 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (h *FontHeight) Move(delta float64) {
	h.Ascent -= delta
	h.Descent += delta
}

// Unite grows the height to hold other. Mirrors blink::FontHeight::Unite
// (font_height.cc:21-24 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (h *FontHeight) Unite(other FontHeight) {
	h.Ascent = math.Max(h.Ascent, other.Ascent)
	h.Descent = math.Max(h.Descent, other.Descent)
}
