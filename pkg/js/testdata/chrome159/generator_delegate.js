// What the consumer of a generator reads of the results of an iterator the generator delegates to: yield* hands it the
// result object itself, whose "done" is read again.
var reads;
// it(done) is an iterator whose nth result says, on its kth reading, done(n, k).
function it(done, value) {
  var n = 0;
  return { [Symbol.iterator]() { return this }, next() {
    var i = ++n, k = 0;
    return { get done() { reads.push("d" + i); return done(i, ++k) }, get value() { reads.push("v" + i); return value ? value(i) : i } };
  }, return(v) { reads.push("return"); return { done: true, value: v } } };
}
function* G(i) { try { return yield* i } catch (e) { reads.push("caught " + e); yield "after" } finally { reads.push("finally") } }
var consumers = {
  "for-of": function (g) { var r = []; for (var x of g) { r.push(x); if (r.length > 9) break; } return r },
  "for-of, break": function (g) { for (var x of g) return x },
  "spread": function (g) { return [...g] },
  "Array.from": function (g) { return Array.from(g) },
  "Set": function (g) { return [...new Set(g)] },
  "destructuring": function (g) { var [a, b, c, d] = g; return [a, b, c, d] },
  "elision": function (g) { var [, , a] = g; return a },
  "rest": function (g) { var [a, ...b] = g; return [a, b] },
  "map": function (g) { return g.map(function (x) { return x * 2 }).toArray() },
  "drop": function (g) { return g.drop(1).toArray() },
  "next": function (g) { var r = [], x; while (r.length < 9 && !(x = g.next()).done) r.push(x.value); return r },
};
var iterators = {
  "once done": function () { return it(function (n, k) { return n > 2 }) },
  "done from the 2nd reading of the 3rd": function () { return it(function (n, k) { return n > 2 && k > 1 || n > 9 }) },
  "done from the 3rd reading of the 3rd": function () { return it(function (n, k) { return n > 2 && k > 2 || n > 5 }) },
  "done throws at the 2nd reading": function () { return it(function (n, k) { if (n == 2 && k == 2) throw "D"; return n > 2 }) },
  "value throws": function () { return it(function (n, k) { return n > 2 }, function (n) { if (n == 2) throw "V"; return n }) },
};
var wraps = {
  "one": function (i) { return G(i) },
  "two": function (i) { return G(G(i)) },
  "three": function (i) { return G(G(G(i))) },
};
for (var w in wraps) for (var i in iterators) for (var c in consumers) {
  reads = [];
  var g = wraps[w](iterators[i]()), r;
  try { r = JSON.stringify(consumers[c](g)) } catch (e) { r = "threw " + e }
  var first = reads.join();
  reads = [];
  try { r += " then " + JSON.stringify(g.next()) } catch (e) { r += " then threw " + e }
  log([w, i, c].join(", ") + " => " + r + " [" + first + "] [" + reads.join() + "]");
}
// A generator that is entered again by what it delegates to.
function reenter(name) {
  var g, errors = [];
  g = (function* () { yield* { [Symbol.iterator]() { return { next() { try { g[name]() } catch (e) { errors.push(String(e)) } return { done: errors.length > 1, value: 1 } } } } } })();
  for (var x of g) {}
  log("reenter, " + name + ": " + errors.join());
}
["next", "return", "throw"].forEach(reenter);
var self = (function* () { yield* self })();
try { self.next(); log("itself") } catch (e) { log("itself: " + e) }
// An iterator without a next() that can be called.
[{}, { next: 1 }, { return() { log("return"); return {}; } }].forEach(function (iterator, i) {
	function* delegate() { try { yield* { [Symbol.iterator]() { return iterator } } } catch (e) { log("caught " + e.name); yield "after" } }
	["next", "return", "throw"].forEach(function (name) {
		var g = delegate();
		try { log("no next " + i + ", " + name + ": " + JSON.stringify(g[name]()) + JSON.stringify(g.next())) } catch (e) { log("no next " + i + ", " + name + ": threw " + e) }
	});
	log("no next " + i + ", spread: " + JSON.stringify([...delegate()]));
	try { [...(function* () { yield* { [Symbol.iterator]() { return iterator } } })()] } catch (e) { log("no next " + i + ", uncaught: " + e.name) }
});
