package text

import (
	"slices"
	"strings"
)

// Blink sources named in this file are @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// The scripts a content language is written in, as the font settings tell
// them apart: Blink's UScriptCode. A script is its ISO 15924 code in lower
// case; Japanese is one script, USCRIPT_KATAKANA_OR_HIRAGANA, and a
// language without a script is USCRIPT_COMMON. They are the scripts of a
// language, not of a character: those are Unicode script names (scriptOf).
const (
	kLocaleScriptCommon      = "zyyy"
	ScriptKatakanaOrHiragana = "hrkt"
	ScriptHangul             = "hang"
	ScriptSimplifiedHan      = "hans"
	ScriptTraditionalHan     = "hant"
)

// scriptNameToCode maps a script subtag, in lower case, to its script; "" is
// Blink's USCRIPT_INVALID_CODE (ScriptNameToCode,
// third_party/blink/renderer/platform/text/locale_to_script_mapping.cc:43).
func scriptNameToCode(scriptName string) string {
	switch scriptName {
	case "hira", "kana", "hrkt", "jpan":
		return ScriptKatakanaOrHiragana
	case "hang", "kore":
		return ScriptHangul
	case "zyyy":
		return kLocaleScriptCommon
	}
	if slices.Contains(otherScriptNames, scriptName) {
		return scriptName
	}
	return ""
}

// otherScriptNames are the other script subtags of kScriptNameCodeList (:49),
// but for zzzz, USCRIPT_UNKNOWN, which LocaleToScriptCodeForFontSelection
// takes like no script.
var otherScriptNames = strings.Fields("qaai arab armn beng bopo cher copt cyrl dsrt deva ethi geor goth grek gujr guru hani " +
	"hebr knda khmr laoo latn mlym mong mymr ogam ital orya runr sinh syrc taml telu thaa " +
	"thai tibt cans yiii tglg hano buhd tagb brai cprt limb linb osma shaw tale ugar bugi " +
	"glag khar sylo talu tfng xpeo bali batk blis brah cham cirt cyrs egyd egyh egyp geok " +
	"hans hant hmng hung inds java kali latf latg lepc lina mand maya mero nkoo orkh perm " +
	"phag phnx plrd roro sara syre syrj syrn teng vaii visp xsux zxxx")

// localeScriptList is kLocaleScriptList (:167): the script of each language
// tag, in lower case.
var localeScriptList = func() map[string]string {
	scripts := map[string]string{}
	for script, tags := range localesByScript {
		for _, tag := range strings.Fields(tags) {
			scripts[tag] = script
		}
	}
	return scripts
}()

// localesByScript lists the tags of localeScriptList by their script.
var localesByScript = map[string]string{
	"latn": "aa af ak ast ay az bi bs ca ceb ch chk cs cy da de ee efi en es et eu fi fil fj fo fr " +
		"fur fy ga gaa gd gil gl gn gsw ha haw hil ho hr ht hu id ig ilo is it jv kaj kam kha kl " +
		"kos kpe la lb ln lt lv mg mh mi ms mt na nb niu nl nn nr nso ny oc om pag pap pau pl pon " +
		"pt qu rm rn ro rw sat se sg sid sk sl sm so sq ss st su sv sw tet tk tkl tl tn to tpi tr " +
		"trv ts tvl tw ty und ve vi war wo xh yap yo za zu",
	"cyrl": "ab ady av ba be bg ce inh kbd kk krc kum ky lez mdf mk mn myv os ru sah sr tg tt tyv udm " +
		"uk uz",
	"arab": "aeb ar arq ary arz azb bal bej bqi brh cja cjm ckb dcc doi dyo fa gba gbz gjk gju glk " +
		"haz hnd hno khw ks ku kvx kxp lah lki lrc luz mfa mvy mzn prd prs ps rmt sd sdh shi skr " +
		"sus swb syr ttt ug ur zdj",
	"ethi":                   "am ti tig wal",
	"beng":                   "as bn",
	"tibt":                   "bo dz",
	"thaa":                   "dv",
	"grek":                   "el",
	"gujr":                   "gu",
	"hebr":                   "he",
	"deva":                   "hi kok mai mr ne sa",
	"armn":                   "hy",
	"yiii":                   "ii",
	"cans":                   "iu",
	ScriptKatakanaOrHiragana: "ja",
	"geor":                   "ka",
	"khmr":                   "km",
	"knda":                   "kn",
	ScriptHangul:             "ko",
	"laoo":                   "lo",
	"mlym":                   "ml",
	"mymr":                   "my",
	"orya":                   "or",
	"guru":                   "pa",
	"sinh":                   "si",
	"taml":                   "ta",
	"telu":                   "te",
	"thai":                   "th",
	ScriptSimplifiedHan: "zh cdo cjy cmn cpx czh czo gan hsn mnp wuu zh-cdo zh-cjy zh-cmn zh-cpx zh-czh zh-czo zh-gan " +
		"zh-hsn zh-mnp zh-wuu",
	ScriptTraditionalHan: "hak lzh nan yue zh-hak zh-lzh zh-nan zh-yue zh-hk zh-mo zh-tw",
}

// LocaleToScriptCodeForFontSelection returns the script the fonts of text in
// the language locale are chosen by (LocaleToScriptCodeForFontSelection,
// third_party/blink/renderer/platform/text/locale_to_script_mapping.cc:164,
// the walk :444-467): that of the longest known prefix of the tag, or of a
// script subtag met on the way; without either, USCRIPT_COMMON.
func LocaleToScriptCodeForFontSelection(locale string) string {
	tag := strings.ToLower(strings.ReplaceAll(locale, "_", "-"))
	for tag != "" {
		if script, ok := localeScriptList[tag]; ok {
			return script
		}
		pos := strings.LastIndexByte(tag, '-')
		if pos < 0 {
			break
		}
		if subtag := tag[pos+1:]; len(subtag) == 4 {
			if script := scriptNameToCode(subtag); script != "" {
				return script
			}
		}
		tag = tag[:pos]
	}
	return kLocaleScriptCommon
}

// GetScriptForHan returns the script the Han characters of text in the
// language locale are written in: ScriptKatakanaOrHiragana, ScriptHangul,
// ScriptTraditionalHan or ScriptSimplifiedHan. It is the script of the
// language, or what a script or region subtag says of a language without Han
// characters, as en-JP; without either, ScriptSimplifiedHan
// (LayoutLocale::GetScriptForHan and ComputeScriptForHan,
// third_party/blink/renderer/platform/text/layout_locale.cc:207-226 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func GetScriptForHan(locale string) string {
	if script := LocaleToScriptCodeForFontSelection(locale); isUnambiguousHanScript(script) {
		return script
	}
	if script := scriptCodeForHanFromSubtags(locale); script != kLocaleScriptCommon {
		return script
	}
	return ScriptSimplifiedHan
}

// isUnambiguousHanScript reports whether Han characters are written in script,
// in one form (IsUnambiguousHanScript, third_party/blink/renderer/platform/
// text/locale_to_script_mapping.h:48 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isUnambiguousHanScript(script string) bool {
	switch script {
	case ScriptKatakanaOrHiragana, ScriptSimplifiedHan, ScriptTraditionalHan, ScriptHangul:
		return true
	}
	return false
}

// regionScriptList has the regions that tell the script of Han characters
// (kRegionScriptList, third_party/blink/renderer/platform/text/
// locale_to_script_mapping.cc:471 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var regionScriptList = map[string]string{
	"hk": ScriptTraditionalHan,
	"jp": ScriptKatakanaOrHiragana,
	"kr": ScriptHangul,
	"mo": ScriptTraditionalHan,
	"tw": ScriptTraditionalHan,
}

// scriptCodeForHanFromSubtags returns the script the first script or region
// subtag of locale that tells it gives Han characters, or USCRIPT_COMMON
// (ScriptCodeForHanFromSubtags, third_party/blink/renderer/platform/text/
// locale_to_script_mapping.cc:484 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func scriptCodeForHanFromSubtags(locale string) string {
	_, subtags, _ := strings.Cut(strings.ToLower(locale), "-")
	for subtag := range strings.SplitSeq(subtags, "-") {
		switch len(subtag) {
		case 2:
			if script, ok := regionScriptList[subtag]; ok {
				return script
			}
		case 4:
			if script := scriptNameToCode(subtag); isUnambiguousHanScript(script) {
				return script
			}
		}
	}
	return kLocaleScriptCommon
}
