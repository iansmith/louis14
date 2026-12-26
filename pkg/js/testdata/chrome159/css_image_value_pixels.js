// CSSImageValue as the image source of drawImage and createPattern: each
// case is a 12x10 canvas that run() hands to record(name, canvas) once it is
// painted. The page is served with the files of css_image_value_pixels/ in
// its directory; `other` is that directory at another origin. plain.png is
// 4x3 with twelve different pixels, rot.png the same bitmap with an EXIF
// orientation of 6, and size.svg 4x3 in two halves.
//
// A case named "... pending" or "... again" says when it was painted: Chrome
// draws nothing for an image that has not loaded.
var base = location.href.replace(/[^\/]*$/, "");
var data = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAQAAAADCAIAAAA7ljmRAAAAMElEQVR42mPgEmFwE2FoEmHYJ8LAwJXC4JYi0pSisS/FhoFrC4PbFo2mLQH7tlQAAJrrCsmzMveOAAAAAElFTkSuQmCC";
var dataSVG = "data:image/svg+xml,%3Csvg xmlns=%27http://www.w3.org/2000/svg%27 width=%274%27 height=%273%27%3E%3Crect width=%272%27 height=%273%27 fill=%27rgb(40,30,0)%27/%3E%3Crect x=%272%27 width=%272%27 height=%273%27 fill=%27rgb(220,210,200)%27/%3E%3C/svg%3E";
var sheet = document.createElement("style");
sheet.textContent = ".rule { background-image: url(plain.png?rule) } .toggled { background-image: url(plain.png?toggled) }";
document.head.appendChild(sheet);

function element(css, className) {
  var e = document.createElement("div");
  e.style.cssText = css;
  e.className = className || "";
  document.body.appendChild(e);
  return e;
}
function background(url, rest) { return element('background-image: url("' + url + '");' + (rest || "")); }
function value(e, property) { return e.computedStyleMap().get(property || "background-image"); }

function run(record) {
  function paint(name, draw, orientation) {
    var canvas = document.createElement("canvas");
    canvas.width = 12;
    canvas.height = 10;
    canvas.style.imageOrientation = orientation || "from-image";
    // The canvas has a computed style only in the document.
    document.body.appendChild(canvas);
    draw(canvas.getContext("2d"));
    record(name, canvas);
  }
  function paint1(name, v) { paint(name, function(c) { c.drawImage(v, 1, 1); }); }

  // Images of the first style: loaded with the document.
  var urls = {plain: base + "plain.png", rot: base + "rot.png", otherPlain: other + "plain.png", otherRot: other + "rot.png",
    size: base + "size.svg", otherSize: other + "size.svg", noSize: base + "noSize.svg", ratio: base + "ratio.svg", wOnly: base + "wOnly.svg", wRatio: base + "wRatio.svg",
    zero: base + "zero.svg", broken: base + "broken.png", missing: base + "missing.png", empty: "", dataPNG: data, dataSVG: dataSVG};
  var elements = {};
  for (var key in urls) elements[key] = background(urls[key]);
  var layers = element("background-image: none, url(rot.png), url(plain.png)");
  var other3 = element("list-style-image: url(plain.png?list); border-image-source: url(plain.png?border); shape-outside: url(plain.png?shape)");
  var removed = background(base + "plain.png?removed"), removedValue = value(removed);
  removed.remove();
  var hiddenBox = background(base + "plain.png?hidden", "visibility: hidden");
  element("", "rule");
  var toggled = element("", "toggled");
  var none = background(base + "plain.png?none", "display: none"), noneData = background(data, "display: none");
  var noneRule = element("display: none", "rule");
  var noneParent = element("display: none");
  noneParent.innerHTML = '<div class="rule"></div>';
  var image = new Image();
  image.src = base + "plain.png?img";
  paint1("first plain pending", value(elements.plain));
  paint1("first data", value(elements.dataPNG));

  window.addEventListener("load", function() {
    for (var key in urls) {
      ["from-image", "none"].forEach(function(orientation) {
        if (orientation === "none" && !/rot|plain/i.test(key)) return;
        var v = value(elements[key]), name = key + " " + orientation + " ";
        paint(name + "drawImage", function(c) { c.drawImage(v, 1, 1); }, orientation);
        paint(name + "drawImage scaled", function(c) { c.drawImage(v, 1, 1, 8, 6); }, orientation);
        paint(name + "drawImage part", function(c) { c.drawImage(v, 1, 1, 2, 1, 1, 1, 2, 1); }, orientation);
        ["repeat", "no-repeat"].forEach(function(repetition) {
          paint(name + repetition, function(c) {
            c.fillStyle = c.createPattern(v, repetition);
            c.fillRect(0, 0, 12, 10);
          }, orientation);
        });
      });
    }
    layers.computedStyleMap().getAll("background-image").slice(1).forEach(function(v, i) { paint1("layer " + (i + 1), v); });
    ["list-style-image", "border-image-source", "shape-outside"].forEach(function(property) { paint1(property, value(other3, property)); });
    paint1("removed element", removedValue);
    paint1("visibility: hidden", value(hiddenBox));
    paint1("display: none", value(none));
    paint1("display: none, data", value(noneData));
    paint1("display: none, a loaded rule", value(noneRule));
    paint1("in display: none, a loaded rule", value(noneParent.firstChild));
    toggled.style.display = "none";
    paint1("display: none since", value(toggled));

    // A URL of a style that changes now.
    paint1("new data", value(background(data + "#new")));
    paint1("new data SVG", value(background(dataSVG)));
    paint1("new element, loaded URL", value(background(urls.plain)));
    paint1("new element, loaded URL with a fragment", value(background(urls.plain + "#f")));
    paint1("new element, URL an img loaded", value(background(image.src)));
    var late = background(base + "plain.png?late"), held = value(late), pattern;
    paint1("late pending", held);
    paint("late pattern", function(c) {
      pattern = c.createPattern(held, "repeat");
      c.fillStyle = pattern;
      c.fillRect(0, 0, 12, 10);
    });
    var unread = background(base + "plain.png?unread");
    var shared = background(base + "plain.png?shared"), sharedImage = new Image();
    paint1("shared with an img, pending", value(shared));
    sharedImage.onload = function() { paint1("shared with an img, in its load event", value(shared)); };
    sharedImage.src = base + "plain.png?shared";
    Promise.resolve().then(function() { paint1("late in a microtask, pending", held); });
    setTimeout(function() {
      paint1("set in a later task, pending", value(background(base + "plain.png?later")));
      paint1("late, held value again", held);
      paint1("late again", value(late));
      paint("late pattern, made pending, again", function(c) {
        c.fillStyle = pattern;
        c.fillRect(0, 0, 12, 10);
      });
      paint1("late, not read before", value(unread));
    }, 1500);
  });
}
