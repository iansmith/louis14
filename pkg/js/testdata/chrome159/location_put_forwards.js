// window.location and document.location are [LegacyUnforgeable,
// PutForwards=href]: accessors of the object itself that script cannot
// redefine, whose setter sets location.href.
function describe(o, name) {
  var d = Object.getOwnPropertyDescriptor(o, name);
  return typeof d.get + "," + typeof d.set + "," + d.enumerable + "," + d.configurable + "," + ("value" in d) +
    "," + d.get.name + "," + d.set.name + "," + d.get.length + "," + d.set.length;
}
log(describe(window, "location"));
log(describe(document, "location"));
var loc = location;
location = "#x";
log((location === loc) + "," + typeof location + "," + location.hash);
document.location = "#y";
log((document.location === loc) + "," + typeof document.location + "," + location.hash);
window.location = "#z";
log((window.location === loc) + "," + location.hash + "," + location.href.slice(-2));
(function() { "use strict"; location = "#s"; log((location === loc) + "," + location.hash); })();
log(delete window.location);
log(delete document.location);
try { Object.defineProperty(window, "location", {value: 1}); log("defined"); } catch (e) { log(e.name); }
try { Object.defineProperty(document, "location", {value: 1}); log("defined"); } catch (e) { log(e.name); }
log((location === loc) + "," + (document.location === loc));
var d = Object.getOwnPropertyDescriptor(window, "location");
log((d.get.call(window) === loc) + "," + (d.get.call(undefined) === loc) + "," + (d.get.call(null) === loc));
try { log(d.get.call({}) === loc); } catch (e) { log(e.name + ":" + e.message); }
try { log(d.get.call(document) === loc); } catch (e) { log(e.name + ":" + e.message); }
try { d.set.call({}, "#no"); log("set"); } catch (e) { log(e.name + ":" + e.message); }
d.set.call(undefined, "#w");
log(location.hash);
var dd = Object.getOwnPropertyDescriptor(document, "location");
log(dd.get.call(document) === loc);
try { log(dd.get.call({}) === loc); } catch (e) { log(e.name + ":" + e.message); }
try { log(dd.get.call(undefined) === loc); } catch (e) { log(e.name + ":" + e.message); }
try { log(dd.get.call(window) === loc); } catch (e) { log(e.name + ":" + e.message); }
try { dd.set.call({}, "#no"); log("set"); } catch (e) { log(e.name + ":" + e.message); }
dd.set.call(document, "#v");
log(location.hash);
try { location = "http://[/"; log("set"); } catch (e) { log(e.name + ":" + e.message); }
log(location.hash);
