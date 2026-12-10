package layout

import (
	"strings"
	"testing"
)

// The counter properties of a display: contents element do nothing: the
// element has no box, and Element::AttachLayoutTree enters the counters
// context only for an element that has a LayoutObject (core/dom/element.cc:
// 4699-4701, :4723-4725; CountersAttachmentContext::EnterObject(const
// LayoutObject&), core/css/counters_attachment_context.cc:207-235 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Its style containment pushes no
// boundary either, since EnterObject is what pushes it (:236-240). A
// display: contents ::before or ::after gets a box whose style keeps only
// what is inherited and the content (PseudoElement::AdjustedLayoutStyle,
// core/dom/pseudo_element.cc:422-441), so its counter properties are gone
// too. Counters still pass through a display: contents element to its
// children.
func TestCounterPropertiesOfDisplayContentsElementsDoNothing(t *testing.T) {
	const read = `<style>.i { counter-increment: c } .i::after { content: counter(c) }</style>`
	cases := []struct {
		name string
		src  string
		want []string
	}{
		// css-lists/counter-reset-increment-set-display-contents.html.
		{"reset, increment and set", `<style>.inc { counter-increment: x } .reset-6 { counter-reset: x 6 } .reset-666 { counter-reset: x 666 } .set-666 { counter-set: x 666 } .contents { display: contents } .result::after { content: counter(x) }</style>` +
			`<div><span class="reset-6"></span><span class="contents reset-666 inc"></span><span class="contents set-666"></span><span class="inc result"></span></div>`,
			[]string{"7"}},
		{"style containment", read + `<div style="counter-reset: c"><span class="i"></span><div style="display: contents; contain: style"><span class="i"></span></div><span class="i"></span></div>`,
			[]string{"1", "2", "3"}},
		{"pseudo-element", read + `<style>.p::before { display: contents; counter-increment: c 5; content: "x" }</style>` +
			`<div style="counter-reset: c"><span class="p"></span><span class="i"></span></div>`,
			[]string{"1"}},
		{"children still count", read + `<div style="counter-reset: c"><span style="display: contents"><span class="i"></span><span class="i"></span></span><span class="i"></span></div>`,
			[]string{"1", "2", "3"}},
		{"a reset inside still nests", read + `<div style="counter-reset: c"><span class="i"></span><span style="display: contents"><span style="counter-reset: c 10"><span class="i"></span></span></span><span class="i"></span></div>`,
			[]string{"1", "11", "2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fl := layoutFallbackHTML(t, `<!DOCTYPE html>`+tc.src, nil)
			if got := pseudoTexts(fl.root, "::after"); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("::after texts %v, want %v", got, tc.want)
			}
		})
	}
}
