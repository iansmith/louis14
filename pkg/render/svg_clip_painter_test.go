package render_test

import (
	"image/color"
	"testing"

	"louis14/pkg/render"
)

// TestClipPathReference_CSSBox: a clip-path reference that resolves to no
// <clipPath> leaves a CSS box unclipped, as ClipPathClipper::
// LocalClipPathBoundingBox has no box then (core/paint/clip_path_clipper.cc:
// 457-458 @ feb46ee808abee961e9321277b70b55697d3f8ad; :439-440 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). A <clipPath> with no content
// clips the whole box away.
func TestClipPathReference_CSSBox(t *testing.T) {
	tests := []struct {
		name, head, resources, reference string
		// The colour at (25,25) and at (75,75) of the 100x100 red box.
		near, far color.RGBA
	}{
		{name: "missing id", reference: "url(#nope)", near: canvasRed, far: canvasRed},
		{name: "missing id beside a clipPath", resources: `<clipPath id="c"><rect width="50" height="50"/></clipPath>`,
			reference: "url(#nope)", near: canvasRed, far: canvasRed},
		{name: "id of another kind of resource", resources: `<linearGradient id="g"/>`,
			reference: "url(#g)", near: canvasRed, far: canvasRed},
		{name: "empty clipPath", resources: `<clipPath id="c"></clipPath>`,
			reference: "url(#c)", near: canvasWhite, far: canvasWhite},
		// A cycle is rejected before the content is read
		// (SVGResource::ResourceContainer, core/svg/svg_resource.cc:180-207 @
		// feb46ee808abee961e9321277b70b55697d3f8ad; :138-156 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		{name: "empty clipPath that references itself", resources: `<clipPath id="c" clip-path="url(#c)"></clipPath>`,
			reference: "url(#c)", near: canvasRed, far: canvasRed},
		{name: "clipPath", resources: `<clipPath id="c"><rect width="50" height="50"/></clipPath>`,
			reference: "url(#c)", near: canvasRed, far: canvasWhite},
		// Nothing resolves shapes.svg against an about:blank base, so the
		// reference computes to url(about:invalid) and misses the document's
		// own #c.
		{name: "unresolvable under an about:blank base", head: `<base href="about:blank">`,
			resources: `<clipPath id="c"><rect width="50" height="50"/></clipPath>`,
			reference: "url(shapes.svg#c)", near: canvasRed, far: canvasRed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			src := `<!DOCTYPE html><html><head>` + tt.head +
				`<style>body{margin:0}svg{position:absolute}` +
				`div{width:100px;height:100px;background:red;clip-path:` + tt.reference + `}</style></head><body>` +
				`<svg width="0" height="0">` + tt.resources + `</svg><div></div></body></html>`
			img := render.RenderPage(t, src, 200, 200)
			wantPixel(t, img, 25, 25, tt.near, "near")
			wantPixel(t, img, 75, 75, tt.far, "far")
		})
	}
}
