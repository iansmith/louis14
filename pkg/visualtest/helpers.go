package visualtest

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/js"
	"louis14/pkg/layout"
	"louis14/pkg/network/mime"
	"louis14/pkg/render"
	"louis14/pkg/text"
	"louis14/pkg/weborigin"
	stdnet "louis14/std/net"
)

// scriptTaskBudget is the wall-clock budget of one script task
// (js.Engine.SetTaskBudget); 0 keeps the engine's default.
var scriptTaskBudget time.Duration

// RenderHTMLToFile renders HTML content to a PNG file
func RenderHTMLToFile(htmlContent string, outputPath string, width, height int) error {
	return RenderHTMLToFileWithBase(htmlContent, outputPath, width, height, "")
}

// Settings are the page settings a render runs with (blink::Settings).
type Settings struct {
	// HideScrollbars: no scroll container, the viewport included, has
	// scrollbars (Settings::GetHideScrollbars; Chrome's --hide-scrollbars).
	HideScrollbars bool
	// MIMEType is the type of the document; empty when it is not known.
	MIMEType string
	// FileName is the name of the document's file in the base path; empty
	// when it is not known, and then a document of the WPT corpus has its
	// directory's URL. A document outside the corpus has no URL.
	FileName string
}

// RenderHTMLToFileWithBase renders HTML content to a PNG file with the
// default Settings: see RenderHTMLToFileWithSettings.
func RenderHTMLToFileWithBase(htmlContent string, outputPath string, width, height int, basePath string) error {
	return RenderHTMLToFileWithSettings(htmlContent, outputPath, width, height, basePath, Settings{})
}

// RenderHTMLToFileWithSettings renders HTML content to a PNG file. basePath
// is the directory of the document; when set, every subresource the
// document references (stylesheets, scripts, @font-face sources, images,
// nested documents, external SVG) is loaded from the WPT corpus through one
// wptResourceResolver for that directory.
func RenderHTMLToFileWithSettings(htmlContent string, outputPath string, width, height int, basePath string, settings Settings) error {
	var doc *html.Document
	var err error

	var resolver wptResourceResolver
	if basePath != "" {
		resolver = newWPTResourceResolver(basePath)
		// Scripts resolve exactly like stylesheets, so <script src> reuses
		// the CSS fetcher.
		cssFetcher := createFileCSSFetcher(resolver)
		doc, err = html.ParseDocument(htmlContent, settings.MIMEType, cssFetcher, html.ScriptFetcher(cssFetcher))
	} else {
		doc, err = html.ParseDocument(htmlContent, settings.MIMEType, nil, nil)
	}
	if err != nil {
		return fmt.Errorf("parse error: %w", err)
	}
	if url := resolver.documentURL(settings.FileName); url != "" {
		// The document is at the URL wptserve serves its file at, and has
		// that URL's origin (DocumentLoader::CalculateOrigin, as
		// html.Document.CommitSecurityOrigin cites it): the origin
		// wptImageFetcher gives the requests of a document that has none.
		// Relative URLs still resolve in the resolver, so doc.BaseDir stays
		// empty.
		doc.Source = html.FrameSource{URL: url}
		doc.CommitSecurityOrigin(weborigin.SecurityOrigin{})
	}

	// The document's fonts: the @font-face rules of its active sheets, as
	// they stand at each layout and at paint. Without a base path there is
	// nowhere to fetch a face from.
	var fontFetcher text.FontFetcher
	if basePath != "" {
		fontFetcher = resolver.fetch
	}
	fonts := text.NewDocumentFonts(doc, float64(width), float64(height), text.DefaultFontConfig(), fontFetcher)

	// Layout
	engine := layout.NewLayoutEngine(float64(width), float64(height))
	engine.SetFontConfig(fonts.Config())
	engine.SetHideScrollbars(settings.HideScrollbars)

	// Set up image fetcher if base path is provided
	var fetcher images.ImageFetcher
	if basePath != "" {
		fetcher = wptImageFetcher{resolver}
		engine.SetImageFetcher(fetcher)
		engine.SetDocumentFetcher(createFileDocumentFetcher(resolver))
	}

	boxes := engine.Layout(doc)

	// Execute JavaScript if the document has scripts, then re-layout.
	if js.HasScriptWork(doc) {
		// newPostScriptEngine builds a layout engine for the DOM as scripts
		// leave it: the mid-script layouts scroll bindings force and the
		// final pass below.
		newPostScriptEngine := func() *layout.LayoutEngine {
			e := layout.NewLayoutEngine(float64(width), float64(height))
			e.SetFontConfig(fonts.Config())
			e.SetHideScrollbars(settings.HideScrollbars)
			if fetcher != nil {
				e.SetImageFetcher(fetcher)
			}
			if basePath != "" {
				e.SetDocumentFetcher(createFileDocumentFetcher(resolver))
			}
			return e
		}
		jsEng := js.New()
		jsEng.SetImageFetcher(fetcher)
		// What a script loads is drawn from what the page fetches and the
		// blob: URLs the script made.
		fetcher = jsEng.ImageFetcher()
		jsEng.SetSVGImageForCanvas(render.SVGImageForCanvas(fonts.Config()))
		jsEng.SetHitTest(render.HitTest)
		if scriptTaskBudget > 0 {
			jsEng.SetTaskBudget(scriptTaskBudget)
		}
		// The scripts, then the layout pass that picks up their DOM
		// mutations.
		var jsErr error
		boxes, jsErr = jsEng.ExecuteWithLayout(doc, engine, newPostScriptEngine)
		if errors.Is(jsErr, js.ErrTaskDidNotReturn) {
			// The page was given up: under wptrunner the test is a
			// TIMEOUT. What it left is not rendered and compared, or a
			// test and a reference stopped at the same point would match.
			return fmt.Errorf("js: %w", jsErr)
		}
		if jsErr != nil {
			log.Printf("js: %v", jsErr)
		}
	}

	// The @counter-style rules of the document's active stylesheets.
	counterStyles := css.DocumentCounterStyles(doc, float64(width), float64(height))

	// Render
	renderer := render.NewRenderer(width, height)
	renderer.SetFonts(fonts.Config())
	if fetcher != nil {
		renderer.SetImageFetcher(fetcher)
	}
	if basePath != "" {
		renderer.SetExternalSVGFetcher(createExternalSVGFetcher(resolver))
	}
	if len(counterStyles) > 0 {
		renderer.SetCounterStyles(counterStyles)
	}
	// LOU-344: ::selection highlight painting. doc.Selection is populated
	// by the JS execution above (document.createRange/getSelection/
	// addRange); nil when the test's script never touched it, in which
	// case drawText's selection check no-ops immediately.
	renderer.SetSelectionContext(doc.Selection, css.ActiveDocumentStylesheets(doc, float64(width), float64(height)), float64(width), float64(height))
	// LOU-705: the focused element decides whether the caret at a collapsed
	// selection paints (FrameCaret::ShouldShowCaret).
	renderer.SetFocusedElement(doc.FocusedElement)
	// LOU-349: ::target-text highlight painting. doc.TargetTextRanges is
	// populated by the JS execution above (window.location.hash/href
	// assigning a `:~:text=` directive, see pkg/js/dom_location.go); nil
	// when the test's script never touched it, in which case drawText's
	// target-text check no-ops immediately (same fail-open shape as
	// Selection above). Stylesheets/viewport are NOT passed again here —
	// see SetTargetTextRanges's doc comment for why it reuses the triple
	// SetSelectionContext just set.
	renderer.SetTargetTextRanges(doc.TargetTextRanges)
	// LOU-354: ::highlight(name) highlight painting. doc.CustomHighlights/
	// CustomHighlightOrder are populated by the JS execution above
	// (CSS.highlights.set, see pkg/js/dom_highlight.go); nil/empty when the
	// test's script never touched CSS.highlights, in which case drawText's
	// custom-highlight check no-ops immediately (same fail-open shape as
	// TargetTextRanges above).
	renderer.SetCustomHighlights(doc.CustomHighlights, doc.CustomHighlightOrder)
	renderer.Render(boxes)

	// Ensure output directory exists
	if err := os.MkdirAll(filepath.Dir(outputPath), 0755); err != nil {
		return fmt.Errorf("failed to create output directory: %w", err)
	}

	// Save
	if err := renderer.SavePNG(outputPath); err != nil {
		return fmt.Errorf("save error: %w", err)
	}

	return nil
}

// createFileCSSFetcher creates the CSSFetcher (also used for <script src>)
// that loads stylesheets from the WPT corpus through resolver.
func createFileCSSFetcher(resolver wptResourceResolver) html.CSSFetcher {
	return func(uri string) (string, error) {
		data, err := resolver.readFile(uri)
		return string(data), err
	}
}

// createFileDocumentFetcher creates a DocumentFetcher that loads HTML
// documents from the WPT corpus through resolver, after decoding inline
// data:text/html, URIs.
func createFileDocumentFetcher(resolver wptResourceResolver) layout.DocumentFetcher {
	return func(uri string) (string, string, error) {
		if content, ok := strings.CutPrefix(uri, "data:text/html,"); ok {
			return content, "text/html", nil
		}
		data, docPath, err := resolver.serve(uri)
		if err != nil {
			return "", "", err
		}
		return string(data), documentSettings(docPath).MIMEType, nil
	}
}

// createExternalSVGFetcher creates an ExternalSVGFetcher closure for
// `filter: url(doc#id)` references. data: URLs are static data
// (stdnet.RequestResource) and file:// URLs read the named file; everything
// else loads from the WPT corpus through resolver.
//
// LOU-138 phase 5 eliminated the previous cssDirs fallback: external
// stylesheets now carry their own ParserContext.BaseDir, so url() refs
// inside them get pre-resolved at CSS parse time against the sheet's own
// location. The fetcher receives the already-rooted URI on first try.
// LOU-130 Phase 2 wiring.
func createExternalSVGFetcher(resolver wptResourceResolver) func(uri string) ([]byte, error) {
	return stdnet.RequestResource(func(uri string) ([]byte, error) {
		if !stdnet.IsFileURL(uri) {
			return resolver.readFile(uri)
		}
		p, err := stdnet.FileURLToPath(uri)
		if err != nil {
			return nil, err
		}
		return os.ReadFile(p)
	})
}

// RenderHTMLFile renders an HTML file to a PNG file
func RenderHTMLFile(htmlPath, outputPath string, width, height int) error {
	htmlContent, err := os.ReadFile(htmlPath)
	if err != nil {
		return fmt.Errorf("failed to read HTML file: %w", err)
	}

	return RenderHTMLToFileWithSettings(string(htmlContent), outputPath, width, height, "", documentSettings(htmlPath))
}

// documentSettings is the Settings a document of the WPT corpus renders
// with: its MIME type is that of its file extension, as wptserve sends it,
// and its file name gives it its URL.
func documentSettings(path string) Settings {
	return Settings{MIMEType: mime.GetWellKnownMIMETypeFromFile(path), FileName: filepath.Base(path)}
}
