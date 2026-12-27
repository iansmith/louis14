// A clone keeps a surrogate that is not half of a pair, wherever the string is.
addEventListener("message", function (e) {
  var d = e.data;
  log(JSON.stringify(d instanceof DOMException || d instanceof Error ? [d.constructor.name, d.name, d.message] : d instanceof Map ? Array.from(d) : d));
});
[new DOMException("a\ud800", "NotFoundError"), new DOMException("\udc00", "N\ud800"), new DOMException("\ud83d\ude00\ud83d"), new Error("e\ud800"),
  "s\udfff", ["\ud800"], {"k\ud800": "v\ud800"}, new String("o\ud800"), new Map([["m\ud800", "\udc00m"]])].forEach(function (v) { postMessage(v, "*"); });
