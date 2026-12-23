package text

import "unicode"

// RenderOrientation is how the characters of a run of vertical text under
// text-orientation: mixed are drawn. Mirrors OrientationIterator::
// RenderOrientation (platform/fonts/orientation_iterator.h:19-23 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type RenderOrientation uint8

const (
	// OrientationKeep: upright.
	OrientationKeep RenderOrientation = iota
	// OrientationRotateSideways: rotated 90° clockwise.
	OrientationRotateSideways
)

// OrientationIterator cuts text into runs of one RenderOrientation. Mirrors
// OrientationIterator (platform/fonts/orientation_iterator.cc:36-82 @
// feb46ee808abee961e9321277b70b55697d3f8ad; 13-48 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type OrientationIterator struct {
	text   string
	offset int
	// emojiZWJVerticalOrientation is Blink's runtime feature
	// EmojiZWJVerticalOrientation, enabled in feb46ee8: a zero width joiner,
	// and an emoji it joins to another, stay in the run of the emoji before
	// them. Without it Grapheme_Extend is also that of Go's Unicode version, by
	// isGraphemeExtendedForLayout. Temporary: only OrientationRuns turns it off;
	// remove both when the shaper cuts text with RunSegmenter.
	emojiZWJVerticalOrientation bool
}

// NewOrientationIterator returns an iterator over the runs of text.
func NewOrientationIterator(text string) *OrientationIterator {
	return newOrientationIterator(text, true)
}

func newOrientationIterator(text string, emojiZWJVerticalOrientation bool) *OrientationIterator {
	return &OrientationIterator{text: text, emojiZWJVerticalOrientation: emojiZWJVerticalOrientation}
}

// Consume returns the end of the next run, a byte offset, and its
// orientation; ok is false at the end of the text. A character that extends
// a grapheme cluster stays in the run of the one before it.
func (it *OrientationIterator) Consume() (limit int, orientation RenderOrientation, ok bool) {
	var clusterBase rune
	afterZWJ := false
	for i, r := range it.text[it.offset:] {
		if !ok || !it.extendsGraphemeCluster(r, clusterBase, afterZWJ) {
			clusterBase = r
			next := OrientationRotateSideways
			if IsUprightInMixedVertical(r) {
				next = OrientationKeep
			}
			if ok && next != orientation {
				it.offset += i
				return it.offset, orientation, true
			}
			orientation, ok = next, true
		}
		afterZWJ = r == zeroWidthJoiner
	}
	it.offset = len(it.text)
	return it.offset, orientation, ok
}

// extendsGraphemeCluster reports whether r stays in the grapheme cluster
// that clusterBase started, by the rules GB9 and GB11 of UAX #29. Mirrors
// ExtendsGraphemeCluster (platform/fonts/orientation_iterator.cc:20-34 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *OrientationIterator) extendsGraphemeCluster(r, clusterBase rune, afterZWJ bool) bool {
	if !it.emojiZWJVerticalOrientation {
		return isGraphemeExtendedForLayout(r)
	}
	return isGraphemeExtended(r) || r == zeroWidthJoiner ||
		afterZWJ && isExtendedPictographic(r) && isExtendedPictographic(clusterBase)
}

// OrientationRun is a run of text of one RenderOrientation, a byte range.
type OrientationRun struct {
	Start, End  int
	Orientation RenderOrientation
}

// OrientationRuns returns the runs of text, without Blink's
// EmojiZWJVerticalOrientation and by Go's Unicode version: layout measures text by these runs, and the
// shaper must cut it at the same places first.
func OrientationRuns(text string) []OrientationRun {
	var runs []OrientationRun
	start := 0
	for it := newOrientationIterator(text, false); ; {
		limit, orientation, ok := it.Consume()
		if !ok {
			return runs
		}
		runs = append(runs, OrientationRun{Start: start, End: limit, Orientation: orientation})
		start = limit
	}
}

// IsUprightInMixedVertical reports whether r is upright under
// text-orientation: mixed: its Vertical_Orientation is not R. Mirrors
// Character::IsUprightInMixedVertical (platform/text/character.cc:93-99 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func IsUprightInMixedVertical(r rune) bool {
	return unicode.Is(uprightInMixedVertical, r)
}

// isGraphemeExtended mirrors IsGraphemeExtended
// (platform/text/character.h:211-214 @
// feb46ee808abee961e9321277b70b55697d3f8ad; 193-196 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isGraphemeExtended(r rune) bool {
	return unicode.Is(graphemeExtend, r)
}

// isGraphemeExtendedForLayout reports the property Grapheme_Extend in the
// Unicode version of Go, older than that of the tables here. UAX #44 derives
// it from these three. Temporary: see emojiZWJVerticalOrientation.
func isGraphemeExtendedForLayout(r rune) bool {
	const first = 0x300 // no character before it has the property
	return r >= first && unicode.In(r, unicode.Mn, unicode.Me, unicode.Other_Grapheme_Extend)
}
