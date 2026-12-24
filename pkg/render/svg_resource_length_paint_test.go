package render_test

import (
	"image"
	"testing"

	"louis14/pkg/render"
)

// The lengths of a paint server or mask are of its own computed style
// (LOU-1426): rem of the root's font-size and em of the element's.

// renderRootFontSizePage renders a 100x100 <svg> under a 20px root
// font-size, the basis of every rem below.
func renderRootFontSizePage(t *testing.T, content string) *image.RGBA {
	t.Helper()
	return render.RenderPage(t, `<!DOCTYPE html><html style="font-size:20px"><body style="margin:0">`+
		`<svg width="100" height="100">`+content+`</svg></body></html>`, 200, 200)
}

func TestSVG_GradientLengthsInFontUnits(t *testing.T) {
	for _, tc := range []struct{ name, attrs string }{
		{"rem", `x2="4rem"`},
		{"em", `x2="2em" style="font-size:40px"`},
	} {
		img := renderRootFontSizePage(t,
			`<linearGradient id="lg" gradientUnits="userSpaceOnUse" x1="0" `+tc.attrs+`>`+
				`<stop offset="0" stop-color="black"/><stop offset="1" stop-color="white"/>`+
				`</linearGradient>`+
				`<rect width="100" height="100" fill="url(#lg)"/>`)
		// The ramp ends at 80px.
		sampleColorClose(t, img, 40, 50, 129, 129, 129, 6, tc.name+" midpoint")
		sampleColorClose(t, img, 90, 50, 255, 255, 255, 2, tc.name+" past the end")
	}
}

// regionUnits gives a 40x60 region, in rem of the root and in em of the
// resource element itself.
var regionUnits = []struct{ name, attrs string }{
	{"rem", `width="2rem" height="3rem"`},
	{"em", `width="1em" height="1.5em" style="font-size:40px"`},
}

func TestSVG_MaskAndFilterRegionsInFontUnits(t *testing.T) {
	for _, tc := range regionUnits {
		for _, resource := range []struct{ name, content string }{
			{"mask", `<mask id="r" maskUnits="userSpaceOnUse" x="0" y="0" ` + tc.attrs + `>` +
				`<rect width="100" height="100" fill="white"/></mask>` +
				`<rect width="100" height="100" fill="red" mask="url(#r)"/>`},
			{"filter", `<filter id="r" filterUnits="userSpaceOnUse" x="0" y="0" ` + tc.attrs + `>` +
				`<feFlood flood-color="red"/></filter>` +
				`<rect width="100" height="100" filter="url(#r)"/>`},
		} {
			img := renderRootFontSizePage(t, resource.content)
			where := resource.name + " in " + tc.name
			sampleColorClose(t, img, 38, 58, 255, 0, 0, 2, where+": inside the 40x60 region")
			sampleColorClose(t, img, 42, 30, 255, 255, 255, 2, where+": right of the region")
			sampleColorClose(t, img, 20, 62, 255, 255, 255, 2, where+": below the region")
		}
	}
}

func TestSVG_PatternTileInFontUnits(t *testing.T) {
	for _, tc := range regionUnits {
		img := renderRootFontSizePage(t,
			`<pattern id="p" patternUnits="userSpaceOnUse" `+tc.attrs+`>`+
				`<rect width="20" height="100" fill="red"/></pattern>`+
				`<rect width="100" height="100" fill="url(#p)"/>`)
		// Red stripes 20px wide, every 40px.
		sampleColorClose(t, img, 10, 30, 255, 0, 0, 2, tc.name+": first stripe")
		sampleColorClose(t, img, 30, 30, 255, 255, 255, 2, tc.name+": gap")
		sampleColorClose(t, img, 50, 30, 255, 0, 0, 2, tc.name+": second stripe")
	}
}
