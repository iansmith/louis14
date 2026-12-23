package text

import "github.com/go-text/typesetting/language"

const (
	maxUnicodeScriptExtensions = 23
	maxScriptCount             = maxUnicodeScriptExtensions + 1
	maxBrackets                = 32
)

type pairedBracketType uint8

const (
	bracketTypeNone pairedBracketType = iota
	bracketTypeOpen
	bracketTypeClose
)

type unicodeBitSet struct{}

func (*unicodeBitSet) has(rune) bool { return false }

type runExtensionLookups struct {
	canRemainInScript, inheritedNotCommonChars *unicodeBitSet
}

type scriptData interface {
	getScripts(ch rune, dst []language.Script) []language.Script
	getPairedBracket(ch rune) rune
	getPairedBracketType(ch rune) pairedBracketType
	getSafeToExtendExistingRun(script language.Script) runExtensionLookups
}

type icuScriptData struct{}

func (*icuScriptData) getScripts(rune, []language.Script) []language.Script { return nil }
func (*icuScriptData) getPairedBracket(rune) rune                           { return 0 }
func (*icuScriptData) getPairedBracketType(rune) pairedBracketType          { return bracketTypeNone }
func (*icuScriptData) getSafeToExtendExistingRun(language.Script) runExtensionLookups {
	return runExtensionLookups{}
}

func scriptExtensions(rune) []language.Script { return nil }

// ScriptRunIterator is not written yet: it finds no run.
type ScriptRunIterator struct{}

func NewScriptRunIterator(text string) *ScriptRunIterator                  { return nil }
func newScriptRunIterator(text string, data scriptData) *ScriptRunIterator { return nil }

func (*ScriptRunIterator) Consume() (limit int, script language.Script, ok bool) {
	return 0, 0, false
}
