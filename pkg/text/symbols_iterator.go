package text

import "unicode/utf8"

// FontFallbackPriority says which fonts to try first for a run of text: those
// of the text, or an emoji font. Mirrors FontFallbackPriority
// (platform/fonts/font_fallback_priority.h:14 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type FontFallbackPriority uint8

const (
	// FontFallbackPriorityText: text that is no symbol.
	FontFallbackPriorityText FontFallbackPriority = iota
	// FontFallbackPriorityEmojiText: emoji in text presentation.
	FontFallbackPriorityEmojiText
	// FontFallbackPriorityEmojiTextWithVs: the same, asked for by U+FE0E.
	FontFallbackPriorityEmojiTextWithVs
	// FontFallbackPriorityEmojiEmoji: emoji in emoji presentation.
	FontFallbackPriorityEmojiEmoji
	// FontFallbackPriorityEmojiEmojiWithVs: the same, asked for by U+FE0F.
	FontFallbackPriorityEmojiEmojiWithVs
	FontFallbackPriorityInvalid
)

// isNonTextFallbackPriority reports the priority of a run of emoji. Mirrors
// IsNonTextFallbackPriority (platform/fonts/font_fallback_priority.h:33-38 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isNonTextFallbackPriority(p FontFallbackPriority) bool {
	return p == FontFallbackPriorityEmojiText || p == FontFallbackPriorityEmojiTextWithVs || isEmojiPresentationEmoji(p)
}

// hasVsFallbackPriority reports the priority of a run whose emoji have a
// selector of their presentation. Mirrors HasVSFallbackPriority
// (platform/fonts/font_fallback_priority.h:40-43 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; HasVsFallbackPriority @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func hasVsFallbackPriority(p FontFallbackPriority) bool {
	return p == FontFallbackPriorityEmojiTextWithVs || p == FontFallbackPriorityEmojiEmojiWithVs
}

// isEmojiPresentationEmoji reports the priority of a run of emoji in emoji
// presentation. Mirrors IsEmojiPresentationEmoji
// (platform/fonts/font_fallback_priority.h:45-48 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isEmojiPresentationEmoji(p FontFallbackPriority) bool {
	return p == FontFallbackPriorityEmojiEmoji || p == FontFallbackPriorityEmojiEmojiWithVs
}

// SymbolsIterator cuts text into runs of one FontFallbackPriority. It never
// returns FontFallbackPriorityEmojiText, which is Text here. Mirrors
// SymbolsIterator (platform/fonts/symbols_iterator.h:40 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), with byte offsets into UTF-8.
type SymbolsIterator struct {
	text string
	// cursor is the end of the tokens looked at.
	cursor int
	// bufferCursor is the cursor of buffer_iterator_: the start of the last
	// token scanned or, after characters Consume did not scan, the end of the
	// last of them. It is behind cursor so that such a character can still be
	// scanned with a variation selector after it.
	bufferCursor int

	nextTokenEnd   int
	nextTokenEmoji bool
	nextTokenHasVs bool
}

// NewSymbolsIterator returns an iterator over the runs of text. Mirrors
// SymbolsIterator::SymbolsIterator (platform/fonts/symbols_iterator.cc:23-32 @
// feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func NewSymbolsIterator(text string) *SymbolsIterator {
	it := &SymbolsIterator{text: text}
	if text != "" {
		it.scanToken()
	}
	return it
}

// Consume returns the end of the next run, a byte offset, and its priority;
// ok is false at the end of the text. Mirrors SymbolsIterator::Consume
// (platform/fonts/symbols_iterator.cc:34-79 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *SymbolsIterator) Consume() (limit int, priority FontFallbackPriority, ok bool) {
	if it.cursor >= len(it.text) {
		return 0, FontFallbackPriorityInvalid, false
	}

	var isEmoji, hasVs bool
	for {
		it.cursor = it.nextTokenEnd
		isEmoji, hasVs = it.nextTokenEmoji, it.nextTokenHasVs
		if it.cursor >= len(it.text) {
			break
		}
		_, width := utf8.DecodeRuneInString(it.text[it.bufferCursor:])
		if !isEmoji && !maybeEmojiPresentation(it.characterAt(it.bufferCursor+width)) {
			// The next character is text: no need to scan it.
			it.bufferCursor += width
			it.nextTokenEnd = it.bufferCursor
			it.nextTokenHasVs = false
		} else {
			it.bufferCursor = it.cursor
			it.scanToken()
		}
		if isEmoji != it.nextTokenEmoji || hasVs != it.nextTokenHasVs {
			break
		}
	}

	switch {
	case isEmoji && hasVs:
		priority = FontFallbackPriorityEmojiEmojiWithVs
	case isEmoji:
		priority = FontFallbackPriorityEmojiEmoji
	case hasVs:
		priority = FontFallbackPriorityEmojiTextWithVs
	default:
		priority = FontFallbackPriorityText
	}
	return it.cursor, priority, true
}

// characterAt returns the character at pos, or U+FFFD at the end of the text.
// Mirrors Utf16RagelIterator::PeekCodepoint
// (platform/fonts/utf16_ragel_iterator.h:145 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func (it *SymbolsIterator) characterAt(pos int) rune {
	ch, _ := utf8.DecodeRuneInString(it.text[pos:])
	return ch
}

func (it *SymbolsIterator) scanToken() {
	var width int
	width, it.nextTokenEmoji, it.nextTokenHasVs = scanEmojiPresentation(it.text[it.cursor:])
	it.nextTokenEnd = it.cursor + width
}
