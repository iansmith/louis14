// The path of a popover's beforetoggle event, which ends where a listener
// would see the popover and the event's source as one node, and the target and
// the source for each listener on it.
var ids = new Map([[window, "window"], [document, "document"]]);
function name(t) { return ids.get(t) || (t ? t.id || t.nodeName : String(t)); }
function tree(id, markup, parent, mode) {
  var host = document.createElement("div"); host.id = id;
  (parent || document.body).appendChild(host);
  var root = host.attachShadow({mode: mode || "open"}); ids.set(root, id + "-root");
  root.innerHTML = markup;
  return root;
}
function show(what, popover, source, toggle) {
  log("# " + what);
  var event;
  function listener(e) {
    event = e;
    log(name(this) + " target " + name(e.target) + " source " + name(e.source) + " [" + e.composedPath().map(name) + "]");
  }
  var targets = [window, document];
  for (var n = popover; n && n !== document; n = n.assignedSlot || n.parentNode || n.host) targets.push(n);
  targets.forEach(function (t) { t.addEventListener("beforetoggle", listener, true); });
  if (toggle) popover.togglePopover({source: source});
  else popover.showPopover({source: source});
  log("after: target " + name(event.target) + " source " + name(event.source) + " [" + event.composedPath() + "]");
  targets.forEach(function (t) { t.removeEventListener("beforetoggle", listener, true); });
  popover.hidePopover();
}
var markup = '<button id="button"></button><div id="pop" popover></div>';
var a = tree("a", markup), b = tree("b", markup), pop = a.getElementById("pop");
var button = document.createElement("button"); button.id = "outside"; document.body.appendChild(button);
var inner = tree("inner", markup, a);
show("source in the popover's tree", pop, a.getElementById("button"));
show("source in the document", pop, button);
show("source is the host", pop, a.host);
show("source is the popover", pop, pop);
show("source in a tree in the popover's", pop, inner.getElementById("button"));
show("source in another tree", pop, b.getElementById("button"));
show("source in the tree around the popover's", inner.getElementById("pop"), a.getElementById("button"));
show("source in the document, popover two trees in", inner.getElementById("pop"), button);
var light = document.createElement("div"); light.id = "light"; light.popover = "auto";
var c = tree("c", '<button id="button"></button><slot id="slot"></slot>'); c.host.appendChild(light);
show("source in the tree of the popover's slot", light, c.getElementById("button"));
show("source is the popover, in the document", light, light);
show("no source", pop);
// The source is in a tree inside the popover.
["open", "closed"].forEach(function (mode) {
  var root = tree("host-" + mode, markup, document.body, mode), what = "source in the popover's own " + mode + " tree";
  var host = document.getElementById("host-" + mode); host.popover = "auto";
  show(what, host, root.getElementById("button"));
  show(what + ", togglePopover", host, root.getElementById("button"), true);
  show(what + ", two trees down", host, tree("deep-" + mode, markup, root, mode).getElementById("button"));
});
var within = tree("within", markup, a), withinHost = a.getElementById("within"); withinHost.popover = "auto";
show("source in the popover's own tree, popover in a tree", withinHost, within.getElementById("button"));
show("source in the popover's own tree, popover in a tree, togglePopover", withinHost, within.getElementById("button"), true);
var slotted = tree("slotted", markup, c.host).host; slotted.popover = "auto";
show("source in the popover's own tree, popover slotted", slotted, slotted.shadowRoot.getElementById("button"));
