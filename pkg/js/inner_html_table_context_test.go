package js

import "testing"

// innerHTML parses in the insertion mode of the element it is set on
// (ParseHTMLFragment, core/html/parser/fragment_parser.cc:242 @
// feb46ee808abee961e9321277b70b55697d3f8ad). The expected strings are Chrome
// 159's.
func TestInnerHTMLTableTagsInContext(t *testing.T) {
	runDatasetScript(t, `<body><div id="host"></div>`, checkAndThrowsScript+`
		[
			["div", "<tr><td>a</td></tr>", "a"],
			["div", "a</br>b", "a<br>b"],
			["table", "<tr><td>a", "<tbody><tr><td>a</td></tr></tbody>"],
			["tbody", "<td>a", "<tr><td>a</td></tr>"],
			["tr", "<td>a<tr><td>b", "<td>a</td><td>b</td>"],
			["colgroup", "<col><div>x</div>", "<col>"],
			["template", "<tr><td>a", "<tr><td>a</td></tr>"],
		].forEach(function(row) {
			var e = document.createElement(row[0]);
			e.innerHTML = row[1];
			check(e.innerHTML, row[2], row[1] + " in " + row[0]);
		});
		var host = document.getElementById("host");
		host.attachShadow({mode: "open"}).innerHTML = "<tr>a</tr>";
		check(host.shadowRoot.innerHTML, "a", "shadow root");
	`)
}
