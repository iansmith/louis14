function attrs(element) {
  return element.getAttribute("width") + "," + element.getAttribute("height");
}
var img = document.createElement("img");
[-1, 2147483647, 2147483648, 4294967295, 4294967296, 3000000000, 1.9, "12", NaN, -2147483649].forEach(function(value) {
  img.width = value;
  img.height = value;
  log(value + ":" + attrs(img));
});
log("ctor:" + attrs(new Image(-1, 3000000000)) + ":" + attrs(new Image(2147483648)) + ":" +
    attrs(new Image(2147483647, 4294967297.9)) + ":" + attrs(new Image(Infinity, NaN)));
var canvas = document.createElement("canvas");
canvas.width = -1;
canvas.height = 2147483648;
log("canvas:" + attrs(canvas) + ":" + canvas.width + "," + canvas.height);
canvas.width = 2147483647;
canvas.height = 4294967297;
log("canvas:" + attrs(canvas));
