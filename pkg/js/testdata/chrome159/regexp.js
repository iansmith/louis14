// Regular expressions with characters above U+FFFF, which are two surrogates
// without the u flag, and the groups and escapes that are not ECMAScript's.
function show(name, f) {
	var r;
	try { r = f(); } catch (e) { log(name + ": " + e.name); return; }
	log(name + ": " + JSON.stringify(r) + (r && r.index !== undefined ? " at " + r.index : ""));
}
show("set", function () { return /[😀]/.exec("x😀"); });
show("set, u", function () { return /[😀]/u.exec("x😀"); });
show("negated set", function () { return /[^😀]/.exec("😀x"); });
show("ranges", function () { return /[\ud800-\udbff][\udc00-\udfff]/.exec("x😁y"); });
show("set, replace", function () { return "a😀b".replace(/[😀]/g, ""); });
show("set, split", function () { return "😀😁".split(/[😀]/); });
show("set, match", function () { return "😀a😁a".match(/[😀]/g); });
show("set, search", function () { return "a😀".search(/[😀]/); });
show("alternatives", function () { return /😀b|😁c/.exec("😀c😁c"); });
show("alternatives, escaped", function () { return /\uD83D\uDE00|\uD83E\uDD17/.exec("🤗"); });
show("alternatives, other", function () { return /^(?:😀|😎)$/.test("😂"); });
show("repeated", function () { return /\ud83d{2}/.exec("x\ud83d\ud83d"); });
show("in the middle", function () { return /.😀./.exec("a😀b"); });
["(?i)a", "(?>a)", "(?#c)a", "(?'n'a)", "(?n:a)", "(?i-i:a)", "(?-:a)", "(?i:a)", "(?i-s:a)", "(?<n>a)", "[(?#]"].forEach(function (p) {
	show(p, function () { return new RegExp(p).source; });
});
["\\B", "[\\B]", "[\\b]", "\\a", "\\-", "[\\-]", "\\1", "\\01", "]", "{", "a{1", "\\/", "\\x{2}", "[\\x{2}]"].forEach(function (p) {
	show(p + ", u", function () { return new RegExp(p, "u").source; });
});
