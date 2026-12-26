function attempt(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message; } }
function source(target) { return attempt(() => new MessageEvent("x", {source: target}).source === target); }
log("window " + source(window));
log("document " + source(document));
log("element " + source(document.body));
log("new element " + source(document.createElement("p")));
log("text " + source(document.createTextNode("t")));
log("file reader " + source(new FileReader));
log("listens " + source({addEventListener() {}}));
log("inherits an element " + source(Object.create(document.body)));
log("inherits a file reader " + source(Object.create(new FileReader)));
log("function " + source(function () {}));
log("event " + source(new MessageEvent("y")));
