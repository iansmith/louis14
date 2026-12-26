package text

// Hyphenation is where the words of a locale may be hyphenated.
type Hyphenation struct{}

// GetHyphenation returns the Hyphenation of locale, or nil.
func GetHyphenation(locale string) *Hyphenation { return nil }

func (h *Hyphenation) SetLimits(minPrefixLength, minSuffixLength, minWordLength int) {}

func (h *Hyphenation) MinPrefixLength() int { return 0 }
func (h *Hyphenation) MinSuffixLength() int { return 0 }
func (h *Hyphenation) MinWordLength() int   { return 0 }

func (h *Hyphenation) HyphenLocations(word string) []int                   { return nil }
func (h *Hyphenation) LastHyphenLocation(word string, beforeIndex int) int { return 0 }
func (h *Hyphenation) FirstHyphenLocation(word string, afterIndex int) int { return 0 }
