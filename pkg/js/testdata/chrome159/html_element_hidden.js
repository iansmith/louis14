// HTMLElement.hidden: what it reads, what setting it makes of the attribute,
// and whether the element has a box then.
var host = document.createElement("div");
document.body.appendChild(host);
function make() {
	var e = document.createElement("div");
	e.textContent = "text";
	host.appendChild(e);
	return e;
}
function describe(v) { return typeof v + " " + String(v); }
function attribute(e) { return JSON.stringify(e.getAttribute("hidden")); }
function hasBox(e) { return e.offsetHeight > 0; }

var e = make();
var keys = [];
for (var key in e) keys.push(key);
log("in " + ("hidden" in e) + " " + (keys.indexOf("hidden") >= 0) + ", initially " + describe(e.hidden));

["", "UNTIL-Found", "nonsense", "false"].forEach(function (value) {
	e.setAttribute("hidden", value);
	log("attribute " + attribute(e) + " reads " + describe(e.hidden));
});

[
	["true", true], ["false", false], ["null", null], ["undefined", undefined],
	["the empty string", ""], ["until-found", "until-found"], ["UNTIL-Found", "UNTIL-Found"],
	["hidden", "hidden"], ["'false'", "false"], ["'0'", "0"],
	["0", 0], ["-0", -0], ["1", 1], ["-1", -1], ["NaN", NaN], ["Infinity", Infinity],
	["an object", {}], ["new Boolean(false)", new Boolean(false)], ["new Number(0)", new Number(0)],
	["an array", []],
	["an object named until-found", { toString: function () { return "until-found"; } }]
].forEach(function (c) {
	// Over an attribute, and over none.
	[true, false].forEach(function (had) {
		if (had) e.setAttribute("hidden", "was");
		else e.removeAttribute("hidden");
		e.hidden = c[1];
		log(c[0] + (had ? " over an attribute: " : " over none: ") + attribute(e) + " " +
			describe(e.hidden) + " " + getComputedStyle(e).display);
	});
});

[["http://www.w3.org/2000/svg", "svg"], ["http://www.w3.org/1998/Math/MathML", "math"], ["urn:other", "div"]].forEach(function (c) {
	var other = document.createElementNS(c[0], c[1]);
	host.appendChild(other);
	var before = ("hidden" in other) + " " + describe(other.hidden);
	other.hidden = true;
	log(c[0] + ": " + before + ", set " + attribute(other) + " " + describe(other.hidden));
});

var shown = make(), gone = make();
shown.setAttribute("hidden", "");
log("boxes " + hasBox(shown) + " " + hasBox(gone));
shown.hidden = false;
gone.hidden = true;
log("swapped " + hasBox(shown) + " " + hasBox(gone));
setTimeout(function () {
	shown.hidden = true;
	gone.hidden = false;
	log("swapped back in a timeout " + hasBox(shown) + " " + hasBox(gone));
	setTimeout(function () {
		shown.hidden = false;
		gone.hidden = true;
		log("swapped again in a later timeout " + hasBox(shown) + " " + hasBox(gone));
	}, 10);
}, 0);
