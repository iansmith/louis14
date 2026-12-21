package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"

	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/js"
	"louis14/pkg/layout"
	"louis14/pkg/network/mime"
	"louis14/pkg/render"
	"louis14/pkg/text"
)

func main() {
	if len(os.Args) < 3 {
		fmt.Fprintf(os.Stderr, "Usage: %s <input.html> <output.png> [width] [height]\n", os.Args[0])
		os.Exit(1)
	}
	inputFile := os.Args[1]
	outputFile := os.Args[2]

	// Default viewport size
	viewportWidth := 800.0
	viewportHeight := 2400.0 // Much taller default for typical web pages

	// Parse optional width and height arguments
	if len(os.Args) >= 4 {
		fmt.Sscanf(os.Args[3], "%f", &viewportWidth)
	}
	if len(os.Args) >= 5 {
		fmt.Sscanf(os.Args[4], "%f", &viewportHeight)
	}

	htmlContent, err := os.ReadFile(inputFile)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error reading file: %v\n", err)
		os.Exit(1)
	}
	// Create a filesystem CSS fetcher that resolves relative paths against the input file
	baseDir := filepath.Dir(inputFile)
	cssFetcher := func(uri string) (string, error) {
		resolvedPath := uri
		if !filepath.IsAbs(uri) {
			resolvedPath = filepath.Join(baseDir, uri)
		}
		data, err := os.ReadFile(resolvedPath)
		if err != nil {
			return "", err
		}
		return string(data), nil
	}

	doc, err := html.ParseDocument(string(htmlContent), mime.GetWellKnownMIMETypeFromFile(inputFile), cssFetcher, nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing HTML: %v\n", err)
		os.Exit(1)
	}

	// Create a filesystem fetcher that resolves relative paths against the input file
	fetcher := images.NewFilesystemFetcher(inputFile)

	newLayoutEngine := func() *layout.LayoutEngine {
		le := layout.NewLayoutEngine(viewportWidth, viewportHeight)
		le.SetImageFetcher(fetcher)
		return le
	}
	layoutEngine := newLayoutEngine()
	boxes := layoutEngine.Layout(doc)

	renderer := render.NewRenderer(int(viewportWidth), int(viewportHeight))
	renderer.SetImageFetcher(fetcher)
	renderer.Render(boxes)

	// Execute JavaScript if there are scripts
	if js.HasScriptWork(doc) {
		engine := js.New()
		engine.SetImageFetcher(fetcher)
		engine.SetSVGImageForCanvas(render.SVGImageForCanvas(text.DefaultFontConfig()))
		// Re-layout and re-render with JS modifications
		boxes2, err := engine.ExecuteWithLayout(doc, layoutEngine, newLayoutEngine)
		if err != nil {
			log.Printf("js: %v", err)
		}
		renderer = render.NewRenderer(int(viewportWidth), int(viewportHeight))
		renderer.SetImageFetcher(fetcher)
		renderer.Render(boxes2)
	}

	if err := renderer.SavePNG(outputFile); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving PNG: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Successfully rendered %s to %s\n", inputFile, outputFile)
	fmt.Printf("Viewport: %.0fx%.0f, Rendered %d boxes\n", viewportWidth, viewportHeight, len(boxes))
}
