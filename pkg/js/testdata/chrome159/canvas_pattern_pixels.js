// Each case is given the 2D context of a 12x10 canvas of its own and paints
// it with a pattern; the document (canvas_pattern_pixels.html) holds the
// images `png`, `paletted`, `rgba16` and `svg`. tile() is a 4x3 canvas whose
// pixels all differ, the colours `png` has too. run() paints the cases, and
// record() is what wrote canvas_pattern_pixels.txt in Chrome 159.
function colour(x, y, alpha) {
  return "rgba(" + [40 + x * 60, 30 + y * 90, (x + y) % 2 * 200, alpha === undefined ? 1 : alpha].join(",") + ")";
}
function tile(alpha) {
  var canvas = document.createElement("canvas");
  canvas.width = 4; canvas.height = 3;
  var ctx = canvas.getContext("2d");
  for (var y = 0; y < 3; y++) {
    for (var x = 0; x < 4; x++) {
      ctx.fillStyle = colour(x, y, alpha);
      ctx.fillRect(x, y, 1, 1);
    }
  }
  return canvas;
}
var transforms = {
  identity: function() { return new DOMMatrix(); },
  translate: function() { return new DOMMatrix().translate(1.3, 0.6); },
  back: function() { return new DOMMatrix().translate(-1.5, -0.75); },
  up: function() { return new DOMMatrix().scale(2.5); },
  down: function() { return new DOMMatrix().translate(2.25, 1.5).scale(0.5, 0.4); },
  rotate: function() { return new DOMMatrix().rotate(30); },
  all: function() { return new DOMMatrix([1.2, 0.3, -0.4, 0.9, 2.5, 1.75]); },
};
var rects = {whole: [1, 1, 10, 8], part: [0.5, 1.25, 9.25, 7.5]};
var cases = [];
function add(name, paint) { cases.push([name, paint]); }
function fill(ctx, pattern, transform) {
  if (transform) pattern.setTransform(transform);
  ctx.fillStyle = pattern;
  ctx.fillRect(0, 0, 12, 10);
}
["repeat", "repeat-x", "repeat-y", "no-repeat"].forEach(function(repetition) {
  Object.keys(transforms).forEach(function(transform) {
    Object.keys(rects).forEach(function(rect) {
      add(repetition + "/" + transform + "/" + rect, function(ctx) {
        var pattern = ctx.createPattern(tile(), repetition);
        pattern.setTransform(transforms[transform]());
        ctx.fillStyle = pattern;
        ctx.fillRect.apply(ctx, rects[rect]);
      });
    });
  });
});
add("untransformed", function(ctx) { fill(ctx, ctx.createPattern(tile(), "")); });
add("null-repetition", function(ctx) { fill(ctx, ctx.createPattern(tile(), null)); });
add("translucent", function(ctx) { fill(ctx, ctx.createPattern(tile(0.5), "repeat"), transforms.translate()); });
add("translucent-over", function(ctx) {
  ctx.fillStyle = "rgb(10, 200, 90)";
  ctx.fillRect(0, 0, 12, 5);
  ctx.fillStyle = "rgba(200, 10, 90, 0.4)";
  ctx.fillRect(3, 0, 6, 10);
  fill(ctx, ctx.createPattern(tile(0.5), "repeat-x"), transforms.all());
});
add("over", function(ctx) {
  ctx.fillStyle = "rgb(10, 200, 90)";
  ctx.fillRect(0, 0, 12, 10);
  var pattern = ctx.createPattern(tile(), "no-repeat");
  pattern.setTransform(transforms.rotate());
  ctx.fillStyle = pattern;
  ctx.fillRect(0.5, 0.5, 11, 9);
});
add("png", function(ctx) { fill(ctx, ctx.createPattern(document.getElementById("png"), "repeat"), transforms.translate()); });
add("png-no-repeat", function(ctx) { fill(ctx, ctx.createPattern(document.getElementById("png"), "no-repeat")); });
// A PNG with a palette of 12 translucent colours, which a decoder hands over
// not premultiplied and in its own form.
add("paletted", function(ctx) { fill(ctx, ctx.createPattern(document.getElementById("paletted"), "repeat")); });
add("paletted-translate", function(ctx) { fill(ctx, ctx.createPattern(document.getElementById("paletted"), "repeat"), transforms.translate()); });
// A PNG of 16 bits a channel with alpha, whose low bytes are not its high ones.
add("rgba16", function(ctx) { fill(ctx, ctx.createPattern(document.getElementById("rgba16"), "repeat")); });
add("svg", function(ctx) { fill(ctx, ctx.createPattern(document.getElementById("svg"), "repeat-y"), transforms.up()); });
add("svg-no-repeat", function(ctx) { fill(ctx, ctx.createPattern(document.getElementById("svg"), "no-repeat")); });
// A pattern holds the pixels its source had when it was made.
add("source-changed", function(ctx) {
  var source = tile(), pattern = ctx.createPattern(source, "repeat");
  var sourceContext = source.getContext("2d");
  sourceContext.fillStyle = "blue";
  sourceContext.fillRect(0, 0, 4, 3);
  fill(ctx, pattern);
});
add("source-resized", function(ctx) {
  var source = tile(), pattern = ctx.createPattern(source, "repeat");
  source.width = 2;
  fill(ctx, pattern);
});
add("source-is-target", function(ctx) {
  ctx.fillStyle = "rgb(200, 100, 0)";
  ctx.fillRect(0, 0, 3, 2);
  var pattern = ctx.createPattern(ctx.canvas, "repeat");
  pattern.setTransform(new DOMMatrix().translate(4, 3));
  fill(ctx, pattern);
});
// setTransform changes the pattern a fillStyle already holds, and the
// default argument is the identity.
add("transform-after-fillstyle", function(ctx) {
  var pattern = ctx.createPattern(tile(), "repeat");
  ctx.fillStyle = pattern;
  pattern.setTransform(transforms.translate());
  ctx.fillRect(0, 0, 12, 5);
  pattern.setTransform();
  ctx.fillRect(0, 5, 12, 5);
});
add("transform-dictionary", function(ctx) { fill(ctx, ctx.createPattern(tile(), "repeat"), {a: 2, m22: 2, e: 1, m42: 0.5}); });
add("transform-3d", function(ctx) {
  fill(ctx, ctx.createPattern(tile(), "repeat"), new DOMMatrix([2, 0, 0, 0, 0, 2, 0, 0, 0, 0, 5, 1, 1, 0.5, 7, 3]));
});
// A matrix that cannot be inverted, or is not finite, paints nothing.
[["singular", {a: 0, d: 0}], ["singular-line", {a: 1, b: 2, c: 2, d: 4}], ["nan", {a: NaN}], ["infinite", {e: Infinity}], ["tiny", {a: 1e-30, d: 1e-30}], ["huge", {a: 1e30, d: 1e30}]].forEach(function(c) {
  add("matrix-" + c[0], function(ctx) {
    ctx.fillStyle = "rgb(10, 200, 90)";
    ctx.fillRect(0, 0, 6, 10);
    fill(ctx, ctx.createPattern(tile(), "repeat"), c[1]);
  });
});
add("failed-transform-keeps", function(ctx) {
  var pattern = ctx.createPattern(tile(), "repeat");
  pattern.setTransform(transforms.up());
  try { pattern.setTransform({a: 1, m11: 2}); } catch (e) {}
  fill(ctx, pattern);
});
add("big-source", function(ctx) {
  var source = document.createElement("canvas");
  source.width = 40; source.height = 30;
  var sourceContext = source.getContext("2d");
  sourceContext.fillStyle = sourceContext.createPattern(tile(), "repeat");
  sourceContext.fillRect(0, 0, 40, 30);
  fill(ctx, ctx.createPattern(source, "no-repeat"), new DOMMatrix().translate(-31.5, -24.5));
});
add("one-pixel", function(ctx) {
  ctx.canvas.width = 1; ctx.canvas.height = 1;
  var pattern = ctx.createPattern(tile(), "no-repeat");
  pattern.setTransform(new DOMMatrix().translate(-3, -2));
  ctx.fillStyle = pattern;
  ctx.fillRect(0, 0, 1, 1);
});
// run paints each case on a canvas of its own and gives done the case's name
// and that canvas.
function run(done) {
  cases.forEach(function(c) {
    var canvas = document.createElement("canvas");
    canvas.width = 12; canvas.height = 10;
    c[1](canvas.getContext("2d"));
    done(c[0], canvas);
  });
}
// record is the text of canvas_pattern_pixels.txt: a line for each case, its
// name, "=", the canvas's size, ":" and the bytes getImageData gives (RGBA,
// not premultiplied) in hex.
function record() {
  var lines = [];
  run(function(name, canvas) {
    var data = canvas.getContext("2d").getImageData(0, 0, canvas.width, canvas.height).data, hex = "";
    for (var i = 0; i < data.length; i++) hex += (data[i] < 16 ? "0" : "") + data[i].toString(16);
    lines.push(name + "=" + canvas.width + "x" + canvas.height + ":" + hex);
  });
  return lines.join("\n") + "\n";
}
