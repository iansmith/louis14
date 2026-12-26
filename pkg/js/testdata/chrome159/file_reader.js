function err(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message; } }
var r = new FileReader();
log(r.readyState + "," + r.result + "," + r.error + "," + FileReader.EMPTY + FileReader.LOADING + FileReader.DONE + "," + r.EMPTY + r.LOADING + r.DONE);
log(Object.prototype.toString.call(r) + "," + (r instanceof FileReader) + "," + typeof FileReader + FileReader.length);
log(r.onload + "," + r.onloadstart + "," + r.onprogress + "," + r.onabort + "," + r.onerror + "," + r.onloadend);
["loadstart", "progress", "load", "abort", "error", "loadend"].forEach(function(t) {
  r.addEventListener(t, function(e) {
    log(t + ":" + r.readyState + ":" + r.result + ":" + e.loaded + "/" + e.total + ":" + e.lengthComputable + ":" + (e.target === r) + ":" + (this === r) + ":" + e.type + ":" + e.bubbles);
  });
});
r.onload = function(e) { log("onload:" + (this === r) + ":" + (r.onload === arguments.callee)); };
log(r.readAsDataURL(new Blob(["hello"], {type: "text/plain"})));
log("after:" + r.readyState + ":" + r.result);
log(err(function() { r.readAsDataURL(new Blob(["x"])); }));
log(err(function() { new FileReader().readAsDataURL("x"); }));
log(err(function() { new FileReader().readAsDataURL(); }));
log(err(function() { return FileReader(); }));
var empty = new FileReader();
empty.onload = function() {
  log("empty:" + empty.result);
  var t = new FileReader();
  t.onloadend = function() {
    log("text:" + t.result);
    var a = new FileReader();
    a.onload = function() {
      log("buffer:" + Object.prototype.toString.call(a.result) + a.result.byteLength + ":" + (a.result === a.result));
      var s = new FileReader();
      s.onload = function() {
        log("binary:" + s.result.length + ":" + s.result.charCodeAt(0) + "," + s.result.charCodeAt(1));
        var again = new FileReader(), n = 0;
        again.onload = function(event) {
          log("again:" + again.result);
          if (++n == 1) { again.readAsText(new Blob(["second"])); log("restart:" + again.readyState + ":" + again.result); }
          else setTimeout(function() { log("after the event:" + (event.target === again) + ":" + event.currentTarget + ":" + event.eventPhase); });
        };
        again.readAsText(new Blob(["first"]));
      };
      s.readAsBinaryString(new Blob([new Uint8Array([0xff, 0x41])]));
    };
    a.readAsArrayBuffer(new Blob(["abc"]));
  };
  t.readAsText(new Blob(["h\u00e9llo"]));
};
empty.readAsDataURL(new Blob([]));
log("sync-end");
