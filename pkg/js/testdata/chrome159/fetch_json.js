// json() parses with the engine's own parser and rejects with the engine's
// own SyntaxError, whatever the page made of JSON.parse and SyntaxError. The
// messages are the script engine's own and are not compared.
var Orig = SyntaxError;
SyntaxError = function() { this.fake = true; };
JSON.parse = function() { return 7; };
function rejected(label) {
  return function(e) { log(label + ":" + (e instanceof Orig) + ":" + e.name + ":" + e.fake); };
}
fetch("data:text/plain,%7B").then(function(r) { return r.json(); })
.catch(rejected("bad")).then(function() { return fetch("data:text/plain,%7B%22a%22%3A1%7D"); })
.then(function(r) { return r.json(); })
.then(function(v) { log("good:" + typeof v + ":" + v.a); return fetch("data:text/plain,"); })
.then(function(r) { return r.json(); })
.catch(rejected("zero")).then(function() { return fetch("data:text/plain,%5B1%2C"); })
.then(function(r) { return r.json(); })
.catch(rejected("cut"));
