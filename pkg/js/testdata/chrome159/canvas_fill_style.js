// The serialization of a colour set as a canvas' fillStyle.
var context = document.createElement("canvas").getContext("2d");
["red", "#abc", "#0f08", "#00000001", "#00000033", "#00000034", "rgba(1, 2, 3, 0.5)", "rgba(1, 2, 3, 0.999)", "rgba(1, 2, 3, 0.998)", "rgb(1 2 3 / 0.123456)", "transparent", "hsla(200, 30%, 40%, .3)"].forEach(function(color) {
  context.fillStyle = color;
  log(color + " = " + context.fillStyle);
});
