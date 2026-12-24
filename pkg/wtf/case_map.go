package wtf

// CaseMapLocale is not implemented yet.
type CaseMapLocale struct{ id string }

func NewCaseMapLocale(locale string) CaseMapLocale { return CaseMapLocale{} }

// CaseMap is not implemented yet.
type CaseMap struct{ locale CaseMapLocale }

func NewCaseMap(locale CaseMapLocale) CaseMap { return CaseMap{} }

func (m CaseMap) ToLower(source string, offsetMap *TextOffsetMap) string { return source }
func (m CaseMap) ToUpper(source string, offsetMap *TextOffsetMap) string { return source }
func (m CaseMap) ToTitle(source string, offsetMap *TextOffsetMap, previousCharacter rune) string {
	return source
}
