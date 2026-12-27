package js

import (
	"encoding/json"
	"strings"
	"testing"

	"louis14/pkg/layout"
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
			if _, err := New().ExecuteWithLayout(doc, first, newEngine); err != nil {
				t.Fatal(err)
			}

			names := strings.Fields(documentElement(doc.Root).Attributes["data-names"])
			if len(names) != len(c.Points) {
				t.Fatalf("got the elements %q for %d points", names, len(c.Points))
			}
			for i, p := range c.Points {
				if names[i] != p[2] {
					t.Errorf("elementFromPoint(%v, %v) = %s, Chrome 159 has %s", p[0], p[1], names[i], p[2])
				}
			}
		})
	}
}
