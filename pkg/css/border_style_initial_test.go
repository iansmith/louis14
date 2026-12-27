package css

import "testing"

// TestBorderStyleInitialNone: border-style's initial value is none
// (css_properties.json5:2820 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// so a border width with no border-style computes to a used width of 0
// (ComputedStyle::BorderWidth, computed_style.h:585-590 @ same SHA).
// WPT css-backgrounds/border-image-slice-003.
func TestBorderStyleInitialNone(t *testing.T) {
	s := ParseInlineStyle("border-width: 50px; border-color: red", nil)
	if bs := s.GetBorderStyle(); bs.Top != BorderStyleNone || bs.Left != BorderStyleNone {
		t.Errorf("unset border-style = %+v, want none on every side", bs)
	}
	if bw := s.GetBorderWidth(); bw != (BoxEdge{}) {
		t.Errorf("border-width:50px with no border-style used width = %+v, want 0", bw)
	}
}

// TestBorderWidthInitialMedium: border-*-width's initial value is medium
// (3px; css_properties.json5:2841 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b),
// used whenever the style is visible.
func TestBorderWidthInitialMedium(t *testing.T) {
	s := ParseInlineStyle("border-style: solid", nil)
	if bw := s.GetBorderWidth(); bw != (BoxEdge{Top: 3, Right: 3, Bottom: 3, Left: 3}) {
		t.Errorf("border-style:solid with no border-width = %+v, want 3px (medium) per side", bw)
	}
}

// TestBorderStyleHiddenZeroWidth: hidden, like none, gives a used width of 0
// (computed_style.h:586 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and is
// a <line-style> in the border shorthands, not a color.
func TestBorderStyleHiddenZeroWidth(t *testing.T) {
	for _, decl := range []string{
		"border-style: hidden; border-width: 5px",
		"border: 5px hidden red",
		"border-top: 5px hidden red; border-right: 5px hidden red; border-bottom: 5px hidden red; border-left: 5px hidden red",
	} {
		s := ParseInlineStyle(decl, nil)
		if bs := s.GetBorderStyle(); bs.Top != BorderStyleHidden {
			t.Errorf("%q: border-top-style = %q, want hidden", decl, bs.Top)
		}
		if bw := s.GetBorderWidth(); bw != (BoxEdge{}) {
			t.Errorf("%q: used border width = %+v, want 0", decl, bw)
		}
		if decl != "border-style: hidden; border-width: 5px" {
			if c, _ := s.Get("border-top-color"); c != "red" {
				t.Errorf("%q: border-top-color = %q, want red", decl, c)
			}
		}
	}
}

// TestBorderInitialKeyword: the initial keyword means the initial values
// (style none, width medium), the same as an unset longhand.
func TestBorderInitialKeyword(t *testing.T) {
	if bw := ParseInlineStyle("border-width: 5px; border-style: initial", nil).GetBorderWidth(); bw != (BoxEdge{}) {
		t.Errorf("border-style:initial used width = %+v, want 0", bw)
	}
	if bw := ParseInlineStyle("border-style: solid; border-width: initial", nil).GetBorderWidth(); bw != (BoxEdge{Top: 3, Right: 3, Bottom: 3, Left: 3}) {
		t.Errorf("border-width:initial used width = %+v, want 3px (medium)", bw)
	}
}

// TestBorderStyleKeepsEveryKeyword: the computed border-style is the
// specified keyword, the three-dimensional ones included (EBorderStyle, the
// keywords of border-top-style, css_properties.json5:2815-2821 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestBorderStyleKeepsEveryKeyword(t *testing.T) {
	for _, style := range []string{"none", "hidden", "inset", "groove", "outset", "ridge", "dotted", "dashed", "solid", "double"} {
		want := BorderStyle(style)
		if bs := ParseInlineStyle("border-style: "+style, nil).GetBorderStyle(); bs != (BorderStyleEdge{want, want, want, want}) {
			t.Errorf("border-style:%s = %+v, want it on every side", style, bs)
		}
	}
}
