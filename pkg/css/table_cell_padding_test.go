package css

import "testing"

// A table cell takes its padding from its table as a presentational hint:
// the cellpadding attribute, else 1px; cellpadding=0 gives none, and a
// declared padding wins. Mirrors HTMLTableCellElement::
// AdditionalPresentationAttributeStyle (html_table_cell_element.cc:126-130)
// returning HTMLTableElement::CreateSharedCellStyle's padding
// (html_table_element.cc:589-592), with padding_ 1 by default (:64) and
// parsed from cellpadding (:457-464 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestTableCellPaddingFromTable(t *testing.T) {
	for _, tc := range []struct {
		name, html string
		want       float64
	}{
		{"default", `<table><tr><td id="t">x</td></tr></table>`, 1},
		{"th", `<table><tr><th id="t">x</th></tr></table>`, 1},
		{"cellpadding", `<table cellpadding="10"><tr><td id="t">x</td></tr></table>`, 10},
		{"cellpadding zero", `<table cellpadding="0"><tr><td id="t">x</td></tr></table>`, 0},
		{"cellpadding empty", `<table cellpadding=""><tr><td id="t">x</td></tr></table>`, 1},
		{"cellpadding negative", `<table cellpadding="-3"><tr><td id="t">x</td></tr></table>`, 0},
		{"cellpadding with a unit", `<table cellpadding="7px"><tr><td id="t">x</td></tr></table>`, 7},
		// StringToIntLoose parses a signed 32-bit int: past it the value
		// does not parse.
		{"cellpadding above int32", `<table cellpadding="3000000000"><tr><td id="t">x</td></tr></table>`, 0},
		{"cellpadding above 65535", `<table cellpadding="70000"><tr><td id="t">x</td></tr></table>`, 65535},
		{"cellpadding not a number", `<table cellpadding="x"><tr><td id="t">x</td></tr></table>`, 0},
		{"nearest table", `<table cellpadding="10"><tr><td><table><tr><td id="t">x</td></tr></table></td></tr></table>`, 1},
		{"declared padding wins", `<style>td { padding: 5px }</style><table cellpadding="10"><tr><td id="t">x</td></tr></table>`, 5},
		{"display: table-cell is not a cell element", `<div style="display:table"><div id="t" style="display:table-cell">x</div></div>`, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := styleByID(t, cascadeHTML(t, `<!DOCTYPE html>`+tc.html, nil), "t")
			for _, side := range physicalSides {
				if got := s.getLengthOrZero("padding-" + side); got != tc.want {
					t.Errorf("padding-%s = %v, want %v", side, got, tc.want)
				}
			}
		})
	}
}
