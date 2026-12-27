package visualtest

import "testing"

// Each page must paint what its reference does, as in Chrome 159: the elements
// that get no box leave no mark and do not take the first formatted line.
func TestRender_HiddenElements(t *testing.T) {
	const style = `<!DOCTYPE html><style>body { margin: 0; font: 20px/1 Ahem }</style>`
	indented := func(before string) string {
		return `<div style="text-indent:40px">` + before + `tt<div>d</div></div>`
	}
	type renderCase struct{ name, page, ref string }
	cases := []renderCase{
		{"elements alone", `<div hidden>hh</div><datalist><option>dd</option></datalist><noembed>ee</noembed><noframes>ff</noframes><template><p>tt</p></template><area><param><source><track><p>end</p>`, `<p>end</p>`},
		{"hidden on the line", `aa<span hidden>bb</span><br hidden><img hidden width=10 height=10><input hidden><button hidden>x</button><textarea hidden></textarea><select hidden><option>o</select>cc`, `aacc`},
		{"hidden boxes", `<ul><li>a<li hidden>b<li>c</ul><table><tr hidden><td>r<tr><td>s</table><iframe hidden></iframe><canvas hidden></canvas><video hidden></video><hr hidden>`, `<ul><li>a<li>c</ul><table><tr><td>s</table>`},
		{"hidden body", `<body hidden>xx</body>`, ``},
		{"author display", `<div hidden style="display:block">x</div>y`, `<div>x</div>y`},
		{"set by script", `<div id=a>x</div>y<script>document.getElementById("a").setAttribute("hidden", "")</script>`, `y`},
		{"removed by script", `<div id=a hidden>x</div>y<script>document.getElementById("a").removeAttribute("hidden")</script>`, `<div>x</div>y`},
		{"table text-indent", `<div style="text-indent:40px"><table><tr><td>x</table></div>`, `<div><table><tr><td>x</table></div>`},
	}
	for _, before := range []string{"<template></template>", "<datalist></datalist>", "<param></param>", "<area></area>", "<map></map>",
		"<source></source>", "<track></track>", "<noembed></noembed>", "<noframes></noframes>", "<div hidden></div>"} {
		cases = append(cases, renderCase{"first line after " + before, indented(before), indented("")})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := renderRGBASize(t, style+tc.page, "", 300, 200)
			want := renderRGBASize(t, style+tc.ref, "", 300, 200)
			if !samePixels(got, want) {
				t.Errorf("%s does not paint as %s", tc.page, tc.ref)
			}
		})
	}
}
