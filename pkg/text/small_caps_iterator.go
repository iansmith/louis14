package text

import "unicode"

// SmallCapsBehavior says how the characters of a run are drawn in synthesized
// small capitals. Mirrors SmallCapsIterator::SmallCapsBehavior
// (platform/fonts/small_caps_iterator.h:20 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type SmallCapsBehavior uint8

const (
	// SmallCapsSameCase: as they are.
	SmallCapsSameCase SmallCapsBehavior = iota
	// SmallCapsUppercaseNeeded: in uppercase, at the smaller size.
	SmallCapsUppercaseNeeded
	SmallCapsInvalid
)

// SmallCapsIterator cuts text into runs of one SmallCapsBehavior. Mirrors
// SmallCapsIterator (platform/fonts/small_caps_iterator.h:16 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with byte offsets into UTF-8.
type SmallCapsIterator struct {
	text   string
	offset int
}

// NewSmallCapsIterator returns an iterator over the runs of text.
func NewSmallCapsIterator(text string) *SmallCapsIterator {
	return &SmallCapsIterator{text: text}
}

// Consume returns the end of the next run, a byte offset, and its behavior;
// ok is false at the end of the text. A combining mark stays in the run of the
// character before it; one at the start of the text has the behavior
// SmallCapsInvalid until a base character follows. Mirrors
// SmallCapsIterator::Consume (platform/fonts/small_caps_iterator.cc:18-51 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (it *SmallCapsIterator) Consume() (limit int, behavior SmallCapsBehavior, ok bool) {
	if it.offset == len(it.text) {
		return 0, SmallCapsInvalid, false
	}

	behavior = SmallCapsInvalid
	for i, ch := range it.text[it.offset:] {
		if unicode.Is(nonzeroCombiningClass, ch) {
			continue
		}
		next := SmallCapsSameCase
		if unicode.Is(changesWhenUppercased, ch) {
			next = SmallCapsUppercaseNeeded
		}
		if behavior != SmallCapsInvalid && next != behavior {
			it.offset += i
			return it.offset, behavior, true
		}
		behavior = next
	}
	it.offset = len(it.text)
	return it.offset, behavior, true
}
