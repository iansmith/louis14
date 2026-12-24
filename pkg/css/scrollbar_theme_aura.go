package css

// The classic scrollbar thickness of Blink's ScrollbarThemeAura. The lines
// cited here are the same at a9f50e522efa9005e6ec765a9a785c74f5c2c86b and
// feb46ee808abee961e9321277b70b55697d3f8ad (Chrome 159).
// ScrollbarThemeAura::Proportion moved between them, so ScrollbarThickness
// cites it per SHA.
const (
	// autoScrollbarThickness is the scrollbar-width:auto thickness: the width
	// of NativeThemeBase::GetVerticalScrollbarButtonSize
	// (ui/native_theme/native_theme_base.cc:269-271), also
	// NativeThemeFluent::kScrollbarThickness
	// (ui/native_theme/native_theme_fluent.h:35) and
	// kScrollbarThicknessForWebTests (third_party/blink/renderer/core/scroll/
	// scrollbar_theme_aura.cc:57).
	autoScrollbarThickness = 15
	// thinScrollbarProportion is kThinProportion (scrollbar_theme_aura.cc:62).
	thinScrollbarProportion float32 = 2.0 / 3.0
)

// ScrollbarThickness returns the thickness of a classic scrollbar under the
// computed scrollbar-width value: ScrollbarThemeAura::ScrollbarThickness
// (scrollbar_theme_aura.cc:133-150) and Proportion (:448-454 at a9f50e52,
// :431-437 at feb46ee8). Blink returns it as an int, so thin is 10. Not
// ported: the scale_from_dip factor, which is 1 here.
func ScrollbarThickness(scrollbarWidth string) float64 {
	proportion := float32(1)
	switch scrollbarWidth {
	case "none":
		return 0
	case "thin":
		proportion = thinScrollbarProportion
	}
	return float64(int(autoScrollbarThickness * proportion))
}
