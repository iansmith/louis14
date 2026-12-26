var png = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAQAAAADCAYAAAC09K7GAAAAEklEQVR4nGJiQAOEBQABAAD//wD/AAeIzj6EAAAAAElFTkSuQmCC";
var other = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==";
var broken = "data:image/png;base64,AAAA";
function state(img) {
  return img.complete + "," + img.naturalWidth;
}
// None of the images below is asked for its state before its event: the
// request of a clone, and of an element the fragment parser made, starts when
// the element gets its attributes.
var source = new Image();
source.src = png;
window.addEventListener("load", function() {
  log("window-load:" + state(source));
  setTimeout(function() {
    var clone = source.cloneNode();
    clone.onload = function() {
      log("clone-load:" + state(clone));
      var host = document.createElement("div");
      host.innerHTML = '<img src="' + png + '">';
      var parsed = host.firstChild;
      parsed.onload = function() {
        log("parsed-load:" + state(parsed));
        host.innerHTML = '<img src="' + other + '">';
        var fresh = host.firstChild;
        fresh.onload = function() {
          log("fresh-load:" + state(fresh));
          host.innerHTML = '<p><img src="' + broken + '"></p>';
          var bad = host.firstChild.firstChild;
          bad.onerror = function() {
            log("parsed-error:" + state(bad));
            var badClone = host.cloneNode(true).firstChild.firstChild;
            badClone.onerror = function() {
              log("clone-error:" + state(badClone));
              templates();
            };
          };
        };
      };
    };
  }, 0);
});
function templates() {
  var template = document.createElement("template");
  template.innerHTML = '<img src="' + png + '">';
  var inert = template.content.firstChild;
  var fired = "";
  inert.onload = function() { fired += "inert "; };
  var inertClone = inert.cloneNode();
  inertClone.onload = function() { fired += "inertClone "; };
  var imported = document.importNode(inert);
  imported.onload = function() {
    log("imported-load:" + state(imported));
    var sync = source.cloneNode();
    log("clone-sync:" + state(sync));
    // An image of a document that is not active requests nothing, whatever
    // sets its source.
    inert.src = other;
    setTimeout(function() {
      log("inert:" + JSON.stringify(fired) + ":" + state(inert) + ":" + state(inertClone));
    }, 0);
  };
}
