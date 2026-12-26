function err(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message; } }
var r = new FileReader();
["loadstart", "progress", "load", "abort", "error", "loadend"].forEach(function(t) {
  r.addEventListener(t, function(e) { log(t + ":" + r.readyState + ":" + r.result + ":" + r.error); });
});
r.abort(); log("idle-abort:" + r.readyState);
r.readAsText(new Blob(["abc"]));
r.abort();
log("aborted:" + r.readyState + ":" + r.result + ":" + r.error);
var q = new FileReader();
q.onloadstart = function() { log("q-loadstart"); };
q.onabort = function() { log("q-abort:" + q.readyState); q.readAsText(new Blob(["after"])); log("q-reread:" + q.readyState); };
q.onload = function() { log("q-load:" + q.result); q.abort(); log("q-done-abort:" + q.readyState + ":" + q.result); };
q.onloadend = function() { log("q-loadend:" + q.readyState); };
q.readAsText(new Blob(["abc"]));
q.abort();
log("sync-end");
