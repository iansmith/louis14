package bindings

import (
	"iter"
)

type DOMTokenList interface {
	LengthAttr() uint32
	Index(I uint32) *string
	Contains(Token string) bool
	Add(Tokens ...string)
	Remove(Tokens ...string)
	Toggle(Token string, Force any) bool
	Replace(Token string, NewToken string) bool
	Supports(Token string) bool
	ValueAttr() string
	String() string
	SetValueAttr(V string)
	Values() iter.Seq[string]
	Keys() iter.Seq[uint32]
	Entries() iter.Seq2[uint32, string]
	ForEach(Fn func(string, uint32))
}
