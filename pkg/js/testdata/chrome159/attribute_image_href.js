var XL = "http://www.w3.org/1999/xlink", SVG = "http://www.w3.org/2000/svg";
var good = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAYAAABytg0kAAAAEElEQVR42mNgaGD4D8YwBgAw9AX9Y9zBwwAAAABJRU5ErkJggg==";
var bad = "data:image/png;base64,AAAA";
var svg = document.body.appendChild(document.createElementNS(SVG, "svg"));
var events = [];
// Keeps louis14's event loop going until the last step.
document.documentElement.className = "reftest-wait";
function watch(e) {
  e.addEventListener("load", function() { events.push("load"); });
  e.addEventListener("error", function() { events.push("error"); });
  return e;
}
function image() { return watch(svg.appendChild(document.createElementNS(SVG, "image"))); }
function parsed() {
  var host = document.body.appendChild(document.createElement("div"));
  host.innerHTML = '<svg><image xlink:href="' + good + '"/></svg>';
  return watch(host.firstChild.firstChild);
}
var prefixed, other, changed, both;
var steps = [
  ["prefixed", function() { prefixed = image(); prefixed.setAttributeNS(XL, "xl:href", good); }],
  ["prefixed-change", function() { prefixed.setAttributeNS(XL, "xl:href", bad); }],
  ["prefixed-remove", function() { prefixed.removeAttributeNS(XL, "href"); }],
  ["no-namespace", function() { image().setAttribute("xlink:href", good); }],
  ["no-namespace-empty", function() { image().setAttribute("xlink:href", ""); }],
  ["other-namespace", function() { other = image(); other.setAttributeNS("urn:x", "href", good); }],
  ["other-namespace-crossorigin", function() { other.setAttribute("crossorigin", "anonymous"); }],
  ["parsed", function() { changed = parsed(); }],
  ["parsed-change", function() { changed.setAttribute("xlink:href", bad); }],
  ["both", function() { both = image(); both.setAttributeNS(XL, "xl:href", good); both.setAttribute("href", bad); }],
  ["both-remove-plain", function() { both.removeAttribute("href"); }],
  ["empty-prefixed", function() { image().setAttributeNS(XL, "xl:href", ""); }]
];
(function next(i) {
  if (i === steps.length) {
    document.documentElement.className = "";
    return;
  }
  steps[i][1]();
  setTimeout(function() {
    log(steps[i][0] + ":" + events.join(","));
    events = [];
    next(i + 1);
  }, 100);
})(0);
