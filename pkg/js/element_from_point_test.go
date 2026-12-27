package js

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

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
	"inline of a positioned inline-block":       "k k k k",
	// Nor for one around an inline with a vertical-align, which is not where the
	// text of the outer one would be.
	"inline of an inline with vertical-align": "a a a k k",
	// Nor for one around a smaller text or a block.
	"inline of a smaller text":                       "a k s k",
	"inline of an inline with an offset and a block": "a d i k",
	// The box of an inline is as high as its line, not as its text.
	"inline with a background in a high line": "a a a",
	"positioned inline with a line height":    "i i i i k",
	// The static position of a box in a relatively positioned inline has not the
	// offset of the inline.
	"absolute box in an inline with an offset": "b b k k",
	// The marker box of a list item reaches up to the item.
	"outside list marker": "l l l l l",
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
	// The paint tree ignores the z-index of a grid item.
	"grid items in one cell": "b",
	// The text of a <clipPath> has no size before it is painted: it clips
	// nothing.
	"clip-path of a text": "d d d",
	// The paint tree puts a float that is a stacking context with the floats, not
	// in the z-order lists.
	"float with a transform over text": "t t t t f",
	// The parser drops a rotate() with a 0 that has no unit.
	"rotate() with a 0 without a unit": "p p d",
	// The parser drops the fill rule of a polygon().
	"polygon() with evenodd": "d d",
	// The clip of a positioned box does not clip the fixed boxes in it.
	"fixed box in a clip": "f f",
	// The transform property of a <clipPath> does not apply, only its attribute.
	"clipPath with a CSS transform": "d body",
	// A <clipPath> with a display attribute of none still clips.
	`clipPath with display="none"`: "body",
	// The parser drops the shapes xywh(), rect() and path(), and the reference
	// boxes such as padding-box.
	"clip-path xywh()": "d d",
	// A negative center of a circle() or an ellipse() counts as not set, and
	// their side keywords and the edge offsets of their centers are not
	// implemented.
	"clip-path circle() with a negative center": "body d",
	"clip-path circle(farthest-side)":           "body",
	// The boxes of flex items are in the order of the document, not in that of
	// their order properties.
	"overlapping flex items with order": "a",
	// The clip-path of a box in columns applies to each fragment by itself.
	"clip-path of a box in two columns": "m",
	// The parser keeps a declaration of clip-rule with an invalid value.
	"invalid clip-rule": "d",
	// The cosine of 90 degrees is not exactly 0 in geometry.Rotate, which leaves
	// the points of one edge next to it.
	"clip-path of a clipPath rotated about its center": "body d body",
	// Only clip-path references count for a cycle of <clipPath>s, not one through
	// a pattern, a mask, a marker or a filter.
	"cycle through a pattern": "d d body d e body body e",
	// The boxes inside a form control, which are flex items or text and so hit
	// before a block over the control, are not laid out.
	"block over a block-level select": "d d i",
	"value of an input under a block": "d d d d",
	"block over a block-level meter":  "d d i",
	"block over a block-level range":  "d d i",
	// An image input without an image is a block with its alt text.
	"block over an image input without an image": "d i i",
	// Layout keeps the display of a part of a table for a form control or a
	// replaced element (layoutObjectDisplay, pkg/layout/layout_tree_builder.go).
	// Chrome makes a control that the theme draws an inline-block
	// (LayoutTheme::AdjustStyle, core/layout/layout_theme.cc:290-308 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and an image is no part of a
	// table.
	"input with display: table-row-group":                                 "d d html html html",
	"input with display: table-cell in a higher row":                      "i d",
	"textarea with display: table-cell under empty-cells: hide":           "w w w d d",
	"progress with display: table-row":                                    "w w",
	"meter with display: table-row":                                       "w w",
	"image with display: table-row":                                       "r r",
	"image with display: table-cell under empty-cells: hide":              "w w",
	"block over an input with display: table-cell":                        "i d d d d d d d",
	"block over an input with display: table-cell without pointer events": "d",
	"block over a textarea with display: table-row":                       "w w body w d d d d",
	"block over a button with display: table-caption":                     "i d d d d d d d",
	"block over a progress with display: table-cell":                      "d d",
	"block over a progress with display: table-caption":                   "d d",
	"block over a meter with display: table-cell":                         "d d",
	"block over a meter with display: table-caption":                      "d d",
	// The same, where appearance and -webkit-appearance are one property.
	"block over an input with -webkit-appearance: none, appearance: auto and display: table-cell":    "d d",
	"block over an input with -webkit-appearance: none, appearance: auto and display: table-caption": "d d",
	// Layout puts the text of a multicol container in the columns, not in an
	// anonymous block there (LayoutBlockFlow::AllowsInlineChildren,
	// core/layout/layout_block_flow.cc:82 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which is hit where a column is
	// not.
	"text in four columns":                              "d o d o o d o d o o d o o o o o o o o o",
	"text in columns before a positioned box":           "d d o d o o",
	"text in columns shorter than its lines":            "d d o o o o o o",
	"inline-blocks in columns shorter than they are":    "i o o o o o o o",
	"text in columns around a spanner in an inline box": "d o o o o o o o",
	// The computed border-radius of a radio button is not 50%.
	"corners of a radio button": "i i i i i",
	// The resizer of a box is not laid out.
	"resizer of a textarea under a block": "d d d",
	// Which boxes are stacking contexts (CreatesStackingContext,
	// pkg/layout/types.go) leaves out sticky and fixed boxes and those with a
	// perspective, and has those with backface-visibility: hidden.
	"sticky box with a z-index in it":         "b b c",
	"fixed box with a negative z-index in it": "a a",
	"box with a perspective":                  "a a b",
	"box with backface-visibility: hidden":    "a b b",
	// Layout halves the collapsed borders of a table cell in its style too
	// (pkg/layout/table_borders.go), and so the inset of the rounded corners.
	"rounded table cell with collapsed borders": "d p p p",
	// Layout clips a table cell that spans a collapsed row to its border box
	// (ClipContentToBorderBox, pkg/layout/table_layout.go).
	"block out of a table cell that spans a collapsed row": "p html html",
}

// elementsFromPoints returns the names of what document.elementFromPoint
// returns for the points of c.
func elementsFromPoints(t *testing.T, c elementFromPointCase) []string {
	t.Helper()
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

	layoutPass := func() *layout.LayoutEngine {
		le := layout.NewLayoutEngine(800, 600)
		le.SetHideScrollbars(true)
		le.Layout(doc)
		return le
	}
	engine := New()
	engine.SetHitTest(render.HitTest)
	engine.setLayoutPasses(layoutPass(), layoutPass)
	if err := executeWithin(t, engine, doc, 10*time.Second); err != nil {
		t.Fatal(err)
	}

	names := strings.Fields(documentElement(doc.Root).Attributes["data-names"])
	if len(names) != len(c.Points) {
		t.Fatalf("got the elements %q for %d points", names, len(c.Points))
	}
	return names
}

// check compares names, what document.elementFromPoint returned for the points of
// c, with what Chrome 159 returns.
func (c *elementFromPointCase) check(t *testing.T, names []string) {
	t.Helper()
	for i, p := range c.Points {
		if names[i] != p[2] {
			t.Errorf("elementFromPoint(%v, %v) = %s, Chrome 159 has %s", p[0], p[1], names[i], p[2])
		}
	}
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
			names := elementsFromPoints(t, c)
			if gap, ok := elementFromPointGaps[c.Name]; ok {
				if got := strings.Join(names, " "); got != gap {
					t.Errorf("got the elements %q, want the %q of elementFromPointGaps, or Chrome 159's and no entry there", got, gap)
				}
				return
			}
			c.check(t, names)
		})
	}
}

// The time to test a point against <clipPath>s that refer to each other does not
// grow with the number of paths through them. The points are from Chrome 159,
// those of the second page from one with 12 links: Chrome's time doubles with
// each link.
func TestElementFromPointManyClipPaths(t *testing.T) {
	const box = `<div id=d style="clip-path:url(#c0);width:100px;height:100px"></div>`
	var all, chain strings.Builder
	const n, links = 12, 32
	for i := range n {
		fmt.Fprintf(&all, `<clipPath id=c%d>`, i)
		for j := range n {
			if j != i {
				fmt.Fprintf(&all, `<rect width=%d height=5 clip-path="url(#c%d)"></rect>`, 100-i, j)
			}
		}
		fmt.Fprintf(&all, `<rect y=10 width=%d height=40 clip-path="url(#c%d)"></rect></clipPath>`, 100-i, (i+1)%n)
	}
	for i := range links {
		link := fmt.Sprintf(`<rect width=100 height=50 clip-path="url(#c%d)"></rect>`, i+1)
		fmt.Fprintf(&chain, `<clipPath id=c%d>%s%s</clipPath>`, i, link, link)
	}
	fmt.Fprintf(&chain, `<clipPath id=c%d><rect width=50 height=50></rect></clipPath>`, links)

	for _, c := range []elementFromPointCase{{
		Name:   "12 clipPaths that all refer to each other",
		HTML:   all.String(),
		Points: [][3]any{{50, 2, "d"}, {50, 20, "d"}, {95, 20, "body"}, {89, 20, "d"}, {88, 20, "d"}, {87, 20, "d"}},
	}, {
		Name:   "32 clipPaths that each refer to the next twice",
		HTML:   chain.String(),
		Points: [][3]any{{25, 20, "d"}, {75, 20, "body"}, {50, 20, "d"}},
	}} {
		t.Run(c.Name, func(t *testing.T) {
			c.HTML = `<svg width=0 height=0 style="position:absolute">` + c.HTML + `</svg>` + box
			c.check(t, elementsFromPoints(t, c))
		})
	}
}
