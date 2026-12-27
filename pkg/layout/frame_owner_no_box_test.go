package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/html"
)

// An <iframe> loads its document whether or not it has a box
// (HTMLFrameElementBase::DidNotifySubtreeInsertionsToDocument,
// core/html/html_frame_element_base.cc:200-211 @
// feb46ee808abee961e9321277b70b55697d3f8ad); an <object> loads only with one
// (Chrome 159). A source is fetched once, not on each layout pass.
func TestFrameOwner_LoadsWithoutBox(t *testing.T) {
	for _, tc := range []struct {
		markup  string
		loads   bool
		fetches int
	}{
		{`<iframe id=f hidden src=child.html></iframe>`, true, 1},
		{`<iframe id=f style="display:none" src=child.html></iframe>`, true, 1},
		{`<div hidden><iframe id=f src=child.html></iframe></div>`, true, 1},
		{`<iframe id=f hidden srcdoc="<p>child</p>"></iframe>`, true, 0},
		{`<audio><iframe id=f src=child.html></iframe></audio>`, true, 1},
		{`<video><iframe id=f src=child.html></iframe></video>`, true, 1},
		{`<object id=f hidden data=child.html></object>`, false, 0},
		{`<div hidden><object id=f data=child.html></object></div>`, false, 0},
	} {
		doc, err := html.Parse(`<!doctype html><body>` + tc.markup + `</body>`)
		if err != nil {
			t.Fatal(err)
		}
		fetches := 0
		layoutPass := func() *html.Document {
			e := NewLayoutEngine(400, 400)
			e.SetDocumentFetcher(func(string) (string, string, error) {
				fetches++
				return `<p>child</p>`, "", nil
			})
			e.Layout(doc)
			return doc.Root.ElementByID("f").NestedDocument
		}
		first, second := layoutPass(), layoutPass()
		if (first != nil) != tc.loads || second != first || fetches != tc.fetches {
			t.Errorf("%s: loaded %v, kept %v, %d fetches; want %v, true, %d",
				tc.markup, first != nil, second == first, fetches, tc.loads, tc.fetches)
		}
	}
}

// The frames in a frame's document load too when nothing in it has a box: the
// frame has none, or the document's root has none.
func TestFrameOwner_LoadsInDocumentWithoutBox(t *testing.T) {
	const frames = `<iframe id=inner src=inner.html></iframe><object id=o data=inner.html></object>`
	for _, tc := range []struct{ attribute, outer string }{
		{"hidden", frames},
		{"", `<html hidden><body>` + frames},
	} {
		doc, err := html.Parse(`<!doctype html><body><iframe id=f src=outer.html ` + tc.attribute + `></iframe></body>`)
		if err != nil {
			t.Fatal(err)
		}
		e := NewLayoutEngine(400, 400)
		e.SetDocumentFetcher(func(uri string) (string, string, error) {
			if uri == "outer.html" {
				return tc.outer, "", nil
			}
			return `<p>inner</p>`, "", nil
		})
		e.Layout(doc)
		outer := doc.Root.ElementByID("f").NestedDocument
		if outer == nil {
			t.Fatalf("<iframe %s>: no content document", tc.attribute)
		}
		if outer.Root.ElementByID("inner").NestedDocument == nil {
			t.Errorf("<iframe %s> of %s: the <iframe> in it has no content document", tc.attribute, tc.outer)
		}
		if outer.Root.ElementByID("o").NestedDocument != nil {
			t.Errorf("<iframe %s> of %s: the <object> in it, which has no box, has a content document", tc.attribute, tc.outer)
		}
	}
}

// Script reads computed styles in a frame's document whether or not the frame
// has a box (Chrome 159).
func TestFrameOwner_StylesDocumentWithoutBox(t *testing.T) {
	const child = `<style>p { color: rgb(1, 2, 3) }</style><p id=p>child</p>`
	for _, outer := range []string{
		`<iframe id=f hidden src=child.html></iframe>`,
		`<iframe id=f style="display:none" src=child.html></iframe>`,
		`<iframe id=f hidden src=outer.html></iframe>`,
	} {
		doc, err := html.Parse(`<!doctype html><body>` + outer + `</body>`)
		if err != nil {
			t.Fatal(err)
		}
		e := NewLayoutEngine(400, 400)
		e.SetDocumentFetcher(func(uri string) (string, string, error) {
			if uri == "outer.html" {
				return `<iframe id=f src=child.html></iframe>`, "", nil
			}
			return child, "", nil
		})
		e.Layout(doc)
		frame := doc.Root.ElementByID("f").NestedDocument
		if inner := frame.Root.ElementByID("f"); inner != nil {
			frame = inner.NestedDocument
		}
		p := frame.Root.ElementByID("p")
		style := e.ComputedStyles()[p]
		if style == nil {
			t.Errorf("%s: the <p> in the frame has no computed style", outer)
			continue
		}
		if color, _ := style.Get("color"); color != "rgb(1, 2, 3)" || style.GetDisplay() != css.DisplayBlock {
			t.Errorf("%s: the <p> in the frame has color %q, display %v; want rgb(1, 2, 3), block", outer, color, style.GetDisplay())
		}
		if p.ComputedStyle != nil || p.HasDisplayedStyle {
			t.Errorf("%s: the <p> in the frame keeps a displayed style", outer)
		}
	}
}

// The viewport of a frame with no box is empty, and taking the root's
// scrollbars off it for the viewport units leaves it empty
// (LayoutView::SubtractUnconditionalScrollbarsFromViewportUnits,
// core/layout/layout_view.cc:939-950 @
// feb46ee808abee961e9321277b70b55697d3f8ad). Chrome 159 reads 0px of both.
func TestFrameOwner_ViewportUnitsWithoutBox(t *testing.T) {
	doc, err := html.Parse(`<!doctype html><body><iframe id=f hidden src=child.html></iframe></body>`)
	if err != nil {
		t.Fatal(err)
	}
	e := NewLayoutEngine(400, 400)
	e.SetDocumentFetcher(func(string) (string, string, error) {
		return `<!doctype html><style>html { overflow: scroll } body { font-size: 20px }
			#w { font-size: 10vw } #h { font-size: 10vh }</style><p id=w>w</p><p id=h>h</p>`, "", nil
	})
	e.Layout(doc)
	frame := doc.Root.ElementByID("f").NestedDocument
	for _, id := range []string{"w", "h"} {
		if size := e.ComputedStyles()[frame.Root.ElementByID(id)].GetFontSize(); size != 0 {
			t.Errorf("#%s: font size %v, want 0", id, size)
		}
	}
}
