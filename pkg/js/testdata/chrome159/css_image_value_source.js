// A CSSImageValue, and what is not one, given to drawImage and createPattern
// (css_image_value_pixels.js has what is drawn).
var types = "(CSSImageValue or HTMLCanvasElement or HTMLImageElement or HTMLVideoElement or ImageBitmap or OffscreenCanvas or SVGImageElement or VideoFrame)";
function err(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message.replace(types, "TYPES"); } }
var png = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAQAAAADCAIAAAA7ljmRAAAAMElEQVR42mPgEmFwE2FoEmHYJ8LAwJXC4JYi0pSisS/FhoFrC4PbFo2mLQH7tlQAAJrrCsmzMveOAAAAAElFTkSuQmCC";
var ctx = document.createElement("canvas").getContext("2d");
var x = document.createElement("div");
document.body.appendChild(x);
function value(property, text) { x.style.cssText = property + ":" + text; return x.computedStyleMap().get(property); }

[["background-image", "url(" + png + ")"], ["background-image", "url(missing.png)"], ["background-image", "url(data:image/png,broken)"], ["background-image", "url('')"],
 ["background-image", "none"], ["background-image", "linear-gradient(rgb(255, 0, 0), rgb(0, 0, 255))"], ["background-image", "url(a.png), linear-gradient(rgb(255, 0, 0), rgb(0, 0, 255))"],
 ["list-style-image", "url(" + png + ")"], ["border-image-source", "url(" + png + ")"], ["shape-outside", "url(" + png + ")"], ["shape-outside", "margin-box"],
 ["mask-image", "url(" + png + ")"], ["cursor", "url(" + png + "), auto"], ["display", "block"]].forEach(function(c) {
  var v = value(c[0], c[1]);
  log([c[0] + ": " + c[1].replace(png, "PNG"), err(function() { return ctx.drawImage(v, 0, 0); }), err(function() { return ctx.drawImage(v, 0, 0, 8, 6); }),
       err(function() { return ctx.drawImage(v, 1, 1, 2, 1, 0, 0, 2, 1); }), err(function() { return ctx.createPattern(v, "repeat"); })].join(" / "));
});

// Neither function takes anything else for an image.
[null, undefined, "url(" + png + ")", {}, 5, x, x.computedStyleMap(), new CSSKeywordValue("none"), CSSImageValue.prototype, Object.create(value("background-image", "url(" + png + ")")), CSSImageValue].forEach(function(v, i) {
  log("not " + i + ": " + err(function() { return ctx.drawImage(v, 0, 0); }) + " / " + err(function() { return ctx.createPattern(v, "repeat"); }));
});

// The order of the failures.
["url(" + png + ")", "url(missing.png)", "none"].forEach(function(text) {
  var v = value("background-image", text);
  log([err(function() { return ctx.drawImage(v); }), err(function() { return ctx.drawImage(v, 0); }), err(function() { return ctx.drawImage(v, 0, 0, 1); }),
       err(function() { return ctx.drawImage(v, 0, 0, 1, 1, 0); }), err(function() { return ctx.drawImage(v, 0, 0, 1, 1, 0, 0, 1); }), err(function() { return ctx.drawImage(v, 0, 0, 1, 1, 0, 0, 1, 1, 5); }),
       err(function() { return ctx.createPattern(v); }), err(function() { return ctx.createPattern(v, "bogus"); }),
       err(function() { return ctx.createPattern(v, null); }), err(function() { return ctx.drawImage(v, NaN, 0); }), err(function() { return ctx.drawImage(v, 0, 0, 0, 0); })].join(" / "));
});
log(err(function() { return ctx.drawImage(); }));

// A canvas of no size draws nothing, and asks for an image all the same.
ctx.canvas.width = 0;
log(err(function() { return ctx.drawImage(null, 0, 0); }) + " / " + err(function() { return ctx.drawImage(value("background-image", "url(" + png + ")"), 0, 0); }));
