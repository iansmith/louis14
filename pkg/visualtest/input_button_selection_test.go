package visualtest

import "testing"

// TestSelectionLineBreakBeforeInputButton: the selected line break of the text
// before an input button is painted when the selection goes on past the button
// or ends with it, as in Chrome 159.
func TestSelectionLineBreakBeforeInputButton(t *testing.T) {
	const after = `<p>two</p>`
	for _, tc := range []struct {
		name, after, start, end string
		painted                 bool
	}{
		{"to the end of the text before", after, "a, 0", "a, 3", false},
		{"to before the button", after, "a, 0", "d, 1", false},
		{"to after the button", after, "a, 0", "d, 2", true},
		{"into the text after", after, "a, 0", "b, 2", true},
		{"all", after, "d, 0", "d, 3", true},
		{"all, the button last", "", "d, 0", "d, 2", true},
		{"from the container to the end of the text before, the button last", "", "d, 0", "a, 3", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img := renderWithBase(t, "", 200, 100, `<!DOCTYPE html><style>
				body { margin: 10px; font: 20px/1 Ahem } p { margin: 0 }
				::selection { background: lime; color: blue }
				</style><div id=d><p>one</p><input type=submit>`+tc.after+`</div><script>
				var d = document.getElementById("d"), a = d.firstChild.firstChild, b = d.lastChild.firstChild;
				var r = document.createRange(); r.setStart(`+tc.start+`); r.setEnd(`+tc.end+`);
				getSelection().addRange(r)</script>`)
			want := topLayerWhite
			if tc.painted {
				want = topLayerGreen
			}
			// "one" ends at x=70, its line break after that.
			assertPixel(t, img, 80, 20, want, "line break")
		})
	}
}
