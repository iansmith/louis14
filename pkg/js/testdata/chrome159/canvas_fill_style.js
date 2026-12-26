// The serialization of a colour set as a canvas' fillStyle.
var context = document.createElement("canvas").getContext("2d");
["red", "#abc", "#0f08", "#00000001", "#00000033", "#00000034", "rgba(1, 2, 3, 0.5)", "rgba(1, 2, 3, 0.999)", "rgba(1, 2, 3, 0.998)", "rgb(1 2 3 / 0.123456)", "transparent", "hsla(200, 30%, 40%, .3)"].forEach(function(color) {
  context.fillStyle = color;
  log(color + " = " + context.fillStyle);
});

// The parser rounds some alphas to 8 bits before it is asked for the text.
["rgb(1 2 3 / A)", "rgba(1, 2, 3, A)", "hsl(200 30% 40% / A)", "hsla(200, 30%, 40%, A)"].forEach(function(color) {
  ["0.1%", "50%", "99.7%", "99.8%", "99.9%", "99.95%", "100%", ".001", ".5", ".997", ".998", ".999", ".9995", "1"].forEach(function(alpha) {
    context.fillStyle = color.replace("A", alpha);
    log(color.replace("A", alpha) + " = " + context.fillStyle);
  });
});
