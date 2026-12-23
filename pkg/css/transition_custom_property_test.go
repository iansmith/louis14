package css

import "testing"

// LOU-1330: a running transition of a custom property applies while the
// properties that use it can still see it, so every var() reads the
// transition's current value: on the element, on the elements that inherit the
// custom property, on the pseudo-elements, in a shorthand and in another custom
// property. Blink applies the interpolations of a transition and cascades the
// declared values again on top of them (StyleResolver::ApplyAnimatedStyle,
// core/css/resolver/style_resolver.cc:2565-2671, and
// StyleCascade::AddInterpolations, core/css/resolver/style_cascade.cc:287-301,
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// Every value is Chrome 158's. #s starts with class "" and gets class "on";
// its transitions are at 50 % in the frame they start in.
func TestCustomPropertyTransitionReachesUsers(t *testing.T) {
	const body = `<div id="s"><div id="c"><div id="g"></div></div></div>`
	const lengthTransition = `
@property --l { syntax: "<length>"; inherits: true; initial-value: 0px; }
@property --n { syntax: "<number>"; inherits: true; initial-value: 0; }
#s, #s::before { transition-duration: 100s; transition-timing-function: steps(2, start); }
#s { --l: 10px; --n: 0; transition-property: --l; }
#s.on { --l: 20px; }
#s::before { transition-property: none; }
@keyframes k { from { margin-left: 0px; } to { margin-left: 80px; } }
@keyframes uses { from { margin-left: var(--l); } to { margin-left: var(--l); } }
@keyframes custom { from { --l: 0px; } to { --l: 80px; } }
`
	const inserted = "s::before"
	type want struct{ id, property, value string }
	for _, tc := range []struct {
		name, css string
		want      []want
	}{
		{"the element", `#s { margin-left: var(--l); }`, []want{{"s", "--l", "15px"}, {"s", "margin-left", "15px"}}},
		{"a child", `#c { margin-left: var(--l); }`, []want{{"c", "--l", "15px"}, {"c", "margin-left", "15px"}}},
		{"a grandchild whose parent does not use it", `#g { margin-left: var(--l); }`, []want{{"g", "margin-left", "15px"}}},
		{"another custom property", `#s { --m: var(--l); margin-left: var(--m); } #c { margin-left: var(--m); }`,
			[]want{{"s", "margin-left", "15px"}, {"c", "margin-left", "15px"}}},
		{"a fallback", `#s { margin-left: var(--none, var(--l)); }`, []want{{"s", "margin-left", "15px"}}},
		{"a shorthand on the element", `#s { margin: var(--l) 1px; padding: var(--l); }`,
			[]want{{"s", "margin-top", "15px"}, {"s", "margin-left", "1px"}, {"s", "padding-left", "15px"}}},
		{"a shorthand on a child", `#c { margin: var(--l) 1px; border-left: var(--l) solid; }`,
			[]want{{"c", "margin-top", "15px"}, {"c", "margin-left", "1px"}, {"c", "border-left-width", "15px"}}},
		{"border-radius", `#s { border-radius: var(--l); } #c { border-radius: var(--l) 1px; }`,
			[]want{{"s", "border-radius", "15px"}, {"c", "border-top-left-radius", "15px"}, {"c", "border-top-right-radius", "1px"}}},
		{"a logical property", `#s { margin-inline-start: var(--l); } #c { padding-inline: var(--l); }`,
			[]want{{"s", "margin-left", "15px"}, {"c", "padding-left", "15px"}}},
		{"a child with its own value", `#c { --l: 3px; margin-left: var(--l); }`,
			[]want{{"c", "--l", "3px"}, {"c", "margin-left", "3px"}, {"g", "--l", "3px"}}},
		{"a child that inherits the result", `#s { text-indent: var(--l); margin-left: var(--l); } #c { margin-left: inherit; }`,
			[]want{{"c", "text-indent", "15px"}, {"c", "margin-left", "15px"}, {"g", "text-indent", "15px"}}},
		{"font-size, and em lengths of it", `#s { font-size: var(--l); text-indent: 1em; } #c { text-indent: 2em; } #s::before { content: "x"; text-indent: 3em; }`,
			[]want{{"s", "font-size", "15px"}, {"s", "text-indent", "15px"}, {"c", "font-size", "15px"}, {"c", "text-indent", "30px"},
				{"g", "text-indent", "30px"}, {inserted, "font-size", "15px"}, {inserted, "text-indent", "45px"}}},
		{"a pseudo-element", `#s::before { content: "x"; margin: var(--l) 1px; }`,
			[]want{{inserted, "margin-top", "15px"}, {inserted, "margin-left", "1px"}}},
		{"a pseudo-element's own transition", `#s { transition-property: none; }
#s::before { content: "x"; --l: 10px; transition-property: --l; margin: var(--l); font-size: var(--l); text-indent: 2em; }
#s.on::before { --l: 20px; }`,
			[]want{{inserted, "--l", "15px"}, {inserted, "margin-left", "15px"}, {inserted, "font-size", "15px"}, {inserted, "text-indent", "30px"}, {"s", "--l", "20px"}}},
		{"a number", `#s { transition-property: --n; opacity: var(--n); } #s.on { --n: 1; } #c { opacity: var(--n); }`,
			[]want{{"s", "opacity", "0.5"}, {"c", "opacity", "0.5"}}},
		{"a property with its own transition", `#s { transition-property: --l, margin-left; margin-left: var(--l); padding-left: var(--l); }`,
			[]want{{"s", "margin-left", "15px"}, {"s", "padding-left", "15px"}}},
		{"a property with an animation", `#s { margin-left: var(--l); padding-left: var(--l); animation: k 4s -2s linear paused; }`,
			[]want{{"s", "margin-left", "40px"}, {"s", "padding-left", "15px"}}},
		{"a keyframe", `#s { animation: uses 4s -2s linear paused; } #c { animation: uses 4s -2s linear paused; }`,
			[]want{{"s", "margin-left", "15px"}, {"c", "margin-left", "15px"}}},
		{"a custom property with an animation", `#s { margin-left: var(--l); animation: custom 4s -2s linear paused; }`,
			[]want{{"s", "--l", "40px"}, {"s", "margin-left", "40px"}}},
		{"a declaration that wins", `#s { margin-left: 7px !important; } #s.on { margin-left: var(--l); padding-left: var(--l); }`,
			[]want{{"s", "margin-left", "7px"}, {"s", "padding-left", "15px"}}},
		{"an important custom property", `#s { --l: 10px !important; margin-left: var(--l); } #s.on { --l: 20px !important; }`,
			[]want{{"s", "--l", "15px"}, {"s", "margin-left", "15px"}}},
		{"revert-layer", `@layer x { #s { margin-left: var(--l); } } @layer y { #s { margin-left: var(--none, revert-layer); } }`,
			[]want{{"s", "margin-left", "15px"}}},
		{"a child's transition", `#s { transition-property: none; }
#c { transition: --l 100s steps(2, start); margin-left: var(--l); }`,
			[]want{{"s", "--l", "20px"}, {"c", "--l", "15px"}, {"c", "margin-left", "15px"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTransitionFixture(t, "<style>"+lengthTransition+tc.css+"</style>"+body)
			source := nodeWithID(f.doc.Root, "s")
			f.recalcBefore(source, source.ComputedStyle.(*Style))
			source.Attributes["class"] = "on"
			styles := f.recalc()
			before := f.recalcBefore(source, styles[source])
			for _, w := range tc.want {
				style := before
				if w.id != inserted {
					style = styles[nodeWithID(f.doc.Root, w.id)]
				}
				if got := computedValue(style, w.property); got != w.value {
					t.Errorf("#%s %s = %q, want %q", w.id, w.property, got, w.value)
				}
			}
		})
	}
}
