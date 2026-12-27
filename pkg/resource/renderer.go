package resource

import (
	"fmt"
	"image"
	"log"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/js"
	"louis14/pkg/layout"
	"louis14/pkg/render"
	"louis14/pkg/text"
	stdnet "louis14/std/net"
	"mazarin/textshape"
)

// Renderer renders HTML content onto an image.
type Renderer interface {
	Render(htmlContent string, target *image.RGBA) error
}

// Louis14Renderer renders HTML using the louis14 layout and rendering engine.
type Louis14Renderer struct {
	fetcher       Fetcher
	fonts         text.FontConfig
	jsEngine      *js.Engine              // nil = skip JS execution
	mimeType      string                  // the documents' MIME type; "" = not known
	glyphProvider textshape.GlyphProvider // nil = use default DirectGlyphProvider
}

// SetJSEngine configures a JavaScript engine for DOM manipulation.
// When set, a document with scripts is laid out, its scripts run against
// that layout and mutate the DOM, and the layout pass that follows them is
// the one rendered.
func (r *Louis14Renderer) SetJSEngine(engine *js.Engine) {
	r.jsEngine = engine
}

// SetMIMEType sets the MIME type of the documents to render, a Content-Type
// header's value included: it decides whether they are parsed as XML or as
// HTML (html.ParseDocument).
func (r *Louis14Renderer) SetMIMEType(mimeType string) {
	r.mimeType = mimeType
}

// NewLouis14Renderer creates a new Louis14Renderer with the given fetcher and font paths.
// The fetcher is used to load external stylesheets and images.
// If fonts is nil or zero-value, the default bundled fonts are used.
func NewLouis14Renderer(fetcher Fetcher, fonts ...text.FontConfig) *Louis14Renderer {
	fc := text.DefaultFontConfig()
	if len(fonts) > 0 && fonts[0].Regular != "" {
		fc = fonts[0]
	}
	return &Louis14Renderer{fetcher: fetcher, fonts: fc}
}

// SetGlyphProvider configures a custom GlyphProvider for font rasterization.
// When set, the renderer uses this provider instead of the default
// DirectGlyphProvider (which requires font files on the local filesystem).
func (r *Louis14Renderer) SetGlyphProvider(provider textshape.GlyphProvider) {
	r.glyphProvider = provider
}

// newRenderer creates a render.Renderer for the given target image,
// using the custom GlyphProvider if one was configured.
func (r *Louis14Renderer) newRenderer(target *image.RGBA) *render.Renderer {
	if r.glyphProvider != nil {
		return render.NewRendererForImageWithProvider(target, r.glyphProvider)
	}
	return render.NewRendererForImage(target)
}

// newRendererForDC creates a render.Renderer using an existing DrawContext.
// The DC's image, translation, and provider are used directly.
func (r *Louis14Renderer) newRendererForDC(dc textshape.DrawContext) *render.Renderer {
	return render.NewRendererForDrawContext(dc)
}

// RenderAutoHeight performs layout to measure content height, then renders at full height.
// Returns the rendered image sized to the full content.
func (r *Louis14Renderer) RenderAutoHeight(htmlContent string, width int) (*image.RGBA, error) {
	viewportWidth := float64(width)
	// Use a large initial height for layout (doesn't clip, just sets viewport for vh units)
	viewportHeight := 10000.0

	cssFetcher, imageFetcher := r.buildFetchers()

	doc, err := html.ParseDocument(htmlContent, r.mimeType, cssFetcher, nil)
	if err != nil {
		return nil, fmt.Errorf("parsing HTML: %w", err)
	}

	// Override viewport width from <meta name="viewport" content="width=...">
	if doc.ViewportWidth > 0 {
		viewportWidth = float64(doc.ViewportWidth)
	}

	// Layout pass to measure content height
	newEngine := func() *layout.LayoutEngine {
		le := newLayoutEngine(viewportWidth, viewportHeight, imageFetcher)
		le.SetViewportHeightIsAuto(true)
		return le
	}
	layoutEngine := newEngine()
	boxes := layoutEngine.Layout(doc)

	// Execute JavaScript if engine is configured
	if r.jsEngine != nil && js.HasScriptWork(doc) {
		boxes = r.executeScripts(doc, layoutEngine, newEngine, &imageFetcher)
	}

	// Measure content height from box tree
	contentHeight := measureContentHeight(boxes)
	if contentHeight < 1 {
		contentHeight = 1
	}

	// Register @font-face web fonts
	fonts := r.documentFonts(doc, viewportWidth, viewportHeight)

	// Collect @counter-style rules
	counterStyles := css.DocumentCounterStyles(doc, viewportWidth, viewportHeight)

	// Create image at the measured height and render
	target := image.NewRGBA(image.Rect(0, 0, width, int(contentHeight+0.5)))
	renderer := r.newRenderer(target)
	renderer.SetFonts(fonts.Config())
	if imageFetcher != nil {
		renderer.SetImageFetcher(imageFetcher)
	}
	if len(counterStyles) > 0 {
		renderer.SetCounterStyles(counterStyles)
	}
	renderer.Render(boxes)

	return target, nil
}

// measureContentHeight walks the box tree and returns the maximum Y extent.
// For html and body roots we ALWAYS use the children's extent rather than
// the box's own bottom. The layout engine inflates body's height to fill
// the (deliberately huge) viewport when no explicit height is set, which
// would make the auto-height render produce a viewport-tall image of mostly
// blank space. Trusting only the children gives us the true content extent.
func measureContentHeight(boxes []*layout.Box) float64 {
	maxY := 0.0
	for _, box := range boxes {
		if isAutoHeightRoot(box) {
			if childMax := measureContentHeight(box.Children); childMax > maxY {
				maxY = childMax
			}
			continue
		}

		bottom := box.Y + box.Border.Top + box.Padding.Top + box.Height + box.Padding.Bottom + box.Border.Bottom + box.Margin.Bottom
		if bottom > maxY {
			maxY = bottom
		}
		if childMax := measureContentHeight(box.Children); childMax > maxY {
			maxY = childMax
		}
	}
	return maxY
}

// isAutoHeightRoot returns true for html and body elements. These are
// treated as auto-height containers when measuring content extent for
// auto-height rendering — the layout engine inflates them to the
// viewport height (which is intentionally large to allow vh units to
// resolve), and using their bottom would yield a viewport-sized image
// of mostly blank space instead of just the actual content.
func isAutoHeightRoot(box *layout.Box) bool {
	if box.Node == nil {
		return false
	}
	tag := box.Node.TagName
	return tag == "html" || tag == "body"
}

// newLayoutEngine returns a layout engine for the viewport that fetches
// images with imageFetcher (nil for none).
func newLayoutEngine(viewportWidth, viewportHeight float64, imageFetcher images.ImageFetcher) *layout.LayoutEngine {
	le := layout.NewLayoutEngine(viewportWidth, viewportHeight)
	if imageFetcher != nil {
		le.SetImageFetcher(imageFetcher)
	}
	return le
}

// executeScripts runs doc's scripts on the renderer's JavaScript engine and
// returns the boxes of the layout pass that follows them
// (js.Engine.ExecuteWithLayout). first is the pass the caller already ran.
// The scripts fetch through *imageFetcher, which from then on is the
// engine's fetcher (js.Engine.ImageFetcher): the passes newEngine makes and
// the paint load what the page fetches and the blob: URLs its scripts made.
func (r *Louis14Renderer) executeScripts(doc *html.Document, first *layout.LayoutEngine, newEngine func() *layout.LayoutEngine, imageFetcher *images.ImageFetcher) []*layout.Box {
	r.jsEngine.SetImageFetcher(*imageFetcher)
	*imageFetcher = r.jsEngine.ImageFetcher()
	r.jsEngine.SetSVGImageForCanvas(render.SVGImageForCanvas(r.fonts))
	r.jsEngine.SetHitTest(render.HitTest)
	boxes, err := r.jsEngine.ExecuteWithLayout(doc, first, newEngine)
	if err != nil {
		log.Printf("js: %v", err)
	}
	return boxes
}

// buildFetchers creates CSS and image fetcher functions from the Fetcher interface.
func (r *Louis14Renderer) buildFetchers() (html.CSSFetcher, images.ImageFetcher) {
	var cssFetcher html.CSSFetcher
	if r.fetcher != nil {
		cssFetcher = func(uri string) (string, error) {
			if df, ok := r.fetcher.(*DefaultFetcher); ok {
				return df.FetchCSS(uri)
			}
			body, _, err := r.fetcher.Fetch(uri)
			if err != nil {
				return "", err
			}
			return string(body), nil
		}
	}

	var imageFetcher images.ImageFetcher
	if r.fetcher != nil {
		imageFetcher = images.BytesFetcher(stdnet.RequestResource(func(uri string) ([]byte, error) {
			if df, ok := r.fetcher.(*DefaultFetcher); ok {
				return df.FetchImage(uri)
			}
			body, _, err := r.fetcher.Fetch(uri)
			if err != nil {
				return nil, err
			}
			return body, nil
		}))
	}

	return cssFetcher, imageFetcher
}

// documentFonts returns doc's font configuration in a viewport of the given
// size: the renderer's fonts with the faces of the @font-face rules of the
// document's active stylesheets, fetched through the renderer's fetcher
// (none without one).
func (r *Louis14Renderer) documentFonts(doc *html.Document, viewportWidth, viewportHeight float64) *text.DocumentFonts {
	var fontFetcher text.FontFetcher
	if r.fetcher != nil {
		fontFetcher = stdnet.RequestResource(func(uri string) ([]byte, error) {
			body, _, err := r.fetcher.Fetch(uri)
			if err != nil {
				return nil, err
			}
			return body, nil
		})
	}
	return text.NewDocumentFonts(doc, viewportWidth, viewportHeight, r.fonts, fontFetcher)
}

// Render parses the HTML content, performs layout, and renders onto the target image.
// The viewport width and height are derived from the target image dimensions.
func (r *Louis14Renderer) Render(htmlContent string, target *image.RGBA) error {
	bounds := target.Bounds()
	viewportWidth := float64(bounds.Dx())
	viewportHeight := float64(bounds.Dy())

	cssFetcher, imageFetcher := r.buildFetchers()

	doc, err := html.ParseDocument(htmlContent, r.mimeType, cssFetcher, nil)
	if err != nil {
		return fmt.Errorf("parsing HTML: %w", err)
	}

	// Layout
	newEngine := func() *layout.LayoutEngine {
		return newLayoutEngine(viewportWidth, viewportHeight, imageFetcher)
	}
	layoutEngine := newEngine()
	boxes := layoutEngine.Layout(doc)

	// paint renders boxes onto the target image with the @font-face and
	// @counter-style rules of the sheets active when it is called.
	fonts := r.documentFonts(doc, viewportWidth, viewportHeight)
	paint := func(renderer *render.Renderer, boxes []*layout.Box) {
		renderer.SetFonts(fonts.Config())
		if imageFetcher != nil {
			renderer.SetImageFetcher(imageFetcher)
		}
		if counterStyles := css.DocumentCounterStyles(doc, viewportWidth, viewportHeight); len(counterStyles) > 0 {
			renderer.SetCounterStyles(counterStyles)
		}
		renderer.Render(boxes)
	}

	// With scripts to run, the layout pass that follows them is the one
	// painted: a paint of the first pass would be painted over whole.
	if r.jsEngine != nil && js.HasScriptWork(doc) {
		paint(render.NewRendererForImage(target), r.executeScripts(doc, layoutEngine, newEngine, &imageFetcher))
		return nil
	}
	paint(r.newRenderer(target), boxes)
	return nil
}

// RenderWithDC renders HTML content using the provided DrawContext.
// The DC's current translation and clipping define the viewport.
// viewportW and viewportH specify the layout viewport size in pixels.
func (r *Louis14Renderer) RenderWithDC(htmlContent string, dc textshape.DrawContext, viewportW, viewportH float64) error {
	cssFetcher, imageFetcher := r.buildFetchers()

	doc, err := html.ParseDocument(htmlContent, r.mimeType, cssFetcher, nil)
	if err != nil {
		return fmt.Errorf("parsing HTML: %w", err)
	}

	boxes := newLayoutEngine(viewportW, viewportH, imageFetcher).Layout(doc)

	fonts := r.documentFonts(doc, viewportW, viewportH)
	counterStyles := css.DocumentCounterStyles(doc, viewportW, viewportH)

	renderer := r.newRendererForDC(dc)
	renderer.SetFonts(fonts.Config())
	if imageFetcher != nil {
		renderer.SetImageFetcher(imageFetcher)
	}
	if len(counterStyles) > 0 {
		renderer.SetCounterStyles(counterStyles)
	}
	// Use RenderEmbedded so the base and view background fills are scoped to the
	// caller-supplied viewport rect rather than calling dc.Clear() (which
	// would blank the entire host DrawContext, including sibling UI).
	renderer.RenderEmbedded(boxes, viewportW, viewportH)

	return nil
}
