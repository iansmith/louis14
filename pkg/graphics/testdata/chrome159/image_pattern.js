// Run in a page with <pre id="log">: each line it writes is one fillRect of
// a pattern on a canvas (wide enough for every span Skia cuts a row into, but
// where the tile is thin),
//   repetition tileWidth tileHeight translucent a b c d e f x y width height canvasWidth canvasHeight hex
// where a-f is the pattern's transform, x-height the rect and hex the bytes
// getImageData gave (RGBA, not premultiplied).
function tilePixel(x, y, translucent) {
  return [(37 * x + 11 * y + 23) % 256, (91 * y + 5 * x + 150) % 256, ((x ^ y) * 53 + 77) % 256, translucent ? (60 + 45 * x + 30 * y) % 256 : 255];
}
function tile(width, height, translucent) {
  var canvas = document.createElement("canvas");
  canvas.width = width; canvas.height = height;
  var ctx = canvas.getContext("2d"), data = ctx.createImageData(width, height);
  for (var y = 0; y < height; y++) {
    for (var x = 0; x < width; x++) data.data.set(tilePixel(x, y, translucent), 4 * (y * width + x));
  }
  ctx.putImageData(data, 0, 0);
  return canvas;
}
var transforms = [
  [1, 0, 0, 1, 0, 0],
  [1, 0, 0, 1, 1.3, 0.6],
  [1, 0, 0, 1, 1000.25, -300.5],
  [2.5, 0, 0, 2.5, 0, 0],
  [0.5, 0, 0, 0.4, 0, 0],
  [-1, 0, 0, 1, 0.5, 0],
  [37, 0, 0, 37, -3, 2],
  [0.03, 0, 0, 0.03, 0, 0],
  [0.8660254037844387, 0.49999999999999994, -0.49999999999999994, 0.8660254037844387, 0, 0],
  [1.2, 0.3, -0.4, 0.9, 2.5, 1.75],
];
var tiles = [[4, 3, 0], [7, 5, 1], [1, 1, 0], [70, 2, 0], [2, 40, 1]];
var rects = [[0, 0, 260, 3], [20, 1, 233, 2]];
var lines = [];
// add fills `rect` of a canvas with the pattern of tile t under transforms[m]
// and writes the line.
function add(repetition, t, m, rect, canvasWidth, canvasHeight) {
  var matrix = transforms[m];
  // On an axis the pattern does not repeat on, the tile is moved to where
  // the rect is, by a fraction of a pixel that changes with m: a tile off
  // the canvas would record nothing.
  var transform = matrix.slice();
  var xs = [0, matrix[0] * t[0], matrix[2] * t[1], matrix[0] * t[0] + matrix[2] * t[1]];
  var ys = [0, matrix[1] * t[0], matrix[3] * t[1], matrix[1] * t[0] + matrix[3] * t[1]];
  if (repetition == "repeat-y" || repetition == "no-repeat") {
    transform[4] = rect[0] + 3 + 0.3 * m - Math.min.apply(null, xs);
  }
  if (repetition == "repeat-x" || repetition == "no-repeat") {
    transform[5] = 1.5 + 0.1 * m - (Math.min.apply(null, ys) + Math.max.apply(null, ys)) / 2;
  }
  var canvas = document.createElement("canvas");
  canvas.width = canvasWidth; canvas.height = canvasHeight;
  var ctx = canvas.getContext("2d");
  var pattern = ctx.createPattern(tile(t[0], t[1], t[2]), repetition);
  pattern.setTransform(new DOMMatrix(transform));
  ctx.fillStyle = pattern;
  ctx.fillRect.apply(ctx, rect);
  var data = ctx.getImageData(0, 0, canvas.width, canvas.height).data, hex = "";
  for (var i = 0; i < data.length; i++) hex += (data[i] < 16 ? "0" : "") + data[i].toString(16);
  lines.push([repetition].concat(t, transform, rect, [canvas.width, canvas.height, hex]).join(" "));
}
// Each repetition meets each transform, under a tile and a rect that change
// from one repetition to the next.
["repeat", "repeat-x", "repeat-y", "no-repeat"].forEach(function(repetition, r) {
  transforms.forEach(function(matrix, m) {
    add(repetition, tiles[(m + r) % tiles.length], m, rects[(m + r) % rects.length], 260, 3);
  });
});
// Tiles one pixel wide and one pixel high, which Skia does not repeat on
// that axis: under every transform where the pattern repeats on both axes,
// and under three where it repeats on one.
[[1, 6, 0], [7, 1, 1]].forEach(function(thin) {
  transforms.forEach(function(matrix, m) { add("repeat", thin, m, [1, 0, 38, 6], 40, 6); });
  [1, 8, 9].forEach(function(m) {
    add("repeat-x", thin, m, [1, 0, 38, 6], 40, 6);
    add("repeat-y", thin, m, [1, 0, 38, 6], 40, 6);
  });
});
// Rects one row high, of themselves or as the canvas cuts them: Skia cuts such
// a row into spans as it does a partly covered one.
transforms.forEach(function(matrix, m) {
  add("repeat", tiles[m % 2], m, [0, 0, 260, 1], 260, 1);
  add("repeat", [7, 5, 1], m, [1, 0, 258, 3], 260, 1);
  add("repeat", [7, 5, 1], m, [1, 1, 258, 1], 260, 2);
});
document.getElementById("log").textContent = lines.join("\n") + "\n";
