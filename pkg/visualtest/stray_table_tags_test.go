package visualtest

import "testing"

// A start tag that makes no element makes no box: text beside a stray table
// tag stays in the block it is in (HTMLTreeBuilder::ProcessStartTagForInBody,
// core/html/parser/html_tree_builder.cc:1199-1213 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func TestStrayTableTagsMakeNoBoxes(t *testing.T) {
	const doc = `<!DOCTYPE html><body style="margin: 0; text-indent: 20px">`
	for _, tc := range []struct{ name, body, want string }{
		{"text after a row", `<tr></tr>text<div>b</div>`, `text<div>b</div>`},
		{"text after a column group", `<colgroup></colgroup>text<div>b</div>`, `text<div>b</div>`},
		{"text around a cell", `a<td>b</td>c`, `abc`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !sameRender(t, doc+tc.body, doc+tc.want) {
				t.Errorf("%s renders differently from %s", tc.body, tc.want)
			}
		})
	}
}
