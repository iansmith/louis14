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

// LocaleTestDataFixture.Script
// (third_party/blink/renderer/platform/text/layout_locale_test.cc:146 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the script of Han characters.
func TestGetScriptForHan(t *testing.T) {
	for locale, want := range map[string]string{
		"zh-Hans": ScriptSimplifiedHan, "zh-Hant": ScriptTraditionalHan, "zh-hans": ScriptSimplifiedHan,
		"zh-hant": ScriptTraditionalHan,
		// The script goes before the other subtags.
		"en-Hans": ScriptSimplifiedHan, "en-Hant": ScriptTraditionalHan, "en-Hans-TW": ScriptSimplifiedHan,
		"en-Hant-CN": ScriptTraditionalHan, "en-TW-Hans": ScriptSimplifiedHan, "en-CN-Hant": ScriptTraditionalHan,
		"wuu-Hant": ScriptTraditionalHan, "yue-Hans": ScriptSimplifiedHan,
		// The language goes before the region.
		"ja": ScriptKatakanaOrHiragana, "ja-US": ScriptKatakanaOrHiragana, "ko": ScriptHangul, "ko-US": ScriptHangul,
		"wuu-TW": ScriptSimplifiedHan, "yue-CN": ScriptTraditionalHan,
		// The region of a language that has no Han characters.
		"en-HK": ScriptTraditionalHan, "en-MO": ScriptTraditionalHan, "en-TW": ScriptTraditionalHan,
		"en-JP": ScriptKatakanaOrHiragana, "en-KR": ScriptHangul, "en-US-JP": ScriptKatakanaOrHiragana,
		// A script subtag that Han characters are not written in is passed over.
		"en-Latn-JP": ScriptKatakanaOrHiragana,
		// Nothing says which: Simplified Chinese.
		"": ScriptSimplifiedHan, "en": ScriptSimplifiedHan, "en-CN": ScriptSimplifiedHan, "en-SG": ScriptSimplifiedHan,
		"ar": ScriptSimplifiedHan,
	} {
		if got := GetScriptForHan(locale); got != want {
			t.Errorf("GetScriptForHan(%q) = %q, want %q", locale, got, want)
		}
	}
}
