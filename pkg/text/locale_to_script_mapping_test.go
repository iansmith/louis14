package text

import "testing"

// Blink's LocaleToScriptMappingTest.localeToScriptCodeForFontSelectionTest
// (third_party/blink/renderer/platform/text/locale_to_script_mapping_test.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the cases of the scripts that
// have font settings here and the ones that shorten the tag.
func TestLocaleToScriptCodeForFontSelection(t *testing.T) {
	for locale, want := range map[string]string{
		"":              kLocaleScriptCommon,
		"unknown":       kLocaleScriptCommon,
		"en-US":         "latn",
		"ja":            ScriptKatakanaOrHiragana,
		"JA-jp":         ScriptKatakanaOrHiragana,
		"ja-Latn":       "latn",
		"ja-Zzzz":       ScriptKatakanaOrHiragana,
		"ko_KR":         ScriptHangul,
		"kok":           "deva",
		"zh":            ScriptSimplifiedHan,
		"zh-CN":         ScriptSimplifiedHan,
		"zh-hant-CN":    ScriptTraditionalHan,
		"zh-TW":         ScriptTraditionalHan,
		"zh-Hans-TW":    ScriptSimplifiedHan,
		"zh-min-nan":    ScriptSimplifiedHan,
		"zh-hak":        ScriptTraditionalHan,
		"yue":           ScriptTraditionalHan,
		"en-Jpan-x-foo": ScriptKatakanaOrHiragana,
	} {
		if got := LocaleToScriptCodeForFontSelection(locale); got != want {
			t.Errorf("LocaleToScriptCodeForFontSelection(%q) = %q, want %q", locale, got, want)
		}
	}
}
