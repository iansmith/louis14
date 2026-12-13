package render_test

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	"louis14/pkg/render"
)

// bandColors reads the color at the middle of each of n 100×20 bands
// stacked from (8, 8).
func bandColors(img *image.RGBA, n int) []color.RGBA {
	bands := make([]color.RGBA, n)
	for i := range bands {
		bands[i] = img.RGBAAt(58, 18+20*i)
	}
	return bands
}

// The boxes of ::scroll-button() and ::scroll-marker-group are siblings of
// their originating element's box: the group before it when
// scroll-marker-group is `before`, then the element, its buttons
// (block-start, inline-start, inline-end, block-end), and the group when
// `after` (NextLayoutSiblingInBoxTreeOrder, core/dom/
// layout_tree_builder_traversal.cc:500-576 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). It is the page of
// css-pseudo/relative-box-order-of-pseudo-elements.html.
func TestScrollButtonAndMarkerGroupBoxOrder(t *testing.T) {
	const page = `<!DOCTYPE html><style>
div { overflow: auto; scroll-marker-group: GROUP }
div::before { background: red; content: ""; height: 20px; width: 100px; display: flex }
div > li { background: orange; height: 20px; width: 100px; display: flex }
div::after { background: yellow; content: ""; height: 20px; width: 100px; display: flex }
div::scroll-button(up) { background: green; border: none; content: ""; height: 20px; width: 100px; display: flex }
div::scroll-button(right) { content: ""; border: none; background: blue; height: 20px; width: 100px; display: flex }
div::scroll-marker-group { background: purple; height: 20px; width: 100px; display: flex }
</style><div><li></li></div>`
	var (
		red    = color.RGBA{255, 0, 0, 255}
		orange = color.RGBA{255, 165, 0, 255}
		yellow = color.RGBA{255, 255, 0, 255}
		green  = color.RGBA{0, 128, 0, 255}
		blue   = color.RGBA{0, 0, 255, 255}
		purple = color.RGBA{128, 0, 128, 255}
		white  = color.RGBA{255, 255, 255, 255}
	)
	for group, want := range map[string][]color.RGBA{
		"after":  {red, orange, yellow, green, blue, purple, white},
		"before": {purple, red, orange, yellow, green, blue, white},
		"none":   {red, orange, yellow, green, blue, white, white},
	} {
		img := render.RenderPage(t, strings.Replace(page, "GROUP", group, 1), 400, 200)
		if got := bandColors(img, len(want)); !slices.Equal(got, want) {
			t.Errorf("scroll-marker-group: %s: bands = %v, want %v", group, got, want)
		}
	}
}

// A button with no content has no box, and a ::scroll-marker-group needs a
// scroll container (PseudoElementLayoutObjectIsNeeded, core/dom/
// pseudo_element.cc:826-866; ComputedStyle::CanGeneratePseudoElement,
// core/style/computed_style.h:2516-2556, same SHA).
func TestScrollButtonAndMarkerGroupNeedContentAndScroller(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><style>
div { scroll-marker-group: after; height: 20px; width: 100px; background: orange }
div::scroll-button(up) { background: green; border: none; height: 20px; width: 100px; display: flex }
div::scroll-marker-group { background: purple; height: 20px; width: 100px; display: flex }
</style><div></div>`, 400, 200)
	orange, white := color.RGBA{255, 165, 0, 255}, color.RGBA{255, 255, 255, 255}
	if got, want := bandColors(img, 3), []color.RGBA{orange, white, white}; !slices.Equal(got, want) {
		t.Errorf("bands = %v, want %v", got, want)
	}
}

// `section ::scroll-button(*)`, with a descendant combinator before the
// pseudo-element, gives the section's descendants their buttons.
func TestScrollButtonRuleForDescendants(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><style>
div { height: 20px; width: 100px; background: orange }
section ::scroll-button(up) { background: green; border: none; content: ""; height: 20px; width: 100px; display: flex }
</style><section><div></div></section>`, 400, 200)
	orange, green := color.RGBA{255, 165, 0, 255}, color.RGBA{0, 128, 0, 255}
	if got, want := bandColors(img, 2), []color.RGBA{orange, green}; !slices.Equal(got, want) {
		t.Errorf("bands = %v, want %v", got, want)
	}
}

// A button's box is not inside its originating element's: an absolutely
// positioned one is not clipped by the element, nor painted in its stacking
// context (LayoutTreeBuilderTraversal::ParentLayoutObject, core/dom/
// layout_tree_builder_traversal.cc:81-106 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Here the button (z-index 0)
// is under the blue box (z-index 1), though its element (z-index 2) is over
// it.
func TestScrollButtonIsOutsideItsElementsStackingContext(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><style>
p { position: absolute; z-index: 1; top: 48px; left: 8px; margin: 0; height: 20px; width: 100px; background: blue }
div { overflow: hidden; position: relative; z-index: 2; height: 20px; width: 100px; background: orange }
div::scroll-button(up) { position: absolute; z-index: 0; top: 48px; left: 8px; background: green; border: none; content: ""; height: 40px; width: 100px }
</style><p></p><div></div>`, 400, 200)
	orange, green, white, blue := color.RGBA{255, 165, 0, 255}, color.RGBA{0, 128, 0, 255}, color.RGBA{255, 255, 255, 255}, color.RGBA{0, 0, 255, 255}
	if got, want := bandColors(img, 4), []color.RGBA{orange, white, blue, green}; !slices.Equal(got, want) {
		t.Errorf("bands = %v, want %v", got, want)
	}
}

// The UA padding of a button is logical: 1px in the block axis and 6px in
// the inline axis (core/css/scroll_button.css:16-17, same SHA), so a button
// of a vertical element is padded 6px above and below.
func TestScrollButtonUAPaddingFollowsTheWritingMode(t *testing.T) {
	img := render.RenderPage(t, `<!DOCTYPE html><style>
body { margin: 0 }
div { writing-mode: vertical-rl; height: 10px; width: 10px }
div::scroll-button(up) { content: ""; border: none; background: green; display: block; width: auto; height: auto; box-sizing: content-box }
</style><div></div>`, 400, 200)
	green := pixelBounds(img, func(c color.RGBA) bool { return c == color.RGBA{0, 128, 0, 255} })
	if green.Dx() != 2 || green.Dy() != 12 {
		t.Errorf("empty button: %dx%d of padding, want 2x12 (1px inline-axis sides, 6px above and below)", green.Dx(), green.Dy())
	}
}
