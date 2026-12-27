package layout

import (
	"math"
	"testing"
)

// LOU-1555: the <hr> element. Every expected number below was measured in
// Chrome 159 on the same markup. The rules are the user-agent sheet's
// (core/html/resources/html.css:129-139 @
// feb46ee808abee961e9321277b70b55697d3f8ad) and the presentational
// attributes of HTMLHRElement::CollectStyleForPresentationAttribute
// (core/html/html_hr_element.cc:47-121, same SHA).

// layoutHRCase lays out body in a 400px flow root and returns its box and
// the box of the #t it contains.
func layoutHRCase(t *testing.T, doctype, body string) (container, hr *Box) {
	t.Helper()
	root := layoutRootTestHTML(t, doctype+`<html><head><style>body{margin:8px;font:16px/20px monospace}</style></head><body>`+
		`<div id="case" style="width:400px;position:relative;display:flow-root">`+body+`</div></body></html>`)
	return mustFindBox(t, root, "case"), mustFindBox(t, root, "t")
}

func nearPx(a, b float64) bool { return math.Abs(a-b) < 0.02 }

// wantHRRect checks hr's border box relative to container's.
func wantHRRect(t *testing.T, container, hr *Box, want fragRect) {
	t.Helper()
	got := fragRect{hr.X - container.X, hr.Y - container.Y, hr.Width, hr.Height}
	if !nearPx(got.x, want.x) || !nearPx(got.y, want.y) || !nearPx(got.w, want.w) || !nearPx(got.h, want.h) {
		t.Errorf("border box = %+v, want %+v", got, want)
	}
}

// In standards and in quirks mode alike (quirks.css has no rule for hr).
func TestHRElement_Geometry(t *testing.T) {
	const float100 = `<div style="float:left;width:100px;height:50px"></div>`
	cases := []struct {
		name, body string
		want       fragRect
		// height is that of the container, unchecked when zero.
		height float64
	}{
		{"block", `<hr id=t>`, fragRect{0, 8, 400, 2}, 18},
		{"flex row", `<div style="display:flex;width:400px;height:40px"><hr id=t></div>`, fragRect{199, 8, 2, 24}, 40},
		{"flex column", `<div style="display:flex;flex-direction:column;width:400px"><hr id=t></div>`, fragRect{199, 8, 2, 2}, 18},
		{"grid", `<div style="display:grid;width:400px;height:40px"><hr id=t></div>`, fragRect{199, 8, 2, 24}, 40},
		{"next to a float", `<div style="width:400px;height:60px">` + float100 + `<hr id=t></div>`, fragRect{100, 8, 300, 2}, 68},
		{"too wide for the space next to a float", `<div style="width:400px;height:60px">` + float100 + `<hr id=t width=350></div>`, fragRect{24, 50, 352, 2}, 60},
		{"zero-width container", `<div style="width:0;height:30px"><hr id=t></div>`, fragRect{0, 8, 2, 2}, 38},
		{"zero-width inline-block", `<div style="display:inline-block;width:0;height:30px"><hr id=t></div>`, fragRect{0, 8, 2, 2}, 0},
		{"shrink-to-fit", `<div style="display:inline-block"><hr id=t></div>`, fragRect{0, 8, 2, 2}, 0},
		{"stretched by a sibling", `<div style="float:left"><hr id=t><div style="width:120px;height:1px"></div></div>`, fragRect{0, 8, 120, 2}, 19},
		{"vertical-rl", `<div style="writing-mode:vertical-rl;width:200px;height:200px"><hr id=t></div>`, fragRect{190, 0, 2, 200}, 200},

		// Author declarations override single sides of the user-agent border.
		{"solid top border", `<hr id=t style="border-top:3px solid red">`, fragRect{0, 8, 400, 4}, 20},
		{"no bottom border", `<hr id=t style="border-bottom:none">`, fragRect{0, 8, 400, 1}, 17},
		{"only a top border", `<hr id=t style="border:0;border-top:1px solid">`, fragRect{0, 8, 400, 1}, 17},
		{"wide left border", `<hr id=t style="border-left-width:10px">`, fragRect{0, 8, 400, 2}, 18},
		{"reverted border", `<hr id=t style="border:none;border:revert">`, fragRect{0, 8, 400, 2}, 18},

		// The width attribute, centred by the auto margins.
		{"width in pixels", `<hr id=t width=100>`, fragRect{149, 8, 102, 2}, 0},
		{"width in percent", `<hr id=t width="50%">`, fragRect{99, 8, 202, 2}, 0},
		{"width with a space and a unit", `<hr id=t width=" 30px">`, fragRect{184, 8, 32, 2}, 0},
		{"unparsable width", `<hr id=t width="abc">`, fragRect{0, 8, 400, 2}, 0},
		{"relative width", `<hr id=t width="2*">`, fragRect{0, 8, 400, 2}, 0},

		// The size attribute: up to 1 it removes the bottom border, above
		// that it is the border box's height.
		{"size 0", `<hr id=t size=0>`, fragRect{0, 8, 400, 1}, 17},
		{"size 1", `<hr id=t size=1>`, fragRect{0, 8, 400, 1}, 17},
		{"size 2", `<hr id=t size=2>`, fragRect{0, 8, 400, 2}, 18},
		{"size 5", `<hr id=t size=5>`, fragRect{0, 8, 400, 5}, 21},
		{"negative size", `<hr id=t size=-3>`, fragRect{0, 8, 400, 1}, 17},
		{"unparsable size", `<hr id=t size=abc>`, fragRect{0, 8, 400, 1}, 17},
		{"empty size", `<hr id=t size="">`, fragRect{0, 8, 400, 1}, 17},
		{"size with a space and a unit", `<hr id=t size=" 7px">`, fragRect{0, 8, 400, 7}, 23},
		{"size with a fraction", `<hr id=t size="4.9">`, fragRect{0, 8, 400, 4}, 20},
		{"size after a vertical tab", `<hr id=t size="&#11;7">`, fragRect{0, 8, 400, 7}, 23},
		{"noshade keeps the size rule", `<hr id=t noshade size=5>`, fragRect{0, 8, 400, 5}, 21},
		{"color keeps the size and width rules", `<hr id=t color=red size=10 width=80>`, fragRect{159, 8, 82, 10}, 26},

		// The align attribute keeps one auto margin, or both.
		{"align left", `<hr id=t width=100 align=left>`, fragRect{0, 8, 102, 2}, 0},
		{"align LEFT", `<hr id=t width=100 align=LEFT>`, fragRect{0, 8, 102, 2}, 0},
		{"align right", `<hr id=t width=100 align=right>`, fragRect{298, 8, 102, 2}, 0},
		{"align center", `<hr id=t width=100 align=CENTER>`, fragRect{149, 8, 102, 2}, 0},
		{"align justify", `<hr id=t width=100 align=justify>`, fragRect{149, 8, 102, 2}, 0},
		{"align unknown", `<hr id=t width=100 align=foo>`, fragRect{149, 8, 102, 2}, 0},
		{"align empty", `<hr id=t width=100 align="">`, fragRect{149, 8, 102, 2}, 0},
		{"align left, rtl", `<div dir=rtl><hr id=t width=100 align=left></div>`, fragRect{0, 8, 102, 2}, 0},
		{"align right, rtl", `<div dir=rtl><hr id=t width=100 align=right></div>`, fragRect{298, 8, 102, 2}, 0},
		{"align under a physical author margin", `<hr id=t width=100 align=left style="margin-left:30px">`, fragRect{30, 8, 102, 2}, 0},
		{"align under a logical author margin", `<hr id=t width=100 align=left style="margin-inline-start:30px">`, fragRect{30, 8, 102, 2}, 0},
		{"align left, vertical-rl", `<div style="writing-mode:vertical-rl;width:200px;height:200px"><hr id=t align=left></div>`, fragRect{198, 0, 2, 200}, 200},
	}
	for _, mode := range []struct{ name, doctype string }{{"standards", "<!DOCTYPE html>"}, {"quirks", ""}} {
		for _, tc := range cases {
			t.Run(mode.name+"/"+tc.name, func(t *testing.T) {
				container, hr := layoutHRCase(t, mode.doctype, tc.body)
				wantHRRect(t, container, hr, tc.want)
				if tc.height != 0 && !nearPx(container.Height, tc.height) {
					t.Errorf("container height = %v, want %v", container.Height, tc.height)
				}
			})
		}
	}
}

// In a list box the hr is a separator without a border and with a margin at
// its block start only (html.css:1332-1336 @
// feb46ee808abee961e9321277b70b55697d3f8ad); its font there is 13.333px.
func TestHRElement_InListBox(t *testing.T) {
	_, hr := layoutHRCase(t, "<!DOCTYPE html>", `<select size=4 style="width:100px"><option>a</option><hr id=t><option>b</option></select>`)
	if top, bottom := hr.Margin.Top, hr.Margin.Bottom; !nearPx(top, 6.667) || bottom != 0 {
		t.Errorf("block margins = %v %v, want 6.667 0", top, bottom)
	}
	if hr.Border.Top != 0 || hr.Border.Bottom != 0 || hr.Border.Left != 0 || hr.Border.Right != 0 || hr.Height != 0 {
		t.Errorf("border = %+v, height = %v, want no border and no height", hr.Border, hr.Height)
	}
}
