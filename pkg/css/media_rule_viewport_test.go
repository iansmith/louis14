package css

import (
	"testing"

	"louis14/pkg/html"
)

// An @media rule and an @import's media query list are evaluated against
// the frame's size, root scrollbars included, as a sheet's media attribute
// is (TestStyleSheetMediaSeesFrameSize): MediaValues::CalculateViewportWidth
// reads LocalFrameView::ViewportSizeForMediaQueries, the layout size
// (third_party/blink/renderer/core/css/media_values.cc:109-121,
// core/frame/local_frame_view.cc:962-976 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Only viewport units resolve
// against the viewport less the root's unconditional scrollbars
// (LayoutView::SmallViewportSizeForViewportUnits →
// SubtractUnconditionalScrollbarsFromViewportUnits,
// core/layout/layout_view.cc:937-956). 800x600 frame, 15px scrollbars
// (NativeThemeBase::GetVerticalScrollbarButtonSize, ui/native_theme/
// native_theme_base.cc:269-271 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestMediaRuleSeesFrameSize(t *testing.T) {
	// The root scrollbar leaves 785px, which (min-width: 800px) would not
	// match; viewport units still resolve against it.
	styles := cascadeHTML(t, `<style>html { overflow: scroll }
		@media (min-width: 800px) { #t { color: green } }</style><p id="t">x</p>`, nil)
	if got := colorOf(t, styles, "t"); got != "green" {
		t.Errorf("root scrollbar, @media (min-width: 800px) in an 800px frame: color %q, want green", got)
	}
	if s := styleByID(t, styles, "t"); s.ViewportWidth != 785 || s.ViewportHeight != 585 {
		t.Errorf("viewport for units %vx%v, want 785x585", s.ViewportWidth, s.ViewportHeight)
	}

	// The first rule matches the frame and turns the root scrollbar on; the
	// second would match only the frame less the scrollbar.
	styles = cascadeHTML(t, `<html id="root"><style>
		@media (min-width: 800px) { html { overflow: scroll } #t { color: green } }
		@media (max-width: 799px) { #t { background-color: red } }</style><p id="t">x</p>`, nil)
	if got := colorOf(t, styles, "t"); got != "green" {
		t.Errorf("@media rule that turns the root scrollbar on: color %q, want green", got)
	}
	if got := backgroundOf(t, styles, "t"); got != "" {
		t.Errorf("@media (max-width: 799px) in an 800px frame applied: background-color %q, want none", got)
	}
	if got := styleByID(t, styles, "root").GetOverflowY(); got != OverflowScroll {
		t.Errorf("root overflow-y %v, want scroll", got)
	}
}

// The media query list of an @import is evaluated against the same size.
func TestImportMediaSeesFrameSize(t *testing.T) {
	doc, err := html.ParseWithFetcher(`<style>@import "wide.css" (min-width: 800px); @import "narrow.css" (max-width: 799px);
		html { overflow: scroll }</style><p id="t">x</p>`, func(uri string) (string, error) {
		if uri == "wide.css" {
			return `#t { color: green }`, nil
		}
		return `#t { background-color: red }`, nil
	})
	if err != nil {
		t.Fatalf("html.ParseWithFetcher: %v", err)
	}
	styles := ApplyStylesToDocument(doc, 800, 600)
	if got := colorOf(t, styles, "t"); got != "green" {
		t.Errorf("@import (min-width: 800px) in an 800px frame: color %q, want green", got)
	}
	if got := backgroundOf(t, styles, "t"); got != "" {
		t.Errorf("@import (max-width: 799px) in an 800px frame applied: background-color %q, want none", got)
	}
}
