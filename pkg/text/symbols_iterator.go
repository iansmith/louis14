package text

type FontFallbackPriority uint8

const (
	FontFallbackPriorityText FontFallbackPriority = iota
	FontFallbackPriorityEmojiText
	FontFallbackPriorityEmojiTextWithVs
	FontFallbackPriorityEmojiEmoji
	FontFallbackPriorityEmojiEmojiWithVs
)

// SymbolsIterator is not written yet: it finds no run.
type SymbolsIterator struct{}

func NewSymbolsIterator(text string) *SymbolsIterator { return nil }

func (*SymbolsIterator) Consume() (limit int, priority FontFallbackPriority, ok bool) {
	return 0, 0, false
}
