package text

import (
	"strings"

	"louis14/pkg/css"
)

// Blink sources named in this file are under
// third_party/blink/renderer/platform/fonts/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// genericFontFamilies are the font settings of one script: the families
// Chrome has for a generic family, in the order they are looked for.
type genericFontFamilies struct {
	standard, serif, sansSerif []string
}

// localeFontFamilySettings is GenericFontFamilySettings by the script of the
// content language: Chrome's Linux defaults for the CJK scripts
// (chrome/app/resources/locale_settings_linux.grd:195-257, registered in
// chrome/browser/ui/prefs/prefs_tab_helper.cc:157-162, at the same SHA). A
// script without a row has the row of USCRIPT_COMMON
// (generic_font_family_settings.cc:81-104). genericFontFamilySettings is the
// other table, of the fallback fonts by the script of a character.
//
// The Noto Serif CJK faces are not bundled, so serif is Times New Roman, as
// in Chrome without them. The fixed font, Noto Sans Mono CJK, is not bundled
// either, and has no second choice in Chrome: monospace keeps the font of
// USCRIPT_COMMON.
var localeFontFamilySettings = map[string]genericFontFamilies{
	kLocaleScriptCommon: {
		standard:  []string{css.StandardFontFamily},
		serif:     []string{css.StandardFontFamily},
		sansSerif: []string{"Arial"},
	},
	ScriptKatakanaOrHiragana: cjkGenericFontFamilies("JP"),
	ScriptHangul:             cjkGenericFontFamilies("KR"),
	ScriptSimplifiedHan:      cjkGenericFontFamilies("SC"),
	ScriptTraditionalHan:     cjkGenericFontFamilies("TC"),
}

func cjkGenericFontFamilies(region string) genericFontFamilies {
	return genericFontFamilies{
		standard:  []string{"Noto Sans " + region, "Noto Sans CJK " + region, css.StandardFontFamily},
		serif:     []string{"Noto Serif " + region, "Noto Serif CJK " + region, css.StandardFontFamily},
		sansSerif: []string{"Noto Sans " + region, "Noto Sans CJK " + region, "Arial"},
	}
}

// familyNameFromSettings returns the family that family stands for: for the
// standard font (css.InitialFontFamily), serif and sans-serif the first available one of the content
// language's script (FontSelector::FamilyNameFromSettings,
// font_selector.cc:20-86; FontCache::FirstAvailableOrFirst,
// font_cache.cc:220-227), else family itself.
func (fc FontConfig) familyNameFromSettings(family string) string {
	settings, ok := localeFontFamilySettings[LocaleToScriptCodeForFontSelection(fc.locale)]
	if !ok {
		settings = localeFontFamilySettings[kLocaleScriptCommon]
	}
	var families []string
	switch strings.ToLower(family) {
	case css.InitialFontFamily:
		families = settings.standard
	case "serif":
		families = settings.serif
	case "sans-serif":
		families = settings.sansSerif
	default:
		return family
	}
	for _, name := range families {
		if fc.resolveBuiltinFamily(name, false, false) != "" {
			return name
		}
	}
	return families[0]
}
