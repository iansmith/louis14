// What computedStyleMap() gives for properties a style sets: how many
// values, the interface of each and its text. BASE stands for the directory
// of the page.
var base = location.href.replace(/[^\/]*$/, "");
var x = document.createElement("div");
document.body.appendChild(x);
var m = x.computedStyleMap();
function describe(v) {
  if (!v) return String(v);
  return Object.prototype.toString.call(v).slice(8, -1) + "(" + v.toString().split(base).join("BASE/") + ")";
}
function values(property, value) {
  x.style.cssText = value === undefined ? "" : property + ":" + value;
  var all = m.getAll(property), first = m.get(property);
  log(property + ": " + value + " = " + all.map(describe).join(" | ") + (describe(first) === describe(all[0]) ? "" : " BUT get " + describe(first)));
}

// Images.
["url(a.png)", "url('a.png')", "url(a.png), url(b.png)", "url(a.png), none", "none, url(a.png)", "none", "none, none",
 "linear-gradient(rgb(255, 0, 0), rgb(0, 0, 255))", "url(a.png), linear-gradient(rgb(255, 0, 0), rgb(0, 0, 255))",
 "url(\"\")", "url(#f)", "url(a.png#f)", "url(a.png?q)", "url('a b.png')", "url(data:,x)", "url('data:,a\"b')",
 "url(http://example.test/a.png)", undefined].forEach(function(v) { values("background-image", v); });
["border-image-source", "list-style-image", "shape-outside", "mask-image"].forEach(function(p) {
  ["url(a.png)", "none", undefined].forEach(function(v) { values(p, v); });
});
values("shape-outside", "circle(50%)");
values("shape-outside", "margin-box");
values("cursor", "url(a.png), auto");
values("cursor", "pointer");
values("-webkit-mask-image", "url(a.png)");
values("-webkit-mask-image", undefined);

// A single keyword.
[["display", "flex"], ["position", "absolute"], ["position", "static"], ["float", "left"], ["clear", "both"], ["visibility", "hidden"],
 ["overflow-x", "hidden"], ["overflow-y", "scroll"], ["box-sizing", "border-box"], ["text-align", "center"], ["direction", "rtl"],
 ["writing-mode", "vertical-rl"], ["word-break", "break-all"], ["overflow-wrap", "anywhere"], ["word-wrap", "anywhere"], ["border-top-style", "solid"],
 ["table-layout", "fixed"], ["border-collapse", "collapse"], ["caption-side", "bottom"], ["flex-direction", "column"], ["flex-wrap", "wrap"],
 ["object-fit", "cover"], ["mix-blend-mode", "multiply"], ["isolation", "isolate"], ["pointer-events", "none"], ["font-style", "italic"],
 ["font-kerning", "none"], ["text-transform", "uppercase"], ["list-style-position", "inside"], ["animation-name", "none"], ["animation-name", "foo"],
 ["mask-type", "alpha"], ["transform-box", "fill-box"], ["text-anchor", "middle"], ["vector-effect", "non-scaling-stroke"],
 ["letter-spacing", "normal"], ["transform", "none"], ["filter", "none"], ["clip-path", "none"], ["will-change", "auto"], ["contain", "layout"],
 ["width", "min-content"]].forEach(function(c) { values(c[0], c[1]); });

// Keywords of properties without a typed form.
[["align-items", "center"], ["align-self", "end"], ["justify-content", "center"], ["image-orientation", "none"], ["image-orientation", "from-image"],
 ["list-style-type", "square"], ["background-repeat", "no-repeat"], ["ruby-position", "under"], ["font-family", "serif"],
 ["rotate", "none"], ["scale", "none"], ["translate", "none"], ["box-decoration-break", "clone"],
 ["-webkit-box-orient", "vertical"], ["hyphenate-character", "auto"], ["border-image-repeat", "round"]].forEach(function(c) { values(c[0], c[1]); });

// Colours, numbers, lengths and functions.
[["color", "rgb(1, 2, 3)"], ["color", "rgba(1, 2, 3, 0.5)"], ["background-color", "rgb(1, 2, 3)"], ["border-top-color", "rgb(1, 2, 3)"],
 ["accent-color", "auto"], ["caret-color", "rgb(1, 2, 3)"],
 ["width", "10px"], ["width", "50%"], ["width", "auto"], ["width", undefined], ["height", "12.5px"], ["height", undefined],
 ["margin-top", "3px"], ["margin-top", "auto"], ["margin-left", undefined], ["padding-left", "4px"], ["padding-top", undefined],
 ["letter-spacing", "2px"], ["word-spacing", "2px"], ["word-spacing", "normal"], ["opacity", "0.5"], ["z-index", "3"], ["z-index", "auto"],
 ["order", "2"], ["flex-grow", "2"], ["font-size", "20px"], ["font-weight", "700"], ["tab-size", "4"], ["left", "5px"], ["left", "auto"],
 ["transform", "translate(1px, 2px)"], ["transform-origin", "1px 2px"], ["object-position", "10% 20%"], ["filter", "blur(1px)"],
 ["font-family", "Foo, serif"], ["border-top-left-radius", "5px"], ["border-top-left-radius", "5px 6px"],
 ["grid-template-columns", "10px 20px"], ["box-shadow", "none"]].forEach(function(c) { values(c[0], c[1]); });

// Lists: a value for each item of a repeated property, one for any other.
[["background-size", "cover"], ["background-size", "10px"], ["background-size", "10px 20px"], ["background-size", "cover, contain"], ["background-size", undefined],
 ["background-attachment", "fixed, local"], ["background-clip", "content-box, border-box"], ["background-origin", "content-box, border-box"],
 ["background-blend-mode", "multiply, screen"], ["animation-name", "a, b"], ["animation-fill-mode", "both, none"], ["animation-duration", "1s, 2s"],
 ["contain", "layout paint"], ["text-decoration-line", "underline"], ["text-decoration-line", "underline overline"], ["will-change", "transform"],
 ["will-change", "transform, opacity"], ["touch-action", "pan-x pan-y"], ["touch-action", "none"], ["container-name", "a b"], ["container-name", "a"],
 ["grid-auto-columns", "auto"], ["background-repeat", "repeat-x, repeat-y"]].forEach(function(c) { values(c[0], c[1]); });

// Shorthands give one value of no type.
[["overflow", "hidden"], ["background-position", "1px 2px"], ["white-space", "pre"]].forEach(function(c) { values(c[0], c[1]); });
