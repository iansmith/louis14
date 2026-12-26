function err(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message; } }
var png = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAQAAAADCAYAAAC09K7GAAAAEklEQVR4nGJiQAOEBQABAAD//wD/AAeIzj6EAAAAAElFTkSuQmCC";
var svg = "data:image/svg+xml," + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" width="4" height="3"><rect width="4" height="3" fill="lime"/></svg>');
var canvas = document.createElement("canvas"), ctx = canvas.getContext("2d");
var source = document.createElement("canvas");
source.width = 4; source.height = 3;

// The interface object.
log([typeof CanvasPattern, CanvasPattern.length, CanvasPattern.name, Object.getPrototypeOf(CanvasPattern) === Function.prototype].join(","));
log(err(function() { return new CanvasPattern(); }));
log(err(function() { return CanvasPattern(); }));
log([Object.keys(CanvasPattern.prototype).join("+"), CanvasPattern.prototype.setTransform.length, ctx.createPattern.length].join(","));
var pattern = ctx.createPattern(source, "repeat");
log([Object.prototype.toString.call(pattern), pattern instanceof CanvasPattern, Object.getPrototypeOf(pattern) === CanvasPattern.prototype,
     pattern === ctx.createPattern(source, "repeat")].join(","));

// The repetition.
["repeat", "repeat-x", "repeat-y", "no-repeat", "", null, undefined, "REPEAT", "Repeat-X", " repeat", "bogus", "none", 0, {}].forEach(function(repetition) {
  log(JSON.stringify(repetition) + "=" + err(function() { return ctx.createPattern(source, repetition); }));
});
log(err(function() { return ctx.createPattern(source); }));
log(err(function() { return ctx.createPattern(); }));
log(err(function() { return ctx.createPattern(source, "repeat", "extra"); }));
log(err(function() { return ctx.createPattern(source, Symbol("repeat")); }));
log(err(function() { return ctx.createPattern(source, {toString: function() { return "repeat-x"; }}); }));

// The image source.
[null, undefined, 5, "canvas", {}, document.createElement("div"), document, ctx, pattern].forEach(function(image, i) {
  log("source" + i + "=" + err(function() { return ctx.createPattern(image, "repeat"); }));
});
log(err(function() { return ctx.createPattern(null, "bogus"); }));
log(err(function() { return ctx.createPattern(source, {toString: function() { throw new RangeError("thrown"); }}); }));
var empty = document.createElement("canvas");
empty.width = 0;
log(err(function() { return ctx.createPattern(empty, "repeat"); }));
log(err(function() { return ctx.createPattern(empty, "bogus"); }));
empty.width = 5; empty.height = 0;
log(err(function() { return ctx.createPattern(empty, "repeat"); }));
log(err(function() { return ctx.createPattern(canvas, "repeat"); }));
log(err(function() { return ctx.createPattern(new Image(), "repeat"); }));
log(err(function() { return ctx.createPattern(new Image(), "bogus"); }));
log(err(function() { return ctx.createPattern(document.createElement("img"), "no-repeat"); }));
// A <video> with no frame is a source with nothing to draw; an <audio> and an
// SVG <video> are not sources.
log(err(function() { return ctx.createPattern(document.createElement("video"), "repeat"); }));
log(err(function() { return ctx.createPattern(document.createElement("video"), "bogus"); }));
log(err(function() { return ctx.createPattern(document.createElement("audio"), "repeat"); }));
log(err(function() { return ctx.createPattern(document.createElementNS("http://www.w3.org/2000/svg", "video"), "repeat"); }));

// fillStyle returns the pattern it was given.
ctx.fillStyle = pattern;
log([ctx.fillStyle === pattern, ctx.fillStyle === ctx.fillStyle].join(","));
ctx.fillStyle = "bogus";
log(ctx.fillStyle === pattern);
ctx.fillStyle = null;
log(ctx.fillStyle === pattern);
ctx.fillStyle = {};
log(ctx.fillStyle === pattern);
ctx.fillStyle = CanvasPattern.prototype;
log(ctx.fillStyle === pattern);
ctx.fillStyle = "#123456";
log(ctx.fillStyle);
ctx.fillStyle = pattern;
var gradient = ctx.createLinearGradient(0, 0, 1, 0);
ctx.fillStyle = gradient;
log(ctx.fillStyle === gradient);
ctx.fillStyle = pattern;
log(ctx.fillStyle === pattern);
var other = document.createElement("canvas").getContext("2d");
other.fillStyle = pattern;
log(other.fillStyle === pattern);
ctx.reset();
log(ctx.fillStyle);

// setTransform.
[[], [undefined], [null], [{}], [new DOMMatrix()], [new DOMMatrixReadOnly([1, 2, 3, 4, 5, 6])], [{a: 2}], [{a: 2, m11: 2}], [{a: 1, m11: 2}], [{m11: 1, a: NaN}],
 [{a: NaN, b: Infinity}], [{m13: 5, is2D: true, m33: 0}], [new DOMMatrix([1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16])], [5], ["matrix(1, 0, 0, 1, 0, 0)"], [[1, 0, 0, 1, 0, 0]],
 [{a: {valueOf: function() { throw new RangeError("thrown"); }}}], [{}, 5], [{a: Symbol()}]].forEach(function(args, i) {
  log("setTransform" + i + "=" + err(function() { return pattern.setTransform.apply(pattern, args); }));
});
log(err(function() { return CanvasPattern.prototype.setTransform.call({}); }));
var order = [];
pattern.setTransform(new Proxy({}, {get: function(target, name) { if (typeof name == "string") order.push(name); return undefined; }}));
log(order.join(","));

// An image is a source once it has loaded; a broken one throws.
var image = new Image();
image.onload = function() {
  log("image=" + err(function() { return ctx.createPattern(image, "repeat"); }));
  var vector = new Image();
  vector.onload = function() {
    log("svg=" + err(function() { return ctx.createPattern(vector, "no-repeat"); }));
    var broken = new Image();
    broken.onerror = function() {
      log("broken=" + err(function() { return ctx.createPattern(broken, "repeat"); }));
      log("broken-bogus=" + err(function() { return ctx.createPattern(broken, "bogus"); }));
      var detached = document.createElement("img");
      detached.src = png;
      log("pending=" + err(function() { return ctx.createPattern(detached, "repeat"); }));
    };
    broken.src = "data:image/png;base64,AAAA";
  };
  vector.src = svg;
};
image.src = png;
