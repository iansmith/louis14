package text

import (
	"louis14/pkg/text/fontselection"
	"os"
	"path/filepath"
	"testing"

	"louis14/pkg/html"
)

// DocumentFonts follows the document's active sheets: its configuration
// gains a face when the face's sheet becomes active and loses it when the
// sheet stops being active, as Blink's FontFaceCache does
// (ScopedStyleResolver::AddFontFaceRules,
// third_party/blink/renderer/core/css/resolver/scoped_style_resolver.cc:83-105;
// StyleEngine::RemoveFontFaceRules, core/css/style_engine.cc:1112-1125 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Faces are fetched again only
// when the rules change.
func TestDocumentFontsFollowsActiveSheets(t *testing.T) {
	ahem, err := os.ReadFile(filepath.Join("..", "..", "fonts", "Ahem.ttf"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := html.Parse(`<style id="s" media="print">@font-face { font-family: DocumentFontsFace; src: url(face.ttf) }</style>`)
	if err != nil {
		t.Fatal(err)
	}
	fetches := 0
	fonts := NewDocumentFonts(doc, 800, 600, DefaultFontConfig(), func(string) ([]byte, error) {
		fetches++
		return ahem, nil
	})
	registered := func() bool {
		registry := fonts.Config().Registry
		return registry != nil && registry.Lookup("DocumentFontsFace", fontselection.NormalRequest) != ""
	}
	setMedia := func(media string) {
		doc.Stylesheets[0].Owner.Attributes["media"] = media
		doc.UpdateActiveStyleSheets()
	}

	if registered() || fetches != 0 {
		t.Fatalf("media=print: face registered=%v after %d fetches, want no face and no fetch", registered(), fetches)
	}
	setMedia("all")
	if !registered() || fetches != 1 {
		t.Fatalf("media=all: face registered=%v after %d fetches, want the face after 1 fetch", registered(), fetches)
	}
	if first, second := fonts.Config().Registry, fonts.Config().Registry; first != second || fetches != 1 {
		t.Errorf("unchanged rules: registry rebuilt (%d fetches), want the same registry and no further fetch", fetches)
	}
	setMedia("print")
	if registered() {
		t.Errorf("media=print again: the face is still registered")
	}
	// A source the document has already requested is not requested again.
	setMedia("all")
	if !registered() || fetches != 1 {
		t.Errorf("media=all again: face registered=%v after %d fetches, want the face and still 1 fetch", registered(), fetches)
	}

	// With no fetcher no face can load: the configuration is the base.
	setMedia("all")
	if got := NewDocumentFonts(doc, 800, 600, DefaultFontConfig(), nil).Config(); got.Registry != nil {
		t.Errorf("nil fetcher: Config has a registry")
	}
}
