// getComputedStyle and computedStyleMap() for a property declared under an
// alias, asked for by the alias and by the property's name.
var sheet = document.createElement("style");
sheet.textContent = "#aliases { -webkit-box-shadow: rgb(1, 2, 3) 1px 1px 2px 0px; -webkit-box-sizing: border-box;" +
  " -webkit-background-size: 5px 6px; -webkit-background-origin: content-box; -webkit-clip-path: circle(5px);" +
  " -webkit-mask-size: 4px 5px; -webkit-order: 3; -webkit-flex-grow: 2; -webkit-opacity: 0.5;" +
  " -webkit-transform-origin: 1px 2px; -webkit-shape-margin: 4px; -webkit-user-select: none; -epub-word-break: break-all;" +
  " word-wrap: break-word; -webkit-filter: blur(2px); grid-row-gap: 7px }";
document.head.appendChild(sheet);
var element = document.createElement("div");
element.id = "aliases";
document.body.appendChild(element);
var style = getComputedStyle(element), map = element.computedStyleMap();
[["-webkit-box-shadow", "box-shadow"], ["-webkit-box-sizing", "box-sizing"], ["-webkit-background-size", "background-size"],
  ["-webkit-background-origin", "background-origin"], ["-webkit-clip-path", "clip-path"], ["-webkit-mask-size", "mask-size"],
  ["-webkit-order", "order"], ["-webkit-flex-grow", "flex-grow"], ["-webkit-opacity", "opacity"],
  ["-webkit-transform-origin", "transform-origin"], ["-webkit-shape-margin", "shape-margin"], ["-webkit-user-select", "user-select"],
  ["-epub-word-break", "word-break"], ["word-wrap", "overflow-wrap"], ["-webkit-filter", "filter"], ["grid-row-gap", "row-gap"]
].forEach(function(names) {
  names.forEach(function(name) { log(name + "=" + style.getPropertyValue(name) + "|" + map.get(name)); });
});
log("background=" + style.background);
