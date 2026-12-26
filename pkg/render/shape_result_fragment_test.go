package render

import "testing"

// textLayers returns the layers of the text of page, in paint-tree order, that
// a renderer draws from the shape results of its fragments, and those it draws
// as strings, by their text.
func textLayers(t *testing.T, page string) (results, strings []string) {
	t.Helper()
	root, _ := layoutAndBuildPaintTree(t, page)
	r, _, _ := recordingRenderer(t)
	forEachLayer(root, nil, func(layer *PaintLayer, _ []*PaintLayer) {
		if box := layer.Box; box != nil && box.Text != "" {
			if r.shapeResultToDraw(layer) != nil {
				results = append(results, box.Text)
			} else {
				strings = append(strings, box.Text)
			}
		}
	})
	return results, strings
}

// TestShapeResultToDraw_LayoutFragments: the shape result that layout gives a
// fragment is that of the fragment's own text, from its first character to its
// last, wherever the fragment is on its line and in its item. One that is not
// would have its text drawn as a string without a word.
func TestShapeResultToDraw_LayoutFragments(t *testing.T) {
	for _, c := range []struct {
		name, style, content string
		want                 int
	}{
		{"one item", "", `office AV`, 1},
		{"first, middle and last item of a line", "", `A<span>V</span>A`, 3},
		{"after a tag", "", `ab <span>cd</span> ef`, 3},
		{"lines of an item", "width:0", `ab cd ef`, 3},
		{"lines between kerned characters", "width:0;word-break:break-all", `AVA`, 3},
		{"soft hyphen", "", `a&shy;b`, 1},
		{"soft hyphens at the edges", "", `&shy;ab&shy;<span>&shy;c&shy;d</span>`, 2},
		{"soft hyphen that ends a line", "width:0", `ab&shy;cd`, 3},
		{"ligature over tags", "", `of<span>f</span><span>ice</span>`, 3},
		{"ligature that a tag ends", "", `f<span>i</span>`, 2},
		{"two fonts", "", `ab人<span>人cd</span>`, 2},
		{"justified", "width:120px;text-align:justify", `ab cd <span>ef gh</span> ij kl mn`, 10},
		{"ellipsis", "width:50px;overflow:hidden;white-space:nowrap;text-overflow:ellipsis", `abcdefghijk`, 3},
		{"ruby", "", `<ruby>ab<rt>cd</rt></ruby>`, 2},
		{"first line of another font", "} #m::first-line { font-size:30px", `ab<span>cd</span><br>ef`, 3},
	} {
		t.Run(c.name, func(t *testing.T) {
			results, strings := textLayers(t, `<!DOCTYPE html><style>#m { font:20px serif;`+c.style+`}</style><div id="m">`+c.content+`</div>`)
			if len(strings) > 0 || len(results) != c.want {
				t.Errorf("drawn from the shape result: %q, as strings: %q; want %d from the result", results, strings, c.want)
			}
		})
	}
}
