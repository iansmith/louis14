package bindings

type DOMTokenList interface {
	LengthAttr() uint32
	Index(I uint32) *string
	Contains(Token string) bool
	Add(Tokens ...string)
	Remove(Tokens ...string)
	Toggle(Token string, Force *bool) bool
	Replace(Token string, NewToken string) bool
	Supports(Token string) bool
	ValueAttr() string
	String() string
	SetValueAttr(V string)
}
