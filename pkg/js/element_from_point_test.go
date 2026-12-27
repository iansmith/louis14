package js

import (
	"encoding/json"
	"strings"
	"testing"

	"louis14/pkg/layout"
	"louis14/pkg/render"
)

// elementFromPointCase is a page of testdata/chrome159/element_from_point.json
// and what document.elementFromPoint returns for points of it in Chrome 159:
// [x, y, name], the name being the element's id, or its local name when it has
// none, or "null".
type elementFromPointCase struct {
	Name   string   `json:"name"`
	Quirks bool     `json:"quirks"`
	HTML   string   `json:"html"`
	Points [][3]any `json:"points"`
}

// elementFromPointStyle starts each page.
const elementFromPointStyle = `<style>body{margin:0;font:20px/20px Ahem}div{height:50px}</style>`

// elementFromPointScript reads the elements at the points of a page, POINTS,
// when it has loaded.
const elementFromPointScript = `
	onload = function () {
		var names = POINTS.map(function (p) {
			var e = document.elementFromPoint(p[0], p[1]);
			return e ? e.id || e.localName : "null";
		});
		document.documentElement.setAttribute("data-names", names.join(" "));
	};`

// elementFromPointGaps has, for the pages where louis14 does not return what
// Chrome does because of something that hit testing builds on, the elements it
// returns.
var elementFromPointGaps = map[string]string{
	// Layout makes no box for an inline that has only a margin or a padding
	// (inlineBoxPaintsOrContains, pkg/layout/inline_layout.go).
	"inline padding above the line": "s d d d",
	"inline box snapped":            "d d d d d d d",
	"text snapped before a gap":     "b b b b b s s d d",
	// Nor for one whose only content is a replaced or atomic inline box, which is
	// taller than the text of the inline.
	"inline of an image without pointer events": "a a a a",
	"inline of a hidden inline-block":           "a a a a",
	// The box of an inline is as high as its line, not as its text.
	"inline with a background in a high line": "a a a",
	// An annotation is only its text, not a line as wide as its base.
	"ruby": "d d t d d r",
	// The content of a closed <details> is laid out.
	"details": "s s d",
	// The two <select> are aligned at other baselines.
	"select and option": "s body",
	// content-visibility is not implemented.
	"content-visibility hidden": "k",
	// The areas of an image map and the shapes of an <svg> are not hit tested.
	"image map":           "i i",
	"svg text in a group": "v v",
	// The cascade drops an initial value, and pointer-events does not inherit
	// there, so initial looks like no declaration.
	"pointer-events initial": "body body",
	// The parser keeps a declaration of pointer-events with an invalid value.
	"invalid pointer-events": "b",
	// A <select> with a size is laid out as a drop-down.
	"list box": "m html html",
	// The fallback content of an <object> is not laid out.
	"object with fallback": "o d",
	// The paint tree ignores the z-index of a grid item, and does not paint each
	// as a unit.
	"grid items in one cell":            "b",
	"text of a grid item under another": "a",
	// The text of a <clipPath> has no size before it is painted: it clips
	// nothing.
	"clip-path of a text": "d d d",
	// The parser drops the fill rule of a polygon().
	"polygon() with evenodd": "d d",
	// The clip of a positioned box does not clip the fixed boxes in it.
	"fixed box in a clip": "f f",
}

// document.elementFromPoint returns the element Chrome 159 returns, for boxes
// in each phase of painting and hit testing, clipped, transformed and
// scrolled.
func TestElementFromPoint(t *testing.T) {
	var cases []elementFromPointCase
	if err := json.Unmarshal([]byte(readChrome159File(t, "element_from_point.json")), &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			page := elementFromPointStyle + c.HTML
			if !c.Quirks {
				page = "<!DOCTYPE html>" + page
			}
			points, err := json.Marshal(c.Points)
			if err != nil {
				t.Fatal(err)
			}
			doc := parseHTMLAt(t, scenarioDocumentURL, page)
			doc.Scripts = append(doc.Scripts, strings.Replace(elementFromPointScript, "POINTS", string(points), 1))

			newEngine := func() *layout.LayoutEngine {
				le := layout.NewLayoutEngine(800, 600)
				le.SetHideScrollbars(true)
				return le
			}
			first := newEngine()
			first.Layout(doc)
			engine := New()
			engine.SetHitTest(render.HitTest)
			if _, err := engine.ExecuteWithLayout(doc, first, newEngine); err != nil {
				t.Fatal(err)
			}

			names := strings.Fields(documentElement(doc.Root).Attributes["data-names"])
			if len(names) != len(c.Points) {
				t.Fatalf("got the elements %q for %d points", names, len(c.Points))
			}
			if gap, ok := elementFromPointGaps[c.Name]; ok {
				if got := strings.Join(names, " "); got != gap {
					t.Errorf("got the elements %q, want the %q of elementFromPointGaps, or Chrome 159's and no entry there", got, gap)
				}
				return
			}
			for i, p := range c.Points {
				if names[i] != p[2] {
					t.Errorf("elementFromPoint(%v, %v) = %s, Chrome 159 has %s", p[0], p[1], names[i], p[2])
				}
			}
		})
	}
}
