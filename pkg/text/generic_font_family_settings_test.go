package text

import (
	"path/filepath"
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// The standard font and the generic families of text are those of the script
// of its content language (FontSelector::FamilyNameFromSettings,
// third_party/blink/renderer/platform/fonts/font_selector.cc:72-82 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, with the defaults of
// chrome/app/resources/locale_settings_linux.grd:195-257): Noto Sans CJK for
// Japanese, Korean and Chinese, but for serif, whose CJK faces are not
// bundled. The x-height tells the fonts apart.
func TestStandardFontByContentLanguage(t *testing.T) {
	fc := DefaultFontConfig()
	const (
		serif = "LiberationSerif-Regular.ttf"
		sans  = "LiberationSans-Regular.ttf"
		// Stands for every CJK face here: they have one x-height, so
		// which region's it is, TestGenericFamilyCJKFaceByContentLanguage
		// checks.
		cjk = "NotoSansCJKsc-Regular.otf"
	)
	mono := fc.FontPathForFamily("monospace", weightRequest(false), true, false)
	for _, tc := range []struct {
		name, html, font string
	}{
		{"no language", `<p id=t>x`, serif},
		{"English", `<p id=t lang=en>x`, serif},
		{"Japanese", `<p id=t lang=ja>x`, cjk},
		{"Korean, from the root", `<html lang=ko><p id=t>x`, cjk},
		{"Simplified Chinese", `<p id=t lang=zh-CN>x`, cjk},
		{"Traditional Chinese by region", `<p id=t lang=zh-TW>x`, cjk},
		{"Traditional Chinese by script", `<p id=t lang=en-Hant>x`, cjk},
		{"Japanese in Latin letters", `<p id=t lang=ja-Latn>x`, serif},
		{"an inner language wins", `<div lang=ja><p id=t lang=en>x</div>`, serif},
		{"the empty language is no language", `<div lang=ja><p id=t lang="">x</div>`, serif},
		{"xml:lang wins", `<p id=t lang=en xml:lang=ja>x`, cjk},
		{"sans-serif", `<p id=t lang=ja style="font-family: sans-serif">x`, cjk},
		{"sans-serif in English", `<p id=t style="font-family: sans-serif">x`, sans},
		{"serif", `<p id=t lang=ja style="font-family: serif">x`, serif},
		{"monospace", `<p id=t lang=ja style="font-family: monospace">x`, ""},
		{"a family named by the page", `<p id=t lang=ja style="font-family: Arial">x`, sans},
		{"no family of the page exists", `<p id=t lang=ja style="font-family: NoSuchFont">x`, cjk},
		{"initial", `<div style="font-family: Arial"><p id=t lang=ja style="font-family: initial">x</div>`, cjk},
		{"-webkit-standard is a family of the page", `<p id=t lang=ja style="font-family: -webkit-standard, Arial">x`, sans},
		{"-webkit-locale", `<p id=t lang=en style='-webkit-locale: "ja"'>x`, cjk},
	} {
		doc, err := html.Parse(tc.html)
		if err != nil {
			t.Fatal(err)
		}
		styles := css.ApplyStylesToDocumentWithFontSelector(doc, 800, 600, NewCSSFontSelector(fc))
		path := mono
		if tc.font != "" {
			path = bundled(tc.font)
		}
		style := styles[doc.Root.ElementByID("t")]
		if want := FontXHeightFromFont(style.GetFontSize(), path); style.XHeight != want {
			t.Errorf("%s: %s: x-height %v, want %v (%s)", tc.name, tc.html, style.XHeight, want, filepath.Base(path))
		}
	}
}
