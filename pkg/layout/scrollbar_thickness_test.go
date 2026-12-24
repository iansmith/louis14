package layout

import "testing"

// TestClassicScrollbarThickness pins how thick a classic scrollbar is in
// each scrollbar-width. `auto` is 15px: NativeThemeBase::
// GetVerticalScrollbarButtonSize (ui/native_theme/native_theme_base.cc:
// 269-271) and NativeThemeFluent::kScrollbarThickness (ui/native_theme/
// native_theme_fluent.h:35). `thin` is two thirds of it
// (ScrollbarThemeAura::ScrollbarThickness and kThinProportion,
// third_party/blink/renderer/core/scroll/scrollbar_theme_aura.cc:62,
// :133-150), all @ feb46ee808abee961e9321277b70b55697d3f8ad and
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.
func TestClassicScrollbarThickness(t *testing.T) {
	// Each row is the 100x100 box #s's child #c, sized 100% x 100%, so it
	// fills what the scrollbars and gutters leave of #s.
	tests := []struct {
		name, style string
		want        fragRect
	}{
		{"auto, vertical and horizontal", "overflow: scroll", fragRect{0, 0, 85, 85}},
		{"explicit auto", "overflow: scroll; scrollbar-width: auto", fragRect{0, 0, 85, 85}},
		{"thin", "overflow: scroll; scrollbar-width: thin", fragRect{0, 0, 90, 90}},
		{"none", "overflow: scroll; scrollbar-width: none", fragRect{0, 0, 100, 100}},
		{"stable gutter", "overflow: hidden; scrollbar-gutter: stable", fragRect{0, 0, 85, 100}},
		{"both-edges gutter", "overflow: hidden; scrollbar-gutter: stable both-edges", fragRect{15, 0, 70, 100}},
		{"thin both-edges gutter", "overflow: hidden; scrollbar-gutter: stable both-edges; scrollbar-width: thin", fragRect{10, 0, 80, 100}},
		{"rtl", "overflow: scroll; direction: rtl", fragRect{15, 0, 85, 85}},
		{"vertical-rl", "overflow: scroll; writing-mode: vertical-rl", fragRect{0, 0, 85, 85}},
		{"vertical-rl both-edges gutter", "overflow: hidden; scrollbar-gutter: stable both-edges; writing-mode: vertical-rl", fragRect{0, 15, 100, 70}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := layoutRootTestHTML(t, `<!doctype html><style>html, body { margin: 0 }
				#s { width: 100px; height: 100px } #c { width: 100%; height: 100% }</style>
				<div id="s" style="`+tt.style+`"><div id="c"></div></div>`)
			s, c := findBoxByID(root, "s"), findBoxByID(root, "c")
			if got := (fragRect{c.X - s.X, c.Y - s.Y, c.Width, c.Height}); got != tt.want {
				t.Errorf("child of the scroll container is at %+v, want %+v", got, tt.want)
			}
		})
	}
}
