package text

type hyphenator struct{}

func loadHyphenator(data []byte) *hyphenator { return nil }

func (h *hyphenator) hyphenate(word []uint16) []uint8 { return nil }

func hyphenationDictionaries() map[string]func() *hyphenator { return nil }

func mapHyphenationLocale(locale string) string { return "" }

func wordToHyphenate(text string) (word string, leading int) { return "", 0 }
