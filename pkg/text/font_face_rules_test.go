package text

import (
	"fmt"
	"louis14/pkg/text/fontselection"
	"strings"
	"testing"

	"louis14/pkg/css"
	stdnet "louis14/std/net"
)

// TestFontRegistry_AddUserFontFaceRules_SrcFallback pins that a face whose
// first src fails to load falls back to the next src in the list, as
// Blink's CSSFontFace::FontLoaded drops a failed
// CSSFontFaceSource and loads the next (core/css/css_font_face.cc:76-91 @
// 5992657f556bcd9d207a4aca187488462f027cab).
func TestFontRegistry_AddUserFontFaceRules_SrcFallback(t *testing.T) {
	ss, err := css.ParseStylesheet(`@font-face {
		font-family: "LOU456-Fallback";
		src: url(missing.woff2) format("woff2"), url(Ahem.ttf) format("truetype");
	}`, css.NewParserContext(""))
	if err != nil {
		t.Fatal(err)
	}
	fetch := func(url string) ([]byte, error) {
		if url == "missing.woff2" {
			return nil, fmt.Errorf("404 %s", url)
		}
		return fetchTestFont(url)
	}
	fr := NewFontRegistry()
	fr.AddUserFontFaceRules(ss.FontFaces, fetch)
	if got := fr.Lookup("LOU456-Fallback", fontselection.NormalRequest); got == "" {
		t.Fatal("face not registered: the second src should load when the first fails")
	}
}

// TestRegisterFontFace_DataURLErrorOmitsPayload pins that a failed data: font
// is reported without its (possibly huge) base64 payload.
func TestRegisterFontFace_DataURLErrorOmitsPayload(t *testing.T) {
	payload := strings.Repeat("!", 4096) // not base64: DecodeDataURL fails
	fr := NewFontRegistry()
	_, err := fr.RegisterFontFace(css.FontFaceRule{Family: "LOU456-bad"}, "data:font/woff2;base64,"+payload, stdnet.RequestResource(fetchTestFont))
	if err == nil {
		t.Fatal("RegisterFontFace of a garbage data: font succeeded")
	}
	if strings.Contains(err.Error(), payload[:256]) {
		t.Errorf("error embeds the data: payload (%d bytes): %.120s...", len(err.Error()), err.Error())
	}
}

// TestFontRegistry_EmptyFamilyName pins that an @font-face named "" is the
// face `font-family: ""` matches (WPT css-fonts/font-palette-empty-font-family),
// and that without one the empty name is passed over for the next family:
// Blink asks the FontFaceCache for it like any other name, and no system font
// (FontFallbackList::GetFontData, platform/fonts/font_fallback_list.cc:149-195
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestFontRegistry_EmptyFamilyName(t *testing.T) {
	ss, err := css.ParseStylesheet(`@font-face { font-family: ""; src: url(Ahem.ttf); }`, css.NewParserContext(""))
	if err != nil {
		t.Fatal(err)
	}
	declared := NewFontRegistry()
	declared.AddUserFontFaceRules(ss.FontFaces, fetchTestFont)
	ahem := declared.Lookup("", fontselection.NormalRequest)
	if ahem == "" {
		t.Fatal(`the @font-face named "" is not registered`)
	}
	primary := func(fr *FontRegistry, family string) string {
		return configWithRegistry(fr).FontPathForFamily(family, fontselection.NormalRequest, false, false)
	}
	serif := primary(NewFontRegistry(), "serif")
	// Not the standard font, unlike serif.
	mono := primary(NewFontRegistry(), "monospace")

	for _, tc := range []struct {
		registry     *FontRegistry
		family, want string
	}{
		{declared, `''`, ahem},
		{declared, `"", serif`, ahem},
		{NewFontRegistry(), `'', serif`, serif},
		{NewFontRegistry(), `'', monospace`, mono},
	} {
		if got := primary(tc.registry, tc.family); got != tc.want {
			t.Errorf("%s: primary font = %q, want %q", tc.family, got, tc.want)
		}
	}
	// Ahem's x-height is 0.8em: the registered face loads.
	if f := createFontFor(declared, "20px", `''`, ""); f.XHeight != 16 {
		t.Errorf("XHeight = %v, want 16 from Ahem", f.XHeight)
	}
}
