package js

import "testing"

// iframeScript defines iframe(attrs, sheet), which replaces the content of
// iframePage's #box with sheet and an <iframe id=t attrs> and returns the
// frame.
const iframeScript = checkAndThrowsScript + `
var box = document.getElementById("box");
function iframe(attrs, sheet) {
	box.innerHTML = (sheet ? "<style>" + sheet + "</style>" : "") + "<iframe id=t " + attrs + "></iframe>";
	return document.getElementById("t");
}
`

const iframePage = `<!DOCTYPE html><div id="box" style="width:400px;height:300px"></div>`

// The box of an <iframe>: the user agent's `border: 2px inset` (core/html/
// resources/html.css, iframe) and the presentation attributes
// (HTMLIFrameElement::CollectStyleForPresentationAttribute, core/html/
// html_iframe_element.cc:182 @ feb46ee808abee961e9321277b70b55697d3f8ad).
// A frameborder that is zero as a loose integer, or is none, takes the border
// away. Every expected value was read from Chrome 159: "offsetWidth
// offsetHeight float vertical-align border-top-width border-left-width
// border-top-style".
func TestIframePresentationAttributes(t *testing.T) {
	runWithLayout(t, iframePage, iframeScript+`
	function expect(attrs, want, sheet) {
		var t = iframe(attrs, sheet), s = getComputedStyle(t);
		// getComputedStyle gives "" for a float and a vertical-align nothing
		// declares, where Chrome gives the initial values.
		check([t.offsetWidth, t.offsetHeight, s.float || "none", s.verticalAlign || "baseline",
			s.borderTopWidth, s.borderLeftWidth, s.borderTopStyle].join(" "),
			want, "<iframe " + attrs + ">" + (sheet || ""));
	}
	var bordered = "304 154 none baseline 2px 2px inset";
	var borderless = "300 150 none baseline 0px 0px inset";
	expect("", bordered);
	expect("width=100 height=100", "104 104 none baseline 2px 2px inset");
	expect("width=0 height=0", "4 4 none baseline 2px 2px inset");
	expect("width=50% height=50%", "204 154 none baseline 2px 2px inset");
	expect("width=abc height=-5", bordered);
	expect("width=100abc height=40", "104 44 none baseline 2px 2px inset");
	["", "0", "no", "yes", "-0", "0x1", " 0 ", "99999999999", "0.5"].forEach(function (value) {
		expect('frameborder="' + value + '"', borderless);
	});
	["1", " 1", "+1", "1abc", "-1", "2.5"].forEach(function (value) {
		expect('frameborder="' + value + '"', bordered);
	});
	expect("align=left", "304 154 left top 2px 2px inset");
	expect("align=middle", "304 154 none -webkit-baseline-middle 2px 2px inset");
	expect("width=100 height=100", "204 54 none baseline 2px 2px inset", "#t{width:200px;height:50px}");
	expect("frameborder=0", "310 160 none baseline 5px 5px solid", "#t{border:5px solid}");
	expect("align=left", "304 154 right sub 2px 2px inset", "#t{float:right;vertical-align:sub}");
	`)
}

// width, height, align and frameBorder reflect the attributes as strings
// (core/html/html_iframe_element.idl @
// feb46ee808abee961e9321277b70b55697d3f8ad). Every expected value was read
// from Chrome 159.
func TestIframeReflectedAttributes(t *testing.T) {
	runWithLayout(t, iframePage, iframeScript+`
	var t = iframe("");
	var names = ["width", "height", "align", "frameBorder"];
	var unset = '""/null ""/null ""/null ""/null 304x154';
	function reflected() {
		return names.map(function (name) {
			return JSON.stringify(t[name]) + "/" + JSON.stringify(t.getAttribute(name.toLowerCase()));
		}).join(" ") + " " + t.offsetWidth + "x" + t.offsetHeight;
	}
	names.forEach(function (name) {
		check(name in t, true, name + " in an iframe");
	});
	check(reflected(), unset, "unset");
	t.width = "100"; t.height = 50; t.align = "left"; t.frameBorder = "0";
	check(reflected(), '"100"/"100" "50"/"50" "left"/"left" "0"/"0" 100x50', "set");
	check(getComputedStyle(t).float, "left", "float");
	t.width = null; t.height = undefined; t.align = null; t.frameBorder = null;
	check(reflected(), '"null"/"null" "undefined"/"undefined" "null"/"null" "null"/"null" 300x150', "null");
	names.forEach(function (name) { t.removeAttribute(name.toLowerCase()); });
	check(reflected(), unset, "removed");

	var span = document.createElement("span");
	names.forEach(function (name) {
		check(span[name], undefined, "span." + name);
	});
	`)
}

// srcdoc reflects its attribute (core/html/html_iframe_element.idl:28 @
// feb46ee808abee961e9321277b70b55697d3f8ad), on an iframe alone. Every
// expected value was read from Chrome 159.
func TestIframeSrcdoc(t *testing.T) {
	runWithLayout(t, iframePage, iframeScript+`
	var t = iframe("");
	check("srcdoc" in t, true, "srcdoc in an iframe");
	check(JSON.stringify(t.srcdoc) + t.getAttribute("srcdoc"), '""null', "unset");
	t.srcdoc = "<p>a & b";
	check(t.srcdoc + t.getAttribute("srcdoc"), "<p>a & b<p>a & b", "set");
	t.setAttribute("srcdoc", "c");
	check(t.srcdoc, "c", "attribute set");
	t.srcdoc = null;
	check(t.srcdoc + t.getAttribute("srcdoc"), "nullnull", "null");
	var span = document.createElement("span");
	check("srcdoc" in span, false, "srcdoc in a span");
	span.srcdoc = 1;
	check(span.srcdoc + " " + span.hasAttribute("srcdoc"), "1 false", "span.srcdoc");
	`)
}

// A new width or height lays the frame's document out again
// (css-sizing/dynamic-available-size-iframe). Every expected value was read
// from Chrome 159.
func TestIframeWidthResizesDocument(t *testing.T) {
	doc, _ := runPageWithFrames(t, `<!DOCTYPE html>
<iframe id="frame" src="child.html" width="200" height="100" style="border:none"></iframe>
<body onload='
var frame = document.getElementById("frame"), child = frame.contentDocument;
function sizes() {
	return [child.documentElement.clientWidth, child.documentElement.clientHeight,
		child.getElementById("c").offsetWidth].join(" ");
}
var before = sizes();
frame.width = "100";
document.body.setAttribute("data-sizes", before + " / " + sizes());
'>`,
		map[string]string{"child.html": `<!DOCTYPE html>
<body style="margin:0"><div id="c" style="height:10px"></div>`})
	expectBodyAttr(t, doc, "data-sizes", "200 100 200 / 100 100 100")
}
