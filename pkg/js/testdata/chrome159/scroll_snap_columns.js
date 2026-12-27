// The columns of a multicol container as snap areas: ::column with a
// scroll-snap-align. Each case logs its name and the scroll offsets of c, or of
// another element, at each at().
const offsets = [];
const style = document.createElement("style"), host = document.createElement("div");
document.body.append(style, host);
const base = "body{margin:0} #c{width:100px;height:100px;overflow:hidden;position:relative} " +
	".m{columns:1;column-gap:0;column-fill:auto} .m>*{height:100px}";
function at(n = document.getElementById("c")) {
	offsets.push(n.scrollLeft + "," + n.scrollTop);
}
function test(name, css, html, run) {
	style.textContent = base + css;
	host.innerHTML = html;
	const ids = {};
	for (const e of host.querySelectorAll("[id]")) ids[e.id] = e;
	offsets.length = 0;
	try { run(ids); } catch (e) { offsets.push(String(e)); }
	log(name + ": " + offsets.join(" "));
}
// Scrolls n to each of the xs, or with y true to each of the ys.
function scrolls(n, values, y) {
	for (const v of values) { if (y) n.scrollTop = v; else n.scrollLeft = v; at(n); }
}
// Scrolls n to each of the points [x, y].
function jumps(n, points) {
	for (const [x, y] of points) { n.scrollTo(x, y); at(n); }
}

const snaps = "#c{scroll-snap-type:both mandatory} ";
const start = snaps + "#c::column{scroll-snap-align:start} ";
const divs = (n) => "<div></div>".repeat(n);
const multicol = (n) => "<div id=c class=m>" + divs(n) + "</div>";

test("columns of the scroller", start, multicol(4),
	({ c }) => { scrolls(c, [10,49,51,130,160,249,251,1000,0]); });

test("no alignment", snaps + "#c::column{color:red}", multicol(4),
	({ c }) => { scrolls(c, [10,130]); });

test("rule of a class", snaps + ".s::column{scroll-snap-align:start}", multicol(4),
	({ c }) => {
		scrolls(c, [30]);
		c.className = "m s"; at();
		scrolls(c, [130,160]);
		c.className = "m"; scrolls(c, [130]);
	});

test("rule of an ancestor", snaps + ".s .m::column{scroll-snap-align:start}", "<div id=p>" + multicol(4) + "</div>",
	({ c, p }) => { scrolls(c, [30]); p.className = "s"; at(); scrolls(c, [160]); });

test("universal rule", snaps + "::column{scroll-snap-align:start}", multicol(4),
	({ c }) => { scrolls(c, [30,160]); });

test("important and specificity", snaps + "#c::column{scroll-snap-align:center} .m::column{scroll-snap-align:start!important}",
	multicol(4), ({ c }) => { scrolls(c, [30,160]); });

test("alignment is not inherited", snaps + "#c{scroll-snap-align:start} #c::column{color:red}", multicol(4),
	({ c }) => { scrolls(c, [30]); });

test("inherit keyword", snaps + "#c{scroll-snap-align:start} #c::column{scroll-snap-align:inherit}", multicol(4),
	({ c }) => { scrolls(c, [30,60]); });

test("custom property", snaps + "#c{--a:start} #c::column{scroll-snap-align:var(--a)}", multicol(4),
	({ c }) => { scrolls(c, [30,60]); c.style.setProperty("--a", "none"); scrolls(c, [30]); });

test("gap", start + "#c{column-gap:20px}", multicol(4),
	({ c }) => { scrolls(c, [59,61,170,190,1000]); });

test("narrow columns", start + "#c{columns:2;column-gap:10px}", multicol(6),
	({ c }) => { scrolls(c, [20,30,80,90,170,1000]); });

test("end", snaps + "#c{columns:3;column-gap:20px} #c::column{scroll-snap-align:none end}", multicol(9),
	({ c }) => { scrolls(c, [10,30,50,77,100,130,170]); });

test("center and end", snaps + "#c{columns:3;column-gap:20px} #c::column{scroll-snap-align:none center}", multicol(9),
	({ c }) => {
		scrolls(c, [10,30,50,77,100]);
		style.textContent += "#c::column{scroll-snap-align:none end}"; at(); scrolls(c, [10,30,50,77,100]);
	});

test("block axis of a column", snaps + "#c{column-height:100px;column-wrap:wrap} #c::column{scroll-snap-align:start}", multicol(4),
	({ c }) => { scrolls(c, [30,60,140,170,1000], true); });

test("wrapped rows with a gap", start + "#c{columns:2;column-gap:10px;row-gap:30px;column-height:80px;column-wrap:wrap} .m>*{height:80px}", multicol(7),
	({ c }) => { scrolls(c, [30,60,100,180,1000], true); });

test("padding and border", start + "#c{padding:7px 11px 13px 17px;border:solid;border-width:1px 2px 3px 4px}", multicol(4),
	({ c }) => { scrolls(c, [10,60,130,160,1000]); });

test("scroll margin of a column", start + "#c::column{scroll-margin:0 5px 0 10px}", multicol(4),
	({ c }) => { scrolls(c, [10,60,130,160,1000]); });

test("scroll margin longhand and calc", start + "#c::column{scroll-margin-left:calc(1em + 4px);font-size:10px}", multicol(4),
	({ c }) => { scrolls(c, [10,60,130,160,1000]); });

test("scroll padding", start + "#c{scroll-padding:0 0 0 30px}", multicol(4),
	({ c }) => { scrolls(c, [10,60,130,160,1000]); });

test("scroll snap stop", start + "#c::column{scroll-snap-stop:always}", multicol(5),
	({ c }) => { c.scrollBy(300,0); at(); c.scrollBy(-190,0); at(); c.scrollTo(400,0); at(); });

test("right to left", start + "#c{direction:rtl}", multicol(4),
	({ c }) => { scrolls(c, [-10,-60,-130,-160,-1000]); });

test("right to left with padding", start + "#c{direction:rtl;padding:0 30px 0 10px;column-gap:20px}", multicol(4),
	({ c }) => { at(); scrolls(c, [-10,-60,-130,-160,-200,-1000]); });

test("right to left narrow columns", start + "#c{direction:rtl;columns:2;column-gap:10px}", multicol(6),
	({ c }) => { at(); scrolls(c, [-10,-40,-60,-100,-130,-160,-1000]); });

const vertical = (mode, more = "") => start + "#c{writing-mode:" + mode + ";" + more + "} .m>*{height:auto;width:100px}";
for (const mode of ["vertical-lr", "vertical-rl", "sideways-lr", "sideways-rl"]) {
	test(mode, vertical(mode), multicol(4), ({ c }) => {
		at(); scrolls(c, mode == "sideways-lr" ? [-30,-60,-160,-1000] : [30,60,160,1000], true);
	});
}
test("vertical-rl with padding", vertical("vertical-rl", "padding:5px 30px 10px 15px"), multicol(4),
	({ c }) => { at(); scrolls(c, [30,60,160,1000], true); });

test("vertical-rl wrapped rows", vertical("vertical-rl", "column-height:100px;column-wrap:wrap"), multicol(4),
	({ c }) => { at(); scrolls(c, [-30,-60,-160,-1000]); });

// The multicol container inside the scroller.
const inside = (css) => "#c{scroll-snap-type:both mandatory} #m::column{scroll-snap-align:start} #m{width:100px;height:100px} " + css;
const nested = (n, before = "") => "<div id=c>" + before + "<div id=m class=m>" + divs(n) + "</div></div>";
test("multicol in the scroller", inside(""), nested(4),
	({ c }) => { scrolls(c, [30,60,160,1000]); });
test("multicol at an offset", inside("#m{margin:40px 0 0 70px;border-left:5px solid;padding:3px} #b{height:300px;width:900px}"), nested(4, "<div id=b></div>"),
	({ c }) => { jumps(c, [[30,200],[150,0],[1000,1000]]); });
test("multicol of auto height", inside("#m{height:auto;width:300px;columns:3;column-fill:balance}"), nested(3),
	({ c }) => { scrolls(c, [30,60,160,1000]); });
test("multicol of auto height, vertical-rl", inside("#m{writing-mode:vertical-rl;width:auto;height:300px;columns:3;column-fill:balance} .m>*{height:auto;width:200px}"), nested(3),
	({ c }) => { at(); jumps(c, [[30,60],[90,160],[100,1000]]); });
test("multicol of a set size, vertical-rl", inside("#m{writing-mode:vertical-rl;width:200px;height:300px;columns:3} .m>*{height:auto;width:200px}"), nested(3),
	({ c }) => { at(); jumps(c, [[30,60],[90,160],[100,1000]]); });
test("relative and transform", inside("#m{position:relative;left:20px;top:0;transform:translateX(15px) scale(2);transform-origin:0 0}"), nested(4),
	({ c }) => { scrolls(c, [30,60,160,400,1000]); });
test("multicol is an area too", inside("#m{scroll-snap-align:end;width:300px;columns:3}"), nested(6),
	({ c }) => { scrolls(c, [30,60,160,190,260,1000]); });
test("scroller between", inside("#s{width:100px;height:100px;overflow:hidden}") ,
	"<div id=c><div id=s><div id=m class=m>" + divs(4) + "</div></div><div style='width:900px;height:900px'></div></div>",
	({ c, s }) => { scrolls(c, [30,60]); scrolls(s, [30,60]); });

const spanner = "#s{column-span:all;height:50px} .m>*{height:80px} ";
test("spanner", inside("#m{height:auto;columns:2;column-fill:balance}" + spanner),
	"<div id=c><div id=m class=m>" + divs(2) + "<div id=s></div>" + divs(2) + "</div><div style='height:300px'></div></div>",
	({ c }) => { scrolls(c, [20,60,70,100,140,1000], true); });
test("spanner in the scroller", start + "#c{columns:2;column-fill:balance}" + spanner,
	"<div id=c class=m>" + divs(2) + "<div id=s></div>" + divs(2) + "</div>",
	({ c }) => { scrolls(c, [10,20,60], true); });

test("fewer and more columns", start, multicol(5),
	({ c }) => {
		scrolls(c, [1000]);
		c.lastChild.remove(); at();
		c.lastChild.remove(); at();
		c.append(document.createElement("div"), document.createElement("div")); at();
		scrolls(c, [290,310]);
	});

test("snapped column stays", start, multicol(5),
	({ c }) => {
		scrolls(c, [200]);
		c.style.columnGap = "50px"; at();
		c.style.width = "60px"; at();
		c.style.scrollPaddingLeft = "20px"; at();
		c.style.columnCount = "2"; at();
	});

test("column and its first child", start + ".m>*{scroll-snap-align:start} ", multicol(4),
	({ c }) => {
		scrolls(c, [100]);
		c.children[1].style.marginLeft = "30px"; at();
		c.children[1].style.marginLeft = "0"; at();
		c.children[2].style.marginLeft = "-40px"; at();
		scrolls(c, [160]);
	});

test("child before its column", start + ".m>*{scroll-snap-align:start} #c{columns:2}", multicol(6),
	({ c }) => {
		scrolls(c, [100]);
		c.children[2].style.marginLeft = "10px"; at();
		c.style.scrollPaddingLeft = "10px"; at();
	});

test("no columns", start + "#c{columns:auto}", "<div id=c class=m><div style='width:900px'></div></div>",
	({ c }) => { scrolls(c, [30]); c.style.columns = "1"; at(); });

test("empty multicol", start + "#c{position:relative}", "<div id=c class=m><p style='position:absolute;left:300px;width:10px;margin:0'></p></div>",
	({ c }) => { scrolls(c, [30,300]); });

test("out-of-flow columns", start, "<div id=c class=m><div style='position:relative'><div style='position:absolute;top:0;width:10px;height:350px'></div></div></div>",
	({ c }) => { scrolls(c, [30,60,130,160,1000]); });

test("nested multicol", start + "#n{columns:2;column-gap:0;column-fill:auto;height:300px} #n>*{height:100px} #n::column{scroll-snap-align:center}",
	"<div id=c class=m><div id=n>" + divs(6) + "</div></div>",
	({ c }) => { scrolls(c, [20,30,60,80,110,130,190,1000]); });

test("fieldset", snaps + "#f::column{scroll-snap-align:start} #f{border:0;margin:0;padding:0;min-width:0;width:100px;height:100px}",
	"<div id=c><fieldset id=f class=m><div></div><div></div><div></div></fieldset></div>",
	({ c }) => { scrolls(c, [30,60,190]); });

test("no display", start + "#c::column{display:none}", multicol(4),
	({ c }) => { scrolls(c, [30,60]); });

const shadowBox = "width:100px;height:100px;overflow:hidden;scroll-snap-type:x mandatory;columns:1;column-gap:0;column-fill:auto";
test("shadow tree", snaps, "<div id=h></div>",
	({ h }) => {
		const root = h.attachShadow({ mode: "open" });
		root.innerHTML = "<style>#c{" + shadowBox + "}" +
			"#c>*{height:100px} #c::column{scroll-snap-align:start}</style><div id=c>" + divs(3) + "</div>";
		scrolls(root.getElementById("c"), [30,60]);
	});

test("shadow host", snaps, "<div id=h></div>",
	({ h }) => {
		const root = h.attachShadow({ mode: "open" });
		root.innerHTML = "<style>:host{" + shadowBox + "}" +
			"#x>*{height:100px} :host::column{scroll-snap-align:start}</style><div id=x>" + divs(3) + "</div>";
		scrolls(h, [30,60]);
	});

test("computed style", snaps + "#c::column{scroll-snap-align:center end;scroll-margin:1px;color:red}", multicol(1),
	({ c }) => { const s = getComputedStyle(c, "::column"); offsets.push(s.scrollSnapAlign, s.scrollMarginLeft, s.color, s.scrollSnapStop); });

// ::column::scroll-marker is another pseudo-element than ::column.
for (const [name, css] of [
	["without alignment", start + "#c::column::scroll-marker{scroll-snap-align:none}"],
	["with a margin", start + "#c::column::scroll-marker{scroll-margin:30px}"],
	["alone", snaps + "#c::column::scroll-marker{scroll-snap-align:start}"],
])
	test("scroll marker of a column, " + name, css, multicol(4), ({ c }) => { scrolls(c, [60,160]); });

const sized = snaps + "#w{container-type:inline-size;width:500px} ", sizedMulticol = "<div id=w>" + multicol(4) + "</div>";
const query = (condition) => "@container " + condition + "{#c::column{scroll-snap-align:start}}";
for (const [name, css] of [
	["ancestor", sized + query("(min-width:400px)")],
	["no container", snaps + query("(min-width:1px)")],
	["multicol", sized + "#c{container-type:inline-size} " + query("(max-width:200px)")],
	["multicol too small", sized + "#c{container-type:inline-size} " + query("(min-width:400px)")],
	["named ancestor", sized + "#w{container-name:w} #c{container-type:inline-size} " + query("w (min-width:400px)")],
])
	test("container query, " + name, css, sizedMulticol, ({ c }) => { scrolls(c, [60]); });

// Chrome computes the style again only when it lays the multicol out, which
// the new column-width makes it do.
test("container query, width changed", sized + query("(min-width:900px)"), sizedMulticol,
	({ c, w }) => { scrolls(c, [60]); w.style.width = "900px"; c.style.columnWidth = "100px"; at(); });

for (const selector of ["::column", "#c::column", "#c::before::column"])
	test("multicol ::before, " + selector, snaps + "#c>*{height:400px} #c::before{content:'';display:block;height:100px;columns:1} " +
		selector + "{scroll-snap-align:start}", "<div id=c><div></div></div>", ({ c }) => { scrolls(c, [60], true); });
