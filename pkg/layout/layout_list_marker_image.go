package layout

import (
	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/text"
)

// The image box of a list-style-image marker. Mirrors Blink's
// LayoutListMarkerImage (core/layout/list/layout_list_marker_image.cc @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), a LayoutImage whose image is the
// list item's list-style-image StyleImage.

// primaryFontAscent returns the integer ascent, in px, of style's primary
// font (font_data->GetFontMetrics().Ascent()); 0 with no style or context.
func primaryFontAscent(ctx *LayoutContext, style *css.Style) int {
	if style == nil || ctx == nil {
		return 0
	}
	fontPath := resolveFontPath(style, ctx.FontConfig)
	return int(text.FontAscentFromFont(style.GetFontSize(), fontPath, ctx.FontConfig.Registry))
}

// listMarkerImageDefaultSize is the default object size of a list marker
// image: (ascent/2 x ascent/2) of the marker's primary font. Mirrors
// LayoutListMarkerImage::DefaultSize (layout_list_marker_image.cc:22-32 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// louis14 always resolves a primary font, so the kDefaultWidth x
// kDefaultHeight arm for missing font data has no counterpart.
func listMarkerImageDefaultSize(ctx *LayoutContext, style *css.Style) geometry.SizeF {
	bulletWidth := float64(primaryFontAscent(ctx, style)) / 2
	return geometry.SizeF{Width: bulletWidth, Height: bulletWidth}
}

// listMarkerImageNaturalDimensions is a list marker image's natural size:
// the image's own (imageDimensions), or, when that size is empty (a natural
// width or height is absent or zero), the concrete object size the default sizing algorithm gives it
// against listMarkerImageDefaultSize. A gradient has no natural dimensions,
// so it takes the default size. Mirrors
// LayoutListMarkerImage::GetNaturalDimensions
// (layout_list_marker_image.cc:34-47 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func listMarkerImageNaturalDimensions(ctx *LayoutContext, node *LayoutInputNode, imageDimensions NaturalSizingInfo) NaturalSizingInfo {
	if !imageDimensions.Size.IsEmpty() {
		return imageDimensions
	}
	return MakeFixedNaturalSizingInfo(ConcreteObjectSizeF(imageDimensions, listMarkerImageDefaultSize(ctx, node.Style())))
}
