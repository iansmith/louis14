package css

import (
	"testing"

	"louis14/pkg/html"
)

// -webkit-locale is inherited and set by the language attributes, below any
// author declaration (Element::MapLanguageAttributeToLocale,
// third_party/blink/renderer/core/dom/element.cc:12549;
// HTMLElement::CollectStyleForPresentationAttribute,
// core/html/html_element.cc:446-451, both @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestLocale(t *testing.T) {
	for _, tc := range []struct{ name, html, want string }{
		{"inherited from the root", `<html lang=ja><div><span id=t>x</span></div>`, "ja"},
		{"the nearer language wins", `<html lang=ja><div lang=en><span id=t>x</span></div>`, "en"},
		{"none", `<div><span id=t>x</span></div>`, ""},
		{"the empty language ends inheritance", `<html lang=ja><div lang=""><span id=t>x</span></div>`, ""},
		{"xml:lang before lang", `<span id=t lang=en xml:lang=ja>x</span>`, "ja"},
		{"a tag with a quote", `<span id=t lang='j"a'>x</span>`, `j"a`},
		{"an SVG element", `<svg><text id=t lang=ko>x</text></svg>`, "ko"},
		{"MathML maps no language", `<math id=t lang=ko></math>`, ""},
		{"author style wins", `<style>span { -webkit-locale: "ko" }</style><span id=t lang=ja>x</span>`, "ko"},
		{"an ident is no language", `<span id=t lang=ja style="-webkit-locale: ko">x</span>`, "ja"},
		{"two strings are no language", `<span id=t lang=ja style='-webkit-locale: "ko" "en"'>x</span>`, "ja"},
		{"auto", `<span id=t lang=ja style="-webkit-locale: AUTO">x</span>`, ""},
		{"known to @supports", `<style>@supports (-webkit-locale: "ko") { span { -webkit-locale: "ko" } }</style><span id=t lang=ja>x</span>`, "ko"},
		{"initial", `<html lang=ja><span id=t style="-webkit-locale: initial">x</span>`, ""},
	} {
		doc, err := html.Parse(tc.html)
		if err != nil {
			t.Fatal(err)
		}
		style := ApplyStylesToDocument(doc, 800, 600)[doc.Root.ElementByID("t")]
		if got := style.Locale(); got != tc.want {
			t.Errorf("%s: Locale() = %q, want %q", tc.name, got, tc.want)
		}
	}
}
