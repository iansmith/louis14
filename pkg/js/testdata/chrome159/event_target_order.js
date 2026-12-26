// At an event target that is no node, the listeners run in the order they were
// added, whether they capture or not. What the event has after its dispatch.
function describe(e, target) {
	return [e.eventPhase, e.currentTarget === target, e.target === target, e.target === document, e.srcElement === e.target, e.isTrusted].join(" ");
}
function listen(name, target, then) {
	target.addEventListener("load", function (e) {
		log(name + " listener " + describe(e, target));
		setTimeout(function () { log(name + " later " + describe(e, target)); then(); }, 0);
	});
	target.addEventListener("load", function () { log(name + " capture"); }, true);
	target.addEventListener("load", function () { log(name + " second listener"); });
	target.addEventListener("load", function () { log(name + " second capture"); }, true);
}
listen("window", window, function () {
	var reader = new FileReader();
	listen("reader", reader, function () {});
	reader.readAsText(new Blob(["x"]));
});
