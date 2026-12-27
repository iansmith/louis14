// The strings of an event are UTF-16: a surrogate that is not half of a pair
// is kept, but in a USVString.
function units(s) {
  for (var codes = [], i = 0; i < s.length; i++) codes.push(s.charCodeAt(i).toString(16));
  return codes.join(" ");
}
log("type " + units(new Event("a\ud800").type));
log("CustomEvent " + units(new CustomEvent("\udfff\ud800").type));
var e = new MessageEvent("m", {origin: "\ud800", lastEventId: "a\udc00", data: "\ud801"});
log("MessageEvent " + [e.origin, e.lastEventId, e.data].map(units));
e = document.createEvent("MessageEvent");
e.initMessageEvent("\udc00", false, false, null, "\ud800", "x\udfff");
log("initMessageEvent " + [e.type, e.origin, e.lastEventId].map(units));
["d\ud800", "d\ud801", "d\ufffd", "d\ud83d\ude00"].forEach(function (type) {
  document.body.addEventListener(type, function (e) { log(units(type) + " hears " + units(e.type)); });
});
["d\ud800", "d\ud801", "d\ufffd", "d\ud83d\ude00", "d\ud802"].forEach(function (type) {
  log("dispatch " + units(type));
  document.body.dispatchEvent(new Event(type));
});
function removed() { log("a removed listener ran"); }
document.body.addEventListener("r\ud800", removed);
document.body.removeEventListener("r\ud801", removed);
document.body.dispatchEvent(new Event("r\ud800"));
document.body.removeEventListener("r\ud800", removed);
document.body.dispatchEvent(new Event("r\ud800"));
// A class name.
var p = document.createElement("p");
p.className = "\ufffd";
log("contains " + p.classList.contains("\ufffd"));
// The message of createEvent has the name as it was given.
try { document.createEvent("a\ud800"); } catch (e) { log(e.name + " " + units(e.message.split("'")[5])); }
try { document.createEvent({toString: function () { throw "T"; }}); } catch (e) { log(e); }
try { document.createEvent(Symbol()); } catch (e) { log(e.name + " " + e.message); }
