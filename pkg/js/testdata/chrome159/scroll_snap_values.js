// The specified and the computed values of the scroll snap properties.
const parent = document.createElement("div"), child = document.createElement("div");
parent.append(child);
document.body.append(parent);
parent.style.fontSize = "20px";

// Whether each value parses, and how one that does serializes, specified and
// computed.
function values(property, ...list) {
	for (const value of list) {
		child.style.cssText = "";
		child.style.setProperty(property, value);
		const specified = child.style.getPropertyValue(property);
		log(property + ": " + value + " -> " +
			(specified ? specified + " | " + getComputedStyle(child).getPropertyValue(property) : "invalid"));
	}
}
values("scroll-snap-type", "none", "x", "Y Mandatory", "both proximity", "block mandatory", "inline", "pair mandatory",
	"none mandatory", "mandatory", "mandatory x", "x y", "x mandatory proximity", "x var(--none, mandatory)", "inherit");
values("scroll-snap-align", "none", "start", "START End", "center center", "none start", "start end center", "left", "unset");
values("scroll-snap-stop", "normal", "Always", "before", "always normal");
values("scroll-padding-top", "auto", "10px", "1em", "20%", "-1px", "0", "5", "calc(10% + 5px)", "none", "1px 2px");
values("scroll-margin-top", "10px", "-1em", "20%", "auto", "0", "5", "calc(1em - 30px)", "calc(1em + 5%)");
values("scroll-padding", "auto", "1px 2px", "1px auto 3%", "1px 2px 3px 4px", "1px 2px 3px 4px 5px", "1px -2px");
values("scroll-margin", "1px", "1px 2px 1px 2px", "1px 2px 3px", "1px 5%", "-4px", "inherit");
values("scroll-padding-block", "1px", "1px auto", "1px 2px 3px");
values("scroll-padding-inline", "10% 2px", "3px 3px", "-3px");
values("scroll-padding-inline-start", "3px", "-3px");
values("scroll-margin-inline", "1px 2px", "1px 1px", "1%");
values("scroll-margin-block", "-1px");
values("scroll-margin-block-end", "2em", "2%");
// A value with an env() is kept as written, whatever is substituted for it; an
// env() without a name is invalid.
values("scroll-padding-top", "env(safe-area-inset-top)", "calc(env(safe-area-inset-top, 3px) + 5px)");
values("scroll-padding", "env(safe-area-inset-top) 2px");
values("scroll-margin", "1px ENV(nope, 2px)");
values("scroll-margin-top", "env(nope)", "env(nope, red)", "env()");
values("scroll-snap-type", "env(nope, x) mandatory");
values("width", "env(nope, 3px)", "env(nope, red)", "env()");
// A CSS-wide keyword is a whole value, not a part of one.
values("scroll-snap-type", "Unset", "x inherit");
values("scroll-margin-top", "INHERIT");
values("scroll-margin", "Inherit", "1px inherit", "inherit inherit", "initial 1px");
values("scroll-padding-block", "1px unset", "revert");

// The computed values under a style.
function computed(cssText, ...properties) {
	child.style.cssText = cssText;
	const style = getComputedStyle(child);
	log(cssText.replaceAll(";", " ") + " -> " + properties.map(p => style.getPropertyValue(p)).join(", "));
}
const margins = ["top", "right", "bottom", "left"].map(side => "scroll-margin-" + side);
const paddings = margins.map(p => p.replace("margin", "padding"));
const snap = ["scroll-snap-type", "scroll-snap-align", "scroll-snap-stop"];
computed("", ...margins, ...paddings, ...snap, "scroll-margin", "scroll-padding", "scroll-margin-block", "scroll-padding-inline",
	"scroll-margin-inline-start", "scroll-padding-block-end");
computed("scroll-margin:1px 2px 3px 4px;scroll-padding:5px 6% 7px auto", ...margins, ...paddings, "scroll-margin", "scroll-padding",
	"scroll-margin-block-start", "scroll-margin-inline-end", "scroll-padding-inline", "scroll-padding-block");
computed("writing-mode:vertical-rl;direction:rtl;scroll-margin-block:1px 2px;scroll-margin-inline:3px 4px;scroll-padding-block:5px 6px;scroll-padding-inline:7px 8px",
	...margins, ...paddings, "scroll-margin-inline-start");
computed("direction:rtl;scroll-margin-inline-start:9px;scroll-padding-inline-end:8px", ...margins, ...paddings);
computed("scroll-margin-left:5px;scroll-margin-inline-start:10px", ...margins);
computed("scroll-margin-inline-start:10px;scroll-margin-left:5px", ...margins);
computed("scroll-margin-inline-start:10px;scroll-margin:5px", ...margins);
computed("scroll-snap-align:start;scroll-snap-align:left", "scroll-snap-align");
computed("scroll-margin:3px;scroll-margin:1px inherit", ...margins);
computed("scroll-margin:3px;scroll-margin:3%", "scroll-margin");

// None is inherited.
parent.style.cssText = "scroll-snap-type:x mandatory;scroll-snap-align:start;scroll-snap-stop:always;scroll-margin:3px;scroll-padding:4px";
computed("", ...snap, "scroll-margin", "scroll-padding");
computed("scroll-snap-type:inherit;scroll-snap-align:inherit;scroll-snap-stop:inherit;scroll-margin:inherit;scroll-padding:inherit",
	...snap, "scroll-margin", "scroll-padding");

// A shorthand set through its longhands.
function shorthand(cssText, property) {
	child.style.cssText = cssText;
	log(cssText.replaceAll(";", " ") + " -> " + property + ": " + child.style.getPropertyValue(property));
}
shorthand("scroll-margin-top:1px;scroll-margin-right:2px;scroll-margin-bottom:1px;scroll-margin-left:2px", "scroll-margin");
shorthand("scroll-margin-block-start:1px;scroll-margin-block-end:1px", "scroll-margin-block");
shorthand("scroll-padding-top:1px", "scroll-padding");
