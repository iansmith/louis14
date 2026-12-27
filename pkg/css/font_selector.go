package css

// FontSelector is the platform font lookup the cascade consults to build an
// element's font: given a style whose font properties (family, size, weight,
// style, synthesis, size-adjust) are final, it selects the primary font and
// returns its metrics. pkg/css cannot reach the font machinery directly
// (pkg/text imports pkg/css), so the layout engine injects an implementation
// (text.CSSFontSelector) — as Blink hands FontBuilder the document's
// FontSelector rather than letting core/css reach into platform/fonts.
// Mirrors Blink's FontSelector (platform/fonts/font_selector.h:51) as used by
// FontBuilder::CreateFont (core/css/resolver/font_builder.cc:656), which runs
// UpdateAdjustedSize against the selector (:680) and then builds
// Font(description, font_selector) (:682), all @
// 5992657f556bcd9d207a4aca187488462f027cab.
type FontSelector interface {
	CreateFont(s *Style) Font
}

// Font is the slice of Blink's Font that the cascade reads: the primary
// font's metrics at the font-size-adjust used size. Mirrors the values
// CSSToLengthConversionData::FontSizes reads from Font for ex / ch / ic / cap
// (core/css/css_to_length_conversion_data.cc:95/117/139/169): FontMetrics
// XHeight / CapHeight / SetZeroWidth (platform/fonts/font_metrics.h:98/86/173)
// and the optional SimpleFontData::IdeographicInlineSize (platform/fonts/
// simple_font_data.h:111), all @ 5992657f556bcd9d207a4aca187488462f027cab.
type Font struct {
	// AdjustedSize is the font-size-adjust used size (Blink
	// FontDescription::AdjustedSize, set by FontBuilder::UpdateAdjustedSize,
	// font_builder.cc:378 @ 5992657f556b). Stored as Style.UsedFontSize.
	AdjustedSize float64
	// FromFontSizeAdjust is the number `font-size-adjust: from-font` resolved
	// to, the primary font's aspect value; 0 when the style's value is not
	// from-font or the metric measures 0.
	FromFontSizeAdjust float64
	// ZeroWidth is the inline advance of "0" in the U+0030 primary font
	// (Blink FontMetrics::ZeroWidth, set to SimpleFontData::ZeroInlineSize,
	// platform/fonts/simple_font_data.cc:245/:561 @
	// 5992657f556bcd9d207a4aca187488462f027cab): the "0" glyph's advance
	// (even 0), or 0.5em when the font has no "0" glyph, or 1em upright.
	// Always set — Style.SetZeroWidth marks it measured.
	ZeroWidth float64
	// XHeight is the x-height in px; 0 means the font has none, and ex falls
	// back to 0.5em (Blink FontMetrics::HasXHeight requires x_height_ > 0,
	// font_metrics.h:107 @ 5992657f556b).
	XHeight float64
	// CapHeight is the cap-height in px; 0 = none (cap falls back to 0.7em).
	CapHeight float64
	// LineSpacing is the primary font's line spacing in px, what
	// line-height: normal computes to (FontMetrics::FixedLineSpacing,
	// platform/fonts/font_metrics.h:152-154 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); 0 = not measured.
	LineSpacing float64
	// IdeographicInlineSize is the advance of 水 in px; valid only when
	// HasIdeographicInlineSize, so a measured 0 is a real zero advance.
	IdeographicInlineSize float64
	// HasIdeographicInlineSize reports that the U+6C34 primary font has the
	// 水 glyph, so IdeographicInlineSize is its advance: has_value() of
	// Blink's std::optional<float> SimpleFontData::IdeographicInlineSize
	// (platform/fonts/simple_font_data.h:111, set at simple_font_data.cc:461
	// from IdeographicAdvanceWidth :437 @
	// 5992657f556bcd9d207a4aca187488462f027cab). Without it ic falls back to
	// 1em.
	HasIdeographicInlineSize bool
}

// UpdateFont builds s's font from its now-final font properties — plus
// writing-mode and text-orientation, which set the font's orientation (Blink
// ComputeFontOrientation) — and stores the metrics the font-relative units
// read (Style.UsedFontSize, ChWidth, XHeight, CapHeight, IcWidth /
// HasIdeographicInlineSize) and the line spacing line-height: normal
// computes to (Style.LineSpacing). `font-size-adjust: from-font` becomes the
// number it resolved to, which is its computed value: children inherit the
// number, and building the font again does not measure an adjusted font
// (FontBuilder::UpdateAdjustedSize, core/css/resolver/font_builder.cc:378 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :379 @
// feb46ee808abee961e9321277b70b55697d3f8ad). A non-nil fs becomes s's selector; with nil, s
// keeps the selector it carries (set by the cascade, inherited by pseudo and
// anonymous styles and clones); with none, s keeps the unmeasured fallbacks.
// Mirrors StyleResolverState::UpdateFont (core/css/resolver/
// style_resolver_state.cc:553 @ 5992657f556bcd9d207a4aca187488462f027cab),
// which runs FontBuilder::CreateFont and then points
// CSSToLengthConversionData::FontSizes at the new font.
func (s *Style) UpdateFont(fs FontSelector) {
	if fs != nil {
		s.fontSelector = fs
	}
	if s.fontSelector == nil {
		return
	}
	f := s.fontSelector.CreateFont(s)
	if f.FromFontSizeAdjust != 0 {
		adjust := s.GetFontSizeAdjust()
		adjust.FromFont, adjust.Value = false, f.FromFontSizeAdjust
		s.Set("font-size-adjust", adjust.computedValue())
	}
	s.UsedFontSize = f.AdjustedSize
	s.UsedFontSizeSet = true
	s.SetZeroWidth(f.ZeroWidth)
	s.XHeight = f.XHeight
	s.CapHeight = f.CapHeight
	s.LineSpacing = f.LineSpacing
	s.IcWidth, s.HasIdeographicInlineSize = f.IdeographicInlineSize, f.HasIdeographicInlineSize
}

// UpdateLineHeight records s's computed line-height as the lh unit's size.
// Mirrors StyleResolverState::UpdateLineHeight
// (core/css/resolver/style_resolver_state.cc:565 @
// 5992657f556bcd9d207a4aca187488462f027cab), which sets the conversion data's
// LineHeightSize once line-height is applied.
func (s *Style) UpdateLineHeight() {
	s.LhSize = s.GetLineHeight()
}

// applyFontAndLineHeight is the font / line-height step of the cascade:
// compute font-size and a relative font-weight against the parent, build the
// element's font, compute line-height against it (lh against parent's), then
// record the lh size.
// Mirrors StyleCascade::Apply's ApplyHighPriority (font-size among the
// high-priority properties) → UpdateFont → line-height → UpdateLineHeight
// sequence (core/css/resolver/style_cascade.cc:309-315 @
// 5992657f556bcd9d207a4aca187488462f027cab). finishStyle runs it once per
// cascade of an element, computePseudoElementStyle for a pseudo-element. A
// font-size already computed to px is not re-derived: ApplyInheritedProperties
// has run convertFontSize before.
func applyFontAndLineHeight(s, parent *Style) {
	convertFontSize(s, parent)
	convertRelativeFontWeight(s, parent)
	s.UpdateFont(nil)
	// Record the root element's font, for rex / rch / ric / rcap, now that it
	// is built. The root's own font-size, converted above, read the initial
	// style's (Blink has no root_element_style_ for documentElement,
	// core/css/resolver/element_resolve_context.cc:109-113 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b and @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	if parent == nil {
		own := s.fontMetrics()
		s.rootFont = &own
	}
	absolutizeLineHeight(s, parent)
	s.UpdateLineHeight()
}
