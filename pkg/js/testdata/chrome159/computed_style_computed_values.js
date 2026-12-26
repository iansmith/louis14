// A declared value and the computed value it gives, in computedStyleMap() and
// in getComputedStyle where that has another text: lengths in px, colours as
// rgb(), positions as two offsets, keywords in lower case, images with
// absolute URLs. BASE stands for the directory of the page.
var base = location.href.replace(/[^\/]*$/, "");
var entries = []; // logged at the end: each read lays out the log too
var x = document.createElement("div");
document.body.appendChild(x);
var map = x.computedStyleMap(), style = getComputedStyle(x);
function describe(v) { return v ? Object.prototype.toString.call(v).slice(8, -1) + "(" + v + ")" : String(v); }
function values(property, declared, others) {
  x.style.cssText = (others || "") + property + ":" + declared;
  var typed = map.getAll(property).map(describe).join(" | "), resolved = style.getPropertyValue(property);
  if (typed.indexOf("(" + resolved + ")") < 0) typed += " / " + resolved;
  entries.push(property + ": " + declared + " = " + typed.split(base).join("BASE/"));
}

// Lengths, for an element without a box, where getComputedStyle has the
// computed value too.
["2em", "1in", "2pt", "1mm", "10.123456789px", "+5px", "05.50px", "-0px", "1e1px", "0", "0em", "1000000px", "1234567.8px", "calc(1em + 2px)", "min(10px, 20px)",
 "5%", "0%", "05.0%", "1.2345678%", "calc(10%)", "calc(10% * 2)", "calc(10% + 0px)", "calc(50% + 1em)", "calc(5px + 10%)", "calc(50% - 10px)",
 "calc(2em - 10% - 3px)", "calc(10% + 1.23456789px)", "calc(0% + 5px)", "calc(0% + 0px)", "calc(0.00001px + 10%)", "2EM", "CALC(1EM + 5%)",
 "min(10%, 5px)", "max(10%, -5px)"].forEach(function(v) {
  ["width", "margin-top", "padding-left"].forEach(function(p) { values(p, v, "display:none;font-size:32px;"); });
});
["1e9px", "-1e9px", "calc(infinity * 1px)", "calc(-infinity * 1px)", "calc(NaN * 1px)"].forEach(function(v) {
  ["margin-top", "letter-spacing", "background-position"].forEach(function(p) { values(p, v, "display:none;"); });
});
// Lengths that are not negative, and those that are.
["calc(5px - 10px)", "calc(-5%)", "calc(10% - 20px)", "calc(infinity * 1%)"].forEach(function(v) {
  ["width", "height", "padding-left", "margin-left"].forEach(function(p) { values(p, v, "display:none;"); });
});
values("padding-left", "calc(5px - 10px)");
["AUTO", "Min-Content"].forEach(function(v) { values("height", v, "display:none;"); });
// The used values, of an element with a box.
["12.34567px", "94.390625px", "10px"].forEach(function(v) {
  ["width", "margin-left", "padding-top"].forEach(function(p) { values(p, v); });
  values("border-left-width", v, "border-left-style:solid;");
});
["1.23456789em", "calc(1em + 1px)", "min(10px, 2em)"].forEach(function(v) {
  ["margin-top", "padding-left"].forEach(function(p) { values(p, v, "font-size:20px;"); });
});

["normal", "NORMAL", "0", "0em", "1em", "1EM", "calc(1em + 2px)", "calc(1em - 1em)", "2pt", "-1px", "10%"].forEach(function(v) {
  ["letter-spacing", "word-spacing"].forEach(function(p) { values(p, v); });
});

// Colours.
["red", "RED", "#abc", "#abcd", "#0f08", "#00000001", "#00000033", "#00000034", "#000000ff", "rgba(1,2,3,.5)", "rgba(0,0,0,0.999)", "rgba(1,2,3,0.998)", "rgb(1 2 3 / 50%)", "rgb(1 2 3 / 0.123456)",
 "hsl(120, 100%, 50%)", "hwb(120 0% 0%)", "transparent", "currentcolor", "CurrentColor", "Canvas", "lab(50 1 2)", "color(srgb 1 0 0)",
 "RGB(1,2,3)", "LAB(50 1 2)", "rgb(calc(10 + 5) 2 3)", "rgb(50% 20% 10%)", "rgba(1.5,2.4,3.6,1)", "hsl(33 47% 61%)", "hsla(200, 30%, 40%, .3)", "hwb(33 20% 30%)",
 "contrast-color(red)", "light-dark(red, blue)"].forEach(function(v) {
  ["background-color", "border-top-color"].forEach(function(p) { values(p, v, "color:blue;"); });
});
["color", "border-right-color", "border-bottom-color", "border-left-color", "outline-color", "text-decoration-color", "text-emphasis-color", "accent-color",
 "caret-color", "flood-color", "lighting-color", "stop-color", "column-rule-color", "row-rule-color", "-webkit-text-fill-color", "-webkit-text-stroke-color",
 "-webkit-tap-highlight-color", "fill", "stroke"].forEach(function(p) {
  values(p, "red");
  if (p != "color") values(p, "currentcolor", "color:rgba(1, 2, 3, 0.4);");
});
values("background-color", "currentcolor", "color:lab(50 1 2);");
values("accent-color", "AUTO");
["NONE", "url(#Foo)", "url(#Foo) RED", "url(#Foo) NONE", "url(a.png) #0f08", "CONTEXT-FILL"].forEach(function(v) {
  ["fill", "stroke"].forEach(function(p) { values(p, v); });
});

// background-position and background-repeat.
["0 0", "0", "center", "left", "top", "right", "bottom", "LEFT TOP", "bottom right", "top left", "center left", "0 top", "center 0", "1em", "1em 5%", "0% 0", "0.0 -0px",
 "12.3456789px 0", "top 10px left 5%", "top 0 left 0%", "left 0 top 0%", "right 1em bottom 5px", "right 10% top 20%", "right 0px top 0%", "right -5px top 0",
 "right 100% bottom 0px", "center right 5px", "left 5px", "top 5px right", "calc(10px + 5%) 0", "calc(5% - 10px) 0", "right calc(10% + 5px) top 0", "right calc(100% + 5px) top 0", "calc(0% + 5px) 0", "min(10%, 5px) 0", "calc(0px) calc(0%)",
 "50% 0, 1em 2em", undefined].forEach(function(v) { values("background-position", v); });
["repeat", "repeat repeat", "repeat no-repeat", "no-repeat repeat", "no-repeat no-repeat", "round round", "space round", "REPEAT-X", "repeat-x, no-repeat",
 undefined].forEach(function(v) { values("background-repeat", v); });
["1.23456789em", "calc(1em + 10%)", "1.2345678%", "33554431px", "1em 2EM", "10% AUTO", "COVER", "auto auto", "auto 5px", "0", "0% 0", "min(10%, 5px)", "calc(5px - 10px)",
 "calc(0px - 10%)", "calc(10% - 20px)", "2pt, Contain", undefined].forEach(function(v) { values("background-size", v); });
["red", "RED", "0 0 red", "url(a.png) 0 0", "url(a.png) center / 1em 2em repeat no-repeat", "url(a.png) right 1em bottom 5px, url(b.png) top no-repeat #0f08", "NONE"].forEach(function(v) {
  values("background", v);
});

// Keywords, and names, which keep their case.
[["display", "INLINE-BLOCK"], ["visibility", "Hidden"], ["position", "RELATIVE"], ["float", "LEFT"], ["text-align", "CENTER"], ["box-sizing", "BORDER-BOX"],
 ["border-top-style", "SOLID"], ["cursor", "POINTER"], ["touch-action", "PAN-X PAN-Y"], ["background-attachment", "FIXED, Local"], ["background-origin", "CONTENT-BOX"],
 ["background-image", "NONE"], ["list-style-image", "NONE"], ["filter", "NONE"], ["animation-name", "FOO, bar"], ["animation-name", "NONE"], ["animation-name", "foo, NONE"], ["container-name", "FOO"],
 ["view-transition-name", "Foo"], ["grid-row-start", "FOO"], ["will-change", "Foo"], ["counter-reset", "FOO 0"], ["--Name", "FOO"],
 ["will-change", "AUTO"], ["will-change", "SCROLL-POSITION, Foo"], ["grid-row-start", "AUTO"], ["grid-row-start", "SPAN Foo"], ["transition-property", "ALL"],
 ["transition-property", "Foo, ALL"], ["page", "AUTO"], ["view-transition-group", "CONTAIN"], ["view-transition-group", "Foo"], ["view-transition-name", "NONE"],
 ["transition-property", "Opacity, WIDTH"], ["transition-property", "-WebKit-Transform, --Bar"], ["will-change", "TRANSFORM"], ["color-scheme", "Light Foo"], ["color-scheme", "NORMAL"],
 ["grid-template-columns", "MIN-CONTENT 1FR", "display:none;"], ["grid-template-rows", "[Foo] AUTO REPEAT(2, [Bar] 1FR)", "display:none;"]].forEach(function(c) { values(c[0], c[1], c[2]); });

// Images inside other images.
["image-set(url(a.png) 1x)", "-webkit-image-set(url(a.png) 1x, url(b.png) 2.5x)", "IMAGE-SET(url(a.png) 1X)", "image-set(url(a.png))", "image-set(url(a.png) 2dppx)",
 "image-set(url(a.png) 300dpi)", "image-set(url(a.png) 100dpcm)", "image-set('a.png' type('image/png') 2x)", "image-set(url(a.png) 1x type('IMAGE/png'))",
 "image-set(url(a.png) 1x), url(b.png)"].forEach(function(v) { values("background-image", v); });
["mask-image", "list-style-image", "border-image-source", "shape-outside"].forEach(function(p) { values(p, "image-set(url(a.png) 1x)"); });
log(entries.join(";"));
