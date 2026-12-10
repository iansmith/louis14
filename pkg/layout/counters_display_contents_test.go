package layout

import (
	"strings"
	"testing"

	"louis14/pkg/html"
)

// The counter properties of a display: contents element do nothing: the
// element has no box, and Element::AttachLayoutTree enters the counters
// context only for an element that has a LayoutObject (core/dom/element.cc:
// 4699-4701, :4723-4725; CountersAttachmentContext::EnterObject(const
// LayoutObject&), core/css/counters_attachment_context.cc:207-256 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Its style containment pushes no
// boundary either, since EnterObject is what pushes it (:250-255). A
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

// A display: contents <ol>, <ul> or <menu> makes no box, so it is not a list
// owner (ListItemOrdinal::IsListOwner, html/list_item_ordinal.cc:21-36 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; ListOwnerMustHaveCSSBox is
// stable). Marker numbers come from ListItemOrdinal, not from the counters
// context:
//   - inside a list that has a box, its items belong to that list
//     (EnclosingList, :84-115) and continue its numbering, and the
//     display: contents list's start and reversed do nothing;
//   - with no list owner above, EnclosingList falls back to the item's
//     parent. When that is the display: contents list, CalcValue (:207-271)
//     still reads its start and reversed (HTMLOListElement::InitialCounter,
//     html/html_olist_element.h:42-47) and numbers its items among
//     themselves.
//
// counter(list-item) is the counters context's value, which the
// display: contents list does not reset.
//
// Every expectation was measured in Chrome 157.0.8103.52.
//
// Not covered: an item with no list owner above it whose parent is some
// other element. Chrome numbers it among its parent's items
// (<div><ol style="display: contents"><li>a</ol><div><li>b</div></div> is
// 1, 1); louis14 reads the counters context there, where a's implicit step
// made a counter that reaches b (1, 2 — with or without display: contents).
func TestListItemsOfADisplayContentsList(t *testing.T) {
	const contents = ` style="display: contents"`
	cases := []struct {
		name   string
		src    string
		pseudo string
		want   []string
	}{
		{"inside a list with a box", `<ol><li>a<ol` + contents + `><li>b</li><li>b2</li></ol></li><li>c</li></ol>`,
			"::marker", []string{"1.", "2.", "3.", "4."}},
		{"start inside a list with a box", `<ul style="list-style: decimal"><li>a<ol start=5` + contents + `><li>x</li><li>y</li></ol></li><li>z</li></ul>`,
			"::marker", []string{"1.", "2.", "3.", "4."}},
		{"start", `<div><ol start=5` + contents + `><li>x</li><li>y</li></ol></div>`,
			"::marker", []string{"5.", "6."}},
		{"start that does not parse", `<div><ol start=abc` + contents + `><li>x</li></ol></div>`,
			"::marker", []string{"1."}},
		{"reversed", `<div><ol reversed` + contents + `><li>x</li><li>y</li></ol></div>`,
			"::marker", []string{"2.", "1."}},
		{"reversed with start", `<div><ol reversed start=10` + contents + `><li>x</li><li>y</li></ol></div>`,
			"::marker", []string{"10.", "9."}},
		// The reversed count takes every list item below the list that is
		// not in a list owner (InitialCounterForReversedOrderedList walks
		// NextListItem, :359-369, :118-145): the deep one counts, though it
		// numbers in its own parent (it shows no marker here).
		{"reversed counts deep items", `<style>.li { display: list-item; list-style: none }</style><div><ol reversed` + contents + `><li>x<div><div class="li">deep</div></div></li><li>y</li></ol></div>`,
			"::marker", []string{"3.", "2."}},
		{"two lists in one parent", `<div><ol` + contents + `><li>p</li><li>q</li></ol><ol` + contents + `><li>r</li><li>s</li></ol></div>`,
			"::marker", []string{"1.", "2.", "1.", "2."}},
		{"menu and ul", `<div><menu` + contents + `><li style="list-style: decimal">a</li><li style="list-style: decimal">b</li></menu><ul style="display: contents; list-style: decimal"><li>c</li></ul></div>`,
			"::marker", []string{"1.", "2.", "1."}},
		{"after an item of the parent", `<div><li style="list-style: decimal">a</li><ol` + contents + `><li>b</li></ol></div>`,
			"::marker", []string{"1.", "1."}},
		{"nested display: contents lists", `<div><ol` + contents + `><li>x<ul style="display: contents; list-style: decimal"><li>y</li></ul></li><li>z</li></ol></div>`,
			"::marker", []string{"1.", "1.", "2."}},
		{"value attribute", `<div><ol` + contents + `><li value=7>p</li><li>q</li></ol></div>`,
			"::marker", []string{"7.", "8."}},
		{"counter-increment is the item's step", `<div><ol` + contents + `><li>a</li><li style="counter-increment: list-item 3">b</li><li>c</li></ol></div>`,
			"::marker", []string{"1.", "4.", "5."}},
		// CounterDirectives::CombinedValue: a counter-set overrides the
		// increment (core/style/counter_directives.h:113-125).
		{"counter-set overrides the increment", `<div><ol` + contents + `><li>a</li><li style="counter-set: list-item 7; counter-increment: list-item 2">b</li><li>c</li></ol></div>`,
			"::marker", []string{"1.", "7.", "8."}},
		// An item's step is its counter-increment plus its own
		// counter-reset (value_step = directives.CombinedValue(),
		// html/list_item_ordinal.cc:238-240; core/style/
		// counter_directives.h:113-125); a counter-reset alone changes
		// nothing, reversed() with no integer adds 0, and counter-set still
		// wins.
		{"counter-reset on the item adds to its increment", `<div><ol` + contents + `><li>a</li><li style="counter-reset: list-item 5; counter-increment: list-item 2">b</li><li>c</li></ol></div>`,
			"::marker", []string{"1.", "8.", "9."}},
		{"counter-reset alone on the item", `<div><ol` + contents + `><li>a</li><li style="counter-reset: list-item 5">b</li><li>c</li></ol></div>`,
			"::marker", []string{"1.", "2.", "3."}},
		{"reversed() with no integer on the item", `<div><ol` + contents + `><li>a</li><li style="counter-reset: reversed(list-item); counter-increment: list-item 2">b</li><li>c</li></ol></div>`,
			"::marker", []string{"1.", "3.", "4."}},
		{"counter-set on the item beats its counter-reset", `<div><ol` + contents + `><li>a</li><li style="counter-reset: list-item 5; counter-set: list-item 20">b</li><li>c</li></ol></div>`,
			"::marker", []string{"1.", "20.", "21."}},
		{"a counter-reset of another counter on the item", `<div><ol` + contents + `><li>a</li><li style="counter-reset: foo 5; counter-increment: list-item 2">b</li><li>c</li></ol></div>`,
			"::marker", []string{"1.", "3.", "4."}},
		{"items are the children with a list-item box", `<div><ol` + contents + `><li>a</li><li style="display: none">h</li><div style="display: list-item; list-style: decimal">d</div><li>c</li></ol></div>`,
			"::marker", []string{"1.", "2.", "3."}},
		{"list-item pseudo-elements of the list", `<style>.r::before { display: list-item; content: "before" } .r::after { display: list-item; content: "after" }</style><div><ol class="r"` + contents + `><li>x</li></ol></div>`,
			"::marker", []string{"1.", "2.", "3."}},
		{"its own counter-reset does nothing", `<div><ol style="display: contents; counter-reset: list-item 20"><li>a</li><li>b</li></ol></div>`,
			"::marker", []string{"1.", "2."}},
		// The item's parent is the list, here a <div> and a display:
		// contents <span>: the <ol>'s start is not read.
		{"items below a child of the list", `<div><ol start=5` + contents + `><div><li>x</li><li>y</li></div></ol></div>`,
			"::marker", []string{"1.", "2."}},
		{"items below a display: contents child", `<div><ol start=5` + contents + `><span` + contents + `><li>x</li><li>y</li></span></ol></div>`,
			"::marker", []string{"1.", "2."}},
		{"counter(list-item) is the counters context's", `<style>li::after { content: counter(list-item) }</style><div><ol start=5` + contents + `><li>x</li><li>y</li></ol></div>`,
			"::after", []string{"1", "2"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fl := layoutFallbackHTML(t, `<!DOCTYPE html>`+tc.src, nil)
			if got := pseudoTexts(fl.root, tc.pseudo); strings.Join(got, " ") != strings.Join(tc.want, " ") {
				t.Errorf("%s texts %v, want %v", tc.pseudo, got, tc.want)
			}
		})
	}
}

// The ordinals of a display: contents list are calculated once for the
// list, not once per marker: Blink keeps each item's value
// (ListItemOrdinal::Value returns value_ unless it needs an update,
// html/list_item_ordinal.cc:273-279 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and a reversed list's item count
// (HTMLOListElement::InitialCounterForReversed and initial_counter_for_reversed_,
// html/html_olist_element.h:68-76; RecalculateInitialCounterForReversed,
// html_olist_element.cc:158-164). The work is bounded by counting the walks
// over an element's children (listItemTraversalChildren): one for the list,
// plus, for a reversed list, one per element below it for the item count.
func TestListItemOrdinalsOfADisplayContentsListAreCalculatedOnce(t *testing.T) {
	const items = 200
	for _, tc := range []struct {
		name           string
		attributes     string
		item           string
		first, last    int
		wantTraversals int
	}{
		{"counting up", ``, `<li>x</li>`, 1, items, 1},
		{"reversed", ` reversed`, `<li>x</li>`, items, 1, 2 + items},
		{"reversed, with elements in the items", ` reversed`, `<li><span><b>x</b></span></li>`, items, 1, 2 + 3*items},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fl := layoutFallbackHTML(t, `<!DOCTYPE html><div><ol id="list"`+tc.attributes+` style="display: contents">`+strings.Repeat(tc.item, items)+`</ol></div>`, nil)
			list := findDOMElement(fl.doc.Root, func(n *html.Node) bool { id, _ := n.GetAttribute("id"); return id == "list" })
			builder := &LayoutTreeBuilder{styles: fl.styles}
			var ordinals []int
			for _, item := range list.Children {
				ordinals = append(ordinals, builder.listItemOrdinal(item))
			}
			if len(ordinals) != items || ordinals[0] != tc.first || ordinals[items-1] != tc.last {
				t.Errorf("%d ordinals, first %d, last %d; want %d, %d, %d", len(ordinals), ordinals[0], ordinals[len(ordinals)-1], items, tc.first, tc.last)
			}
			if builder.listItemTraversals != tc.wantTraversals {
				t.Errorf("%d walks over an element's children for %d markers, want %d", builder.listItemTraversals, items, tc.wantTraversals)
			}
		})
	}
}
