package wtf

type dotType int

const (
	dotNone dotType = iota
	dotSoftDotted
	dotAbove
	dotOtherAccent
)

func simpleLower(c rune) rune     { return c }
func simpleUpper(c rune) rune     { return c }
func simpleTitle(c rune) rune     { return c }
func isCased(c rune) bool         { return false }
func isCaseIgnorable(c rune) bool { return false }
func isSoftDotted(c rune) bool    { return false }
func dotTypeOf(c rune) dotType    { return dotNone }
func isAlpha(c rune) bool         { return false }
func isLNS(c rune) bool           { return false }
