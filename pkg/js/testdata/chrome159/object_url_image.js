// A 4x3 PNG.
var bytes = new Uint8Array([137,80,78,71,13,10,26,10,0,0,0,13,73,72,68,82,0,0,0,4,0,0,0,3,8,6,0,0,0,180,244,174,198,0,0,0,18,73,68,65,84,120,156,98,98,64,3,132,5,0,1,0,0,255,255,0,255,0,7,136,206,62,132,0,0,0,0,73,69,78,68,174,66,96,130]);
var url = URL.createObjectURL(new Blob([bytes], {type: "image/png"}));
var img = new Image();
img.onerror = function() { log("error"); };
img.onload = function() {
  log("load:" + img.naturalWidth + "x" + img.naturalHeight + ":" + (img.src === url));
  var cached = new Image();
  cached.src = url;
  log("cached:" + cached.complete);
  URL.revokeObjectURL(url);
  var revoked = new Image();
  revoked.onload = function() { log("revoked:load"); };
  revoked.onerror = function() { log("revoked:error"); };
  revoked.src = url;
  log("revoked-sync:" + revoked.complete);
};
img.src = url;
log("sync:" + img.complete);
var text = URL.createObjectURL(new Blob(["not an image"]));
var broken = new Image();
broken.onload = function() { log("text:load"); };
broken.onerror = function() { log("text:error:" + broken.naturalWidth + ":" + broken.complete); };
broken.src = text;
