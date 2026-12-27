// The path, the targets and composedPath() of an event dispatched in a shadow
// tree.
var ids = new Map([[window, "window"], [document, "document"]]);
function name(t) { return ids.get(t) || (t && t.nodeName ? (t.id || t.nodeName) : String(t)); }
function describe(e) { return [name(e.target), name(e.currentTarget), e.eventPhase, "[" + e.composedPath().map(name) + "]"].join(" "); }
["open", "closed"].forEach(function (mode) {
  var host = document.createElement("div"); host.id = "host";
  document.body.appendChild(host);
  var root = host.attachShadow({mode: mode}); ids.set(root, "root");
  root.innerHTML = '<section id="inner"><slot id="slot"></slot></section>';
  host.innerHTML = '<b id="light"></b>';
  var inner = root.getElementById ? root.getElementById("inner") : root.querySelector("#inner"), light = host.firstChild;
  var targets = [window, document, document.body, host, root, inner, inner.firstChild, light];
  targets.forEach(function (t) {
    t.addEventListener("x", function (e) { log(" capture " + name(this) + " " + describe(e)); }, true);
    t.addEventListener("x", function (e) { log(" listener " + name(this) + " " + describe(e)); });
  });
  [[inner, false], [inner, true], [light, false], [light, true], [root, false], [root, true], [host, true]].forEach(function (c) {
    [true, false].forEach(function (bubbles) {
      var e = new Event("x", {bubbles: bubbles, composed: c[1]});
      log("# " + mode + " at " + name(c[0]) + " composed " + c[1] + " bubbles " + bubbles);
      c[0].dispatchEvent(e);
      log("after " + describe(e));
    });
  });
  host.remove();
});
// Trees in trees, of which the outer or the inner one is closed.
[["open", "closed"], ["closed", "open"]].forEach(function (modes) {
  var hosts = modes.map(function (mode, i) {
    var host = document.createElement("div"); host.id = "host" + i;
    return host;
  });
  document.body.appendChild(hosts[0]);
  var roots = modes.map(function (mode, i) {
    var root = hosts[i].attachShadow({mode: mode}); ids.set(root, "root" + i);
    if (i == 0) root.appendChild(hosts[1]);
    return root;
  });
  var leaf = roots[1].appendChild(document.createElement("i"));
  log("# " + modes);
  [leaf, roots[1], hosts[1], roots[0], hosts[0], window].forEach(function (t) {
    t.addEventListener("y", function (e) { log(" " + name(this) + " " + describe(e)); });
  });
  leaf.dispatchEvent(new Event("y", {bubbles: true, composed: true}));
  hosts[0].remove();
  leaf.dispatchEvent(new Event("y", {bubbles: true, composed: true}));
});
// A slot added in a listener does not change the path, and stopPropagation()
// in the shadow tree keeps the event from the host.
var host = document.createElement("div"), light = host.appendChild(document.createElement("b"));
host.id = "host"; light.id = "light"; document.body.appendChild(host);
var root = host.attachShadow({mode: "open"}); ids.set(root, "root");
log("# without a slot");
[light, root, host].forEach(function (t) { t.addEventListener("z", function (e) { log(" " + name(this) + " " + describe(e)); }); });
light.addEventListener("z", function () { if (!root.firstChild) root.appendChild(document.createElement("slot")).id = "slot"; });
light.dispatchEvent(new Event("z", {bubbles: true}));
log("# with a slot");
light.dispatchEvent(new Event("z", {bubbles: true}));
root.addEventListener("z", function (e) { e.stopPropagation(); });
log("# stopped in the shadow tree");
light.dispatchEvent(new Event("z", {bubbles: true}));
