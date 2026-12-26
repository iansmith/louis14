package css

import "testing"

// The UA style sheet gives <col> and <colgroup> the column displays
// (core/html/resources/html.css:283, :287 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which an author's display and
// blockification replace.
func TestTableColumnElementsComputedDisplay(t *testing.T) {
	styles := cascadeHTML(t, `<!DOCTYPE html>
<table><col id="col"><colgroup id="colgroup"></colgroup></table>
<table><col id="author" style="display: block"><col id="float" style="float: left">
<colgroup id="absolute" style="position: absolute"></colgroup></table>
`, nil)
	for _, c := range []struct {
		id   string
		want DisplayType
	}{
		{"col", DisplayTableColumn},
		{"colgroup", DisplayTableColumnGroup},
		{"author", DisplayBlock},
		{"float", DisplayBlock},
		{"absolute", DisplayBlock},
	} {
		if got := styleByID(t, styles, c.id).GetDisplay(); got != c.want {
			t.Errorf("#%s display %q, want %q", c.id, got, c.want)
		}
	}
}
