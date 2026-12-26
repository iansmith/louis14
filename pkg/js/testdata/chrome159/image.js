var png = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAQAAAADCAYAAAC09K7GAAAAEklEQVR4nGJiQAOEBQABAAD//wD/AAeIzj6EAAAAAElFTkSuQmCC";
function dims(img) {
  return [img.width, img.height, img.naturalWidth, img.naturalHeight, img.complete].join(",");
}
var fresh = new Image();
log("new:" + dims(fresh) + ":" + JSON.stringify(fresh.src));
log("sized:" + dims(new Image(7, 9)));
var attr = document.createElement("img");
attr.setAttribute("width", "20");
attr.setAttribute("height", "abc");
log("attr:" + dims(attr));
var empty = document.createElement("img");
empty.setAttribute("src", "");
log("empty:" + dims(empty) + ":" + (empty.src === location.href) + ":" + JSON.stringify(empty.getAttribute("src")));
var relative = document.createElement("img");
relative.setAttribute("src", "a/../b.png?q#f");
log("relative:" + (relative.src === new URL("b.png?q#f", location.href).href) + ":" + relative.getAttribute("src"));
var bad = document.createElement("img");
bad.setAttribute("src", " http://[bad ");
log("bad:" + JSON.stringify(bad.src));
bad.setAttribute("src", " \n" + png + "\t ");
log("spaces:" + (bad.src === png));
var first = new Image();
first.src = png;
log("first-sync:" + dims(first));
first.onload = function() {
  log("first-load:" + dims(first));
  var second = new Image();
  second.onload = function() {
    log("second-load:" + dims(second));
    var host = document.createElement("div");
    host.innerHTML = '<img id="plain" src="' + png + '">' +
        '<img id="styled" style="width: 40px; height: 30px" src="' + png + '">' +
        '<img id="hidden" style="display: none" src="' + png + '">' +
        '<img id="hiddenattr" style="display: none" width="11" src="' + png + '">' +
        '<img id="attrs" width="8" height="12" src="' + png + '">';
    document.body.appendChild(host);
    ["plain", "styled", "hidden", "hiddenattr", "attrs"].forEach(function(id) {
      log(id + ":" + dims(document.getElementById(id)));
    });
    var cleared = document.getElementById("plain");
    cleared.removeAttribute("src");
    log("cleared:" + dims(cleared));
    second.width = 13;
    log("setwidth:" + second.getAttribute("width") + ":" + second.width);
  };
  second.src = png;
  log("second-sync:" + dims(second));
  var sized = new Image(5);
  sized.src = png;
  log("sized-sync:" + dims(sized));
};
