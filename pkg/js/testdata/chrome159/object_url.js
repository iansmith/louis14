function err(f) { try { return String(f()); } catch (e) { return e.name + ": " + e.message; } }
var b = new Blob(["x"], {type: "text/plain"});
var u = URL.createObjectURL(b);
log(/^blob:file:\/\/\/[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/.test(u));
log(URL.createObjectURL(b) !== u);
log(new URL(u).origin + "," + new URL(u).protocol + "," + (new URL(u).href === u));
log(err(function() { return URL.createObjectURL("x"); }));
log(err(function() { return URL.createObjectURL(); }));
log(err(function() { return URL.revokeObjectURL(); }));
log(URL.revokeObjectURL(u) + "," + URL.revokeObjectURL("nonsense") + "," + URL.revokeObjectURL(u));
