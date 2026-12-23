package css

import (
	"testing"

	"louis14/pkg/html"
)

// A page with no script has its radio groups resolved by the parser: the last
// checked radio of a group is the only one :checked matches.
func TestCheckedMatchesLastParsedRadio(t *testing.T) {
	doc, err := html.Parse(`<input id="a" type="radio" name="n" checked><input id="b" type="radio" name="n" checked>`)
	if err != nil {
		t.Fatal(err)
	}
	checked := ParseSelector("input:checked")
	for id, want := range map[string]bool{"a": false, "b": true} {
		if got := MatchesSelector(doc.Root.ElementByID(id), checked); got != want {
			t.Errorf("#%s matches input:checked = %v, want %v", id, got, want)
		}
	}
}
