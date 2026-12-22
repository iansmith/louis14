package js

import "testing"

// A :dir() selector matched from script reads slot assignment as the DOM
// now has it, with no style pass in between: SelectorChecker recalculates
// dirty slot assignments in kQueryingRules mode (core/css/
// selector_checker.cc:2988-2997 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestDirSelectorFromScriptReadsCurrentSlotAssignment(t *testing.T) {
	runDatasetScript(t, `<div id="host"></div>`, checkAndThrowsScript+`
		var host = document.getElementById("host");
		var root = host.attachShadow({mode: "open"});
		var slot = document.createElement("slot");
		slot.setAttribute("dir", "auto");
		var inner = document.createElement("b");
		slot.appendChild(inner);
		root.appendChild(slot);

		check(slot.matches(":dir(ltr)"), true, "matches, nothing assigned");
		host.appendChild(document.createTextNode("\u05e9"));
		check(slot.matches(":dir(rtl)"), true, "matches, rtl text assigned");
		check(inner.matches(":dir(rtl)"), true, "matches on a child of the slot");
		check(inner.closest(":dir(rtl)"), inner, "closest");
		check(root.querySelector(":dir(rtl)"), slot, "querySelector");
		check(root.querySelectorAll(":dir(rtl)").length, 2, "querySelectorAll");

		host.firstChild.data = "abc";
		check(slot.matches(":dir(rtl)"), false, "matches, ltr text assigned");
		host.removeChild(host.firstChild);
		host.appendChild(document.createTextNode("\u05e9"));
		check(root.querySelector(":dir(rtl)"), slot, "querySelector after a change");
		host.removeChild(host.firstChild);
		check(inner.closest(":dir(rtl)"), null, "closest, nothing assigned");
	`)
}
