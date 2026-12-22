package layout

import "testing"

// `quotes: auto`, the initial value, gives the quotation marks of an unset
// `quotes`: ComputedStyle::Quotes() is null for it (default_value nullptr,
// core/css/css_properties.json5:5324 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and LayoutQuote::GetQuotesData
// then goes on to the locale's and the basic pair
// (core/layout/layout_quote.cc:143-154 @ the same SHA). `initial` under a
// parent with `quotes: none` is that value, not the parent's.
func TestQuotesAutoGivesTheDefaultQuotationMarks(t *testing.T) {
	for _, declared := range []string{"auto", "initial", "var(--u, initial)"} {
		wantGeneratedTexts(t, "\u201C", `<style>span::before { content: open-quote }</style>
			<div style="quotes: none"><span style="quotes: `+declared+`">a</span></div>`)
	}
}
