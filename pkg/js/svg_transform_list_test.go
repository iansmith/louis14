package js

import "testing"

// SVGGraphicsElement.transform is an SVGAnimatedTransformList whose baseVal
// holds the transform attribute's functions only: the CSS transform
// property, from a rule or the style attribute, does not enter it
// (css-transforms/css-transforms-transformlist.html).
func TestSVGTransformBaseValExcludesCSSTransform(t *testing.T) {
	runDatasetScript(t, `<style>#r { transform: translate(10px, 10px); }</style>
		<svg><rect id="r" style="transform: translate(20px, 20px)" width="100" height="100"></rect></svg>`, `
		var r = document.getElementById("r");
		if (typeof r.transform !== "object") throw new Error("typeof transform: " + typeof r.transform);
		if (r.transform.baseVal.length !== 0) throw new Error("baseVal.length: " + r.transform.baseVal.length);
		if (r.transform.baseVal.numberOfItems !== 0) throw new Error("numberOfItems: " + r.transform.baseVal.numberOfItems);
		if (r.transform.animVal.length !== 0) throw new Error("animVal.length: " + r.transform.animVal.length);
	`)
}

// SVGTransformList.length / numberOfItems / getItem / the indexed getter
// over the transform attribute, and each SVGTransform's type, angle and
// matrix.
func TestSVGTransformListItems(t *testing.T) {
	runDatasetScript(t, `<svg><g id="g" transform="translate(10 20) rotate(90) scale(2, 3) skewX(30) matrix(1 2 3 4 5 6)"></g></svg>`, `
		function mat(m) { return [m.a, m.b, m.c, m.d, m.e, m.f].join(","); }
		var list = document.getElementById("g").transform.baseVal;
		if (list.length !== 5 || list.numberOfItems !== 5) throw new Error("length: " + list.length + " / " + list.numberOfItems);
		var tr = list.getItem(0);
		if (tr.type !== 2 || tr.type !== tr.SVG_TRANSFORM_TRANSLATE) throw new Error("translate type: " + tr.type);
		if (tr.angle !== 0) throw new Error("translate angle: " + tr.angle);
		if (mat(tr.matrix) !== "1,0,0,1,10,20") throw new Error("translate matrix: " + mat(tr.matrix));
		var rot = list[1];
		if (rot.type !== 4 || rot.type !== rot.SVG_TRANSFORM_ROTATE) throw new Error("rotate type: " + rot.type);
		if (rot.angle !== 90) throw new Error("rotate angle: " + rot.angle);
		if (Math.abs(rot.matrix.b - 1) > 1e-9 || Math.abs(rot.matrix.c + 1) > 1e-9) throw new Error("rotate matrix: " + rot.matrix.b + " " + rot.matrix.c);
		var sc = list.getItem(2);
		if (sc.type !== 3 || sc.matrix.a !== 2 || sc.matrix.d !== 3) throw new Error("scale: " + sc.type + " " + sc.matrix.a + " " + sc.matrix.d);
		if (list[3].type !== 5 || list[3].angle !== 30) throw new Error("skewX: " + list[3].type + " " + list[3].angle);
		var mx = list[4];
		if (mx.type !== 1 || mx.type !== mx.SVG_TRANSFORM_MATRIX) throw new Error("matrix type: " + mx.type);
		if (mat(mx.matrix) !== "1,2,3,4,5,6") throw new Error("matrix values: " + mat(mx.matrix));
		if (list[5] !== undefined) throw new Error("list[5]: " + list[5]);
		if (Object.keys(list).join(",") !== "0,1,2,3,4") throw new Error("keys: " + Object.keys(list));
		var name = "";
		try { list.getItem(5); } catch (e) { name = e.name; }
		if (name !== "IndexSizeError") throw new Error("getItem(5) exception: " + name);
		// unsigned long conversion: NaN and the infinities are 0, and the
		// rest is modulo 2^32.
		if (list.getItem(Infinity) !== tr || list.getItem(NaN) !== tr || list.getItem(4294967297) !== rot || list.getItem("2") !== sc) throw new Error("getItem index conversion");
		name = "";
		try { list.getItem(-1); } catch (e) { name = e.name; }
		if (name !== "IndexSizeError") throw new Error("getItem(-1) exception: " + name);
		// Only an array index is an indexed property.
		if (list["01"] !== undefined || list["+1"] !== undefined || "01" in list) throw new Error("non-canonical index resolves");
	`)
}

// The SVGAnimatedTransformList and its baseVal are the same objects at
// each read, an item's tear-off is the same while the attribute stands,
// and the list follows the attribute: a new value replaces the items, a
// value that does not parse or a removed attribute empties the list.
func TestSVGTransformListFollowsAttribute(t *testing.T) {
	runDatasetScript(t, `<svg><rect id="r" transform="scale(2)"></rect></svg>`, `
		var r = document.getElementById("r");
		if (r.transform !== r.transform) throw new Error("transform is not the same object");
		var list = r.transform.baseVal;
		if (list !== r.transform.baseVal) throw new Error("baseVal is not the same object");
		if (r.transform.animVal !== r.transform.animVal) throw new Error("animVal is not the same object");
		if (r.transform.animVal === list) throw new Error("animVal is baseVal");
		if (list.getItem(0) !== list[0]) throw new Error("item tear-off is not the same object");
		if (list[0].matrix !== list[0].matrix) throw new Error("matrix is not the same object");
		r.setAttribute("transform", "translate(1) rotate(2)");
		if (list.length !== 2 || list[0].type !== 2 || list[1].angle !== 2) throw new Error("after setAttribute: " + list.length);
		r.setAttribute("transform", "translate(1) bogus(2)");
		if (list.length !== 0) throw new Error("after an invalid value: " + list.length);
		r.setAttribute("transform", "skewY(5)");
		if (list.length !== 1 || list[0].type !== 6) throw new Error("after skewY: " + list.length);
		r.removeAttribute("transform");
		if (list.length !== 0) throw new Error("after removeAttribute: " + list.length);
		r.transform = 5;
		r.transform.baseVal = 5;
		if (r.transform.baseVal !== list) throw new Error("transform or baseVal was replaced by assignment");
	`)
}

// transform is on the SVGGraphicsElement interfaces and SVGClipPathElement,
// and on no other element. (gradientTransform and patternTransform, the
// other SVGAnimatedTransformList attributes, are not exposed: LOU-593 covers
// transform only.)
func TestSVGTransformOnlyOnTransformableElements(t *testing.T) {
	runDatasetScript(t, `<div id="div" transform="scale(2)"></div>
		<svg id="svg"><defs id="defs"><clipPath id="clip"></clipPath><linearGradient id="grad"></linearGradient><mask id="mask"></mask></defs>
		<g id="g"></g><path id="path"></path><text id="text"><tspan id="tspan"></tspan></text><foreignObject id="fo"></foreignObject><use id="use"></use></svg>`, `
		["svg", "defs", "clip", "g", "path", "text", "tspan", "fo", "use"].forEach(function (id) {
			var el = document.getElementById(id);
			if (!("transform" in el)) throw new Error("no transform in " + id);
			if (Object.keys(el).indexOf("transform") < 0) throw new Error("transform is not enumerated on " + id);
			if (el.transform.baseVal.length !== 0) throw new Error(id + " baseVal.length: " + el.transform.baseVal.length);
		});
		["div", "grad", "mask"].forEach(function (id) {
			var el = document.getElementById(id);
			if ("transform" in el || el.transform !== undefined || Object.keys(el).indexOf("transform") >= 0) throw new Error("transform on " + id);
		});
	`)
}
