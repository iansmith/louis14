package layout

import (
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// TextEmphasisLineLogicalOver reports whether the emphasis marks of text in
// style, produced by node, go on the line-over side:
// ComputedStyle::GetTextEmphasisLineLogicalSide (third_party/blink/renderer/
// core/style/computed_style.cc:2089-2121 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It is
// css.Style.GetTextEmphasisLineLogicalOver, plus the one case that needs the
// content language, which louis14 reads from the DOM where Blink reads the
// style's font locale: `text-emphasis-position: auto`, the initial value,
// puts the marks under horizontal text in a Chinese language (:2093-2099).
func TextEmphasisLineLogicalOver(style *css.Style, node *html.Node, isHorizontal, isSidewaysLR bool) bool {
	if isHorizontal && node != nil && style.GetTextEmphasisPosition() == "auto" && isMacrolanguageChinese(node.InheritedLanguage()) {
		return false
	}
	return style.GetTextEmphasisLineLogicalOver(isHorizontal, isSidewaysLR)
}

// macrolanguageChineseLanguageTags is the IANA language subtags whose
// macrolanguage is zh, and zh itself (CreateMacrolanguageChineseLanguageTags,
// third_party/blink/renderer/platform/text/layout_locale.cc:33-40 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var macrolanguageChineseLanguageTags = map[string]bool{
	"cdo": true, "cjy": true, "cmn": true, "cnp": true, "cpx": true, "csp": true, "czh": true,
	"czo": true, "gan": true, "hak": true, "hnm": true, "hsn": true, "luh": true, "lzh": true,
	"mnp": true, "nan": true, "sjc": true, "wuu": true, "yue": true, "zh": true,
}

// isMacrolanguageChinese reports whether the primary language subtag of
// locale is a Chinese language, compared without regard to ASCII case
// (ComputeIsMacrolanguageChinese, layout_locale.cc:48-53 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isMacrolanguageChinese(locale string) bool {
	if i := strings.IndexByte(locale, '-'); i >= 0 {
		locale = locale[:i]
	}
	return macrolanguageChineseLanguageTags[strings.ToLower(locale)]
}
