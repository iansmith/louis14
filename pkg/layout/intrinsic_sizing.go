package layout

import (
	"strconv"
	"strings"

	"louis14/pkg/css"
	"louis14/pkg/geometry"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/graphics"
	"louis14/pkg/html"
	"louis14/pkg/images"
	"louis14/pkg/text"
	urlpkg "louis14/pkg/url"
)

// GetNaturalSizingInfo returns the natural dimensions a replaced element
// is laid out with: its natural dimensions with any object-view-box applied
// (LayoutReplaced::ComputeNaturalSizingInfo, layout_replaced.cc:505-516 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). An inline <svg> ignores
// object-view-box (LayoutSVGRoot::ShouldApplyObjectViewBox,
// layout_svg_root.h:166-169), and so does a default size: a <textarea> is not
// a LayoutReplaced (layout_text_control_multi_line.h:13 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func GetNaturalSizingInfo(ctx *LayoutContext, node *LayoutInputNode) NaturalSizingInfo {
	info := getNaturalDimensions(ctx, node)
	if node.DOMNode == nil || node.DOMNode.TagName == "svg" || info.IsDefaultSize {
		return info
	}
	s := node.Style()
	if s == nil {
		return info
	}
	viewBox := s.ObjectViewBox()
	if viewBox == nil {
		return info
	}
	applied := ComputeNaturalSizingInfo(viewBox, PhysicalNaturalSizingInfoFromSizingInfo(info))
	size := geometry.SizeF{Width: applied.Size.WidthF64(), Height: applied.Size.HeightF64()}
	var ratio geometry.SizeF
	if !info.AspectRatio.IsEmpty() && !applied.Size.IsEmpty() {
		ratio = size
	}
	return naturalSizingInfo(size.Width, size.Height, ratio)
}

// naturalSizingInfo returns sizing info of natural size w×h — each axis
// present when positive — and natural ratio ratio (empty for none). Used by
// the producers that still spell an absent axis as 0 (SVG sizing and the
// object-view-box result).
func naturalSizingInfo(w, h float64, ratio geometry.SizeF) NaturalSizingInfo {
	return NaturalSizingInfo{Size: geometry.SizeF{Width: w, Height: h}, AspectRatio: ratio, HasWidth: w > 0, HasHeight: h > 0}
}

// getNaturalDimensions returns a replaced element's natural dimensions
// (LayoutReplaced::GetNaturalDimensions and its overrides).
func getNaturalDimensions(ctx *LayoutContext, node *LayoutInputNode) NaturalSizingInfo {
	if node.DOMNode == nil {
		return NaturalSizingInfoNone()
	}
	// A LayoutImage (an <img>, or an image-typed <object>/<embed>) takes its
	// natural size from the image (LayoutImage::GetNaturalDimensions). Every
	// <img> is routed here, not only html.CreatesLayoutImage ones: a fallback
	// <img> gets the broken-image size from getImgIntrinsicInfo.
	if node.DOMNode.TagName == "img" || node.DOMNode.IsImageType() {
		info := getImgIntrinsicInfo(ctx, node)
		if node.isListMarkerImage {
			return listMarkerImageNaturalDimensions(ctx, node, info)
		}
		return info
	}
	switch node.DOMNode.TagName {
	case "svg":
		return getInlineSVGIntrinsicInfo(node)
	case "canvas":
		return getCanvasIntrinsicInfo(node)
	case "video":
		return getVideoNaturalDimensions(ctx, node)
	case "iframe", "embed", "object", "audio":
		// Per CSS 2.1 §10.3.2, these have a default 300×150 size but NO
		// intrinsic aspect ratio (an <audio>'s LayoutMedia takes the
		// LayoutReplaced default size). Unlike images/video, their content doesn't
		// define a natural ratio between width and height.
		return MakeSizeNaturalSizingInfo(geometry.SizeF{Width: 300, Height: 150})
	case "textarea":
		return textareaNaturalSizingInfo(node)
	case "input":
		if isCheckboxOrRadio(node.DOMNode) {
			return toggleNaturalDimensions(node.Style())
		}
		// The date, time, color and file inputs, which are not text fields and
		// show nothing: 173×19 with the UA stylesheet's border and padding.
		return MakeSizeNaturalSizingInfo(geometry.SizeF{Width: 165, Height: 11})
	case "select":
		// Select default: ~173×19 border-box; content-box is 167×13.
		return MakeSizeNaturalSizingInfo(geometry.SizeF{Width: 167, Height: 13})
	default:
		return MakeSizeNaturalSizingInfo(geometry.SizeF{Width: 300, Height: 150})
	}
}

// sliderIntrinsicInlineSize is the default content inline-size of a range input
// and of the container of its slider. Mirrors SliderIntrinsicInlineSize
// (core/layout/layout_box.cc:302-305 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :307-310 @
// feb46ee808abee961e9321277b70b55697d3f8ad); zoom is not modelled.
const sliderIntrinsicInlineSize = 129

// defaultIntrinsicContentInlineSize returns the content inline-size a
// non-replaced box has whatever its children, if it has one. Mirrors
// LayoutBox::DefaultIntrinsicContentInlineSize (core/layout/layout_box.cc:
// 1338-1385 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); the other controls
// with one are replaced here (getNaturalDimensions).
func defaultIntrinsicContentInlineSize(node *LayoutInputNode, fonts text.FontConfig) (float64, bool) {
	if node.DOMNode == nil {
		return 0, false
	}
	part, _ := html.SliderPartOf(node.DOMNode)
	if node.IsSlider() || part == html.SliderPartContainer {
		return sliderIntrinsicInlineSize, true
	}
	if html.IsTextField(node.DOMNode) {
		return textFieldIntrinsicInlineSize(node.DOMNode, node.Style(), fonts), true
	}
	return 0, false
}

// intrinsicBlockSizeIgnoringChildren returns the content block-size a
// non-replaced box with a default one has, size containment included: its
// contain-intrinsic length comes before the default size. Mirrors
// CalculateIntrinsicBlockSizeIgnoringChildren (core/layout/length_utils.cc:
// 1938-1967 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for a node with a
// LayoutBox::DefaultIntrinsicContentBlockSize, of which only a text field is
// not replaced here.
func intrinsicBlockSizeIgnoringChildren(node *LayoutInputNode, wdm WritingDirectionMode) (float64, bool) {
	if node.DOMNode == nil || !html.IsTextField(node.DOMNode) {
		return 0, false
	}
	if size, hasLength, _ := overrideIntrinsicContentBlockSize(node.Style(), wdm); hasLength {
		return size, true
	}
	return textFieldIntrinsicBlockSize(node), true
}

// textareaNaturalSizingInfo is a textarea's default size, with no aspect
// ratio, and the scrollbars and gutters its box has.
func textareaNaturalSizingInfo(node *LayoutInputNode) NaturalSizingInfo {
	style := node.Style()
	info := MakeSizeNaturalSizingInfo(textareaNaturalSize(style))
	info.IsDefaultSize = true
	wdm := NewWritingDirectionMode(style)
	scrollbars := ToPhysicalEdges(computeScrollbarsForNode(node, style, wdm), wdm)
	info.Scrollbar = geometry.SizeF{Width: scrollbars.Left + scrollbars.Right, Height: scrollbars.Top + scrollbars.Bottom}
	return info
}

// textareaNaturalSize is a textarea's default content-box size, the classic
// scrollbar it may have included: the inline-size adds its thickness under
// block-direction overflow scroll or auto, the block-size only under
// inline-direction overflow scroll. Mirrors TextAreaIntrinsicInlineSize and
// TextAreaIntrinsicBlockSize (core/layout/layout_box.cc:167-180 and 227-254 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :170-183 and 230-257 @
// feb46ee808abee961e9321277b70b55697d3f8ad) for the scrollbar; the size
// without it, 167×48, stands in for their cols and rows.
func textareaNaturalSize(style *css.Style) geometry.SizeF {
	inline, block := 167.0, 48.0
	if style == nil {
		return geometry.SizeF{Width: inline, Height: block}
	}
	wdm := NewWritingDirectionMode(style)
	if isOverflowAutoOrScrollInBlockDirection(style, wdm) {
		inline += classicScrollbarWidth(style)
	}
	inlineOverflow := style.GetOverflowX()
	if wdm.IsVertical() {
		inlineOverflow = style.GetOverflowY()
	}
	if inlineOverflow == css.OverflowScroll {
		block += classicScrollbarWidth(style)
	}
	size := ToPhysicalSize(LogicalSize{InlineSize: inline, BlockSize: block}, wdm.WM)
	return geometry.SizeF{Width: size.Width, Height: size.Height}
}

// isCheckboxOrRadio reports whether node is an <input> in the checkbox or
// radio button state.
func isCheckboxOrRadio(node *html.Node) bool {
	if node.TagName != "input" {
		return false
	}
	inputType := html.InputTypeName(node)
	return inputType == "checkbox" || inputType == "radio"
}

// compressesAsReplaced reports whether a percentage inline-size or max
// inline-size compresses node's min-content contribution as it does a
// replaced box's. It does for what Blink lays out as LayoutReplaced, which
// louis14's form controls are not (an image button is, a LayoutImage:
// ImageInputType::CreateLayoutObject, html/forms/image_input_type.cc:106-113 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b; :110-117 @
// feb46ee808abee961e9321277b70b55697d3f8ad).
func compressesAsReplaced(node *html.Node) bool {
	return !html.IsSemiReplacedElementTag(node.TagName) ||
		node.TagName == "input" && html.InputTypeName(node) == "image"
}

// toggleNaturalDimensions is a checkbox's or radio button's natural size: its
// theme part's 13x13, without a ratio, and nothing without an appearance, so
// without a theme part (LayoutBox::DefaultIntrinsicContentInlineSize and
// BlockSize, layout_box.cc:1339-1429 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// :1248-1338 @ feb46ee808abee961e9321277b70b55697d3f8ad). Blink's theme
// resets the control's border and padding
// (LayoutTheme::AdjustCheckboxStyle and AdjustRadioStyle,
// layout_theme.cc:522-544 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b;
// :527-564 @ feb46ee808abee961e9321277b70b55697d3f8ad), so its
// border box is the theme part. louis14 paints the control with a user-agent
// border, so the natural content size is what that border and any padding
// leave of it.
func toggleNaturalDimensions(style *css.Style) NaturalSizingInfo {
	if !style.HasAppearance() {
		return MakeSizeNaturalSizingInfo(geometry.SizeF{})
	}
	const themePartSize = 13
	border, padding := style.GetBorderWidth(), lengthEdges(style.GetPadding())
	return MakeSizeNaturalSizingInfo(geometry.SizeF{
		Width:  max(0, themePartSize-border.Left-border.Right-padding.Left-padding.Right),
		Height: max(0, themePartSize-border.Top-border.Bottom-padding.Top-padding.Bottom),
	})
}

// getCanvasIntrinsicInfo returns a <canvas>'s natural dimensions: its bitmap
// size (LayoutHTMLCanvas natural size = HTMLCanvasElement::Size, from the
// width / height attributes, html.Node.CanvasSize).
func getCanvasIntrinsicInfo(node *LayoutInputNode) NaturalSizingInfo {
	w, h := node.DOMNode.CanvasSize()
	return MakeFixedNaturalSizingInfo(geometry.SizeF{Width: float64(w), Height: float64(h)})
}

// getInlineSVGIntrinsicInfo returns intrinsic sizing info for an inline <svg>
// element from its width/height/viewBox attributes. Unlike an SVG image
// (svgIntrinsicInfo → SVGImage::GetNaturalDimensions), one explicit
// dimension plus a viewBox derives the other natural dimension from the
// ratio — louis14's pre-existing inline behaviour, not yet Blink's
// LayoutSVGRoot::UnscaledNaturalSizingInfo (layout_svg_root.cc:74-103 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func getInlineSVGIntrinsicInfo(node *LayoutInputNode) NaturalSizingInfo {
	if node == nil || node.DOMNode == nil {
		return NaturalSizingInfoNone()
	}
	var svg images.SVGSizingInfo
	if val, ok := node.DOMNode.GetAttribute("width"); ok {
		if parsed, err := strconv.ParseFloat(val, 64); err == nil && parsed > 0 {
			svg.ExplicitWidth, svg.HasExplicitWidth = parsed, true
		}
	}
	if val, ok := node.DOMNode.GetAttribute("height"); ok {
		if parsed, err := strconv.ParseFloat(val, 64); err == nil && parsed > 0 {
			svg.ExplicitHeight, svg.HasExplicitHeight = parsed, true
		}
	}

	// Parse viewBox "min-x min-y width height" for aspect ratio.
	// Our HTML tokenizer lowercases attribute names, so SVG's camelCase
	// viewBox is stored as "viewbox". Try both to be robust.
	vb, ok := node.DOMNode.GetAttribute("viewBox")
	if !ok {
		vb, ok = node.DOMNode.GetAttribute("viewbox")
	}
	if ok {
		parts := strings.Fields(vb)
		if len(parts) == 4 {
			if w, err := strconv.ParseFloat(parts[2], 64); err == nil && w > 0 {
				if h, err2 := strconv.ParseFloat(parts[3], 64); err2 == nil && h > 0 {
					svg.ViewBoxWidth, svg.ViewBoxHeight, svg.HasViewBox = w, h, true
				}
			}
		}
	}

	var w, h float64
	var ratio geometry.SizeF
	if svg.HasViewBox {
		ratio = geometry.SizeF{Width: svg.ViewBoxWidth, Height: svg.ViewBoxHeight}
	}
	switch {
	case svg.HasExplicitWidth && svg.HasExplicitHeight:
		w, h = svg.ExplicitWidth, svg.ExplicitHeight
		if ratio.IsEmpty() {
			ratio = geometry.SizeF{Width: w, Height: h}
		}
	case svg.HasExplicitWidth && svg.HasViewBox:
		w = svg.ExplicitWidth
		h = svg.ExplicitWidth / (ratio.Width / ratio.Height)
	case svg.HasExplicitHeight && svg.HasViewBox:
		h = svg.ExplicitHeight
		w = svg.ExplicitHeight * (ratio.Width / ratio.Height)
	case svg.HasExplicitWidth:
		// Width only, no viewBox: the natural height stays absent so the
		// CSS 2.1 §10.3.2 default (150) supplies it.
		w = svg.ExplicitWidth
	case svg.HasExplicitHeight:
		// Height only, no viewBox: the CSS 2.1 default width (300) applies.
		h = svg.ExplicitHeight
	}
	// No explicit dimensions: only the viewBox ratio; ComputeReplacedSize
	// uses the 300×150 default subject to it.
	return naturalSizingInfo(w, h, ratio)
}

// brokenImageWidth/Height are the natural size of Blink's broken-image icon,
// the IDR_BROKENIMAGE resource (blink/broken_image.png at 1x, 14x16 px,
// loaded by LayoutImageResource::BrokenImage, layout_image_resource.cc:
// 156-169 @ d4ecdfed88f962439247c2ad36b8fe47805b1520). louis14 has no copy of
// the bitmap, so the icon paints nothing; only its size takes part in layout.
const (
	brokenImageWidth  = 14
	brokenImageHeight = 16
)

// getImgIntrinsicInfo returns an <img>'s natural size: its selected image's,
// divided by the density it was selected at (LayoutImageResource::
// GetNaturalDimensions, core/layout/layout_image_resource.cc:166-167 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The image's URL is completed
// against the owning document's base (Style.BaseDir) before it is fetched,
// as Blink's ImageLoader::ImageSourceToKURL does with
// resolver_document.CompleteURL(src)
// (third_party/blink/renderer/core/loader/image_loader.cc:746 @
// d4ecdfed88f962439247c2ad36b8fe47805b1520).
func getImgIntrinsicInfo(ctx *LayoutContext, node *LayoutInputNode) NaturalSizingInfo {
	if node.DOMNode.IsFallbackImage {
		return MakeFixedNaturalSizingInfo(geometry.SizeF{Width: brokenImageWidth, Height: brokenImageHeight})
	}
	if ctx == nil {
		return NaturalSizingInfoNone()
	}
	src := node.DOMNode.ImageSourceURL()
	if src == "" {
		return NaturalSizingInfoNone()
	}
	if s := node.Style(); s != nil {
		src = urlpkg.CompleteURL(src, s.BaseDir)
	}
	fetcher := images.FetcherWithCrossOrigin(ctx.ImageFetcher, node.DOMNode.CrossOriginAttribute())
	info, _ := imageNaturalSizingInfo(src, fetcher, styleImageOrientation(node.Style()))
	if ratio := node.DOMNode.ImageDevicePixelRatio(); ratio != 1 {
		// A 0x candidate's ratio is infinite: a size saturates as a
		// LayoutUnit does, and a dimension the image lacks stays 0 (in Blink
		// 0 times infinity is NaN, which gfx::SizeF clamps to 0).
		for _, dimension := range []*float64{&info.Size.Width, &info.Size.Height} {
			if *dimension > 0 {
				*dimension = min(*dimension*float64(ratio), layoutunit.IntMax)
			}
		}
	}
	return info
}

// styleImageOrientation is style's image-orientation
// (LayoutImageResource::ImageOrientation), respected without a style.
func styleImageOrientation(style *css.Style) graphics.RespectImageOrientationEnum {
	if style == nil {
		return graphics.RespectImageOrientation
	}
	return style.ImageOrientation()
}

// imageNaturalSizingInfo returns the natural dimensions of the image at the
// absolute URL src, oriented as respectOrientation says (LayoutImageResource::
// GetNaturalDimensions, core/layout/layout_image_resource.cc:145-170 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and whether the load failed
// (ErrorOccurred). An image louis14 does not load now (no fetcher) has
// none and has not failed.
func imageNaturalSizingInfo(src string, fetcher images.ImageFetcher, respectOrientation graphics.RespectImageOrientationEnum) (info NaturalSizingInfo, errorOccurred bool) {
	if !images.ImageLoadIsAttempted(src, fetcher) {
		return NaturalSizingInfoNone(), false
	}

	// An SVG image's natural dimensions are SVGImage::GetNaturalDimensions
	// (LayoutImageResource::GetNaturalDimensions, layout_image_resource.cc:
	// 153-158 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b). The resource is
	// recognised by content, not by URL extension.
	if svg := images.LoadSVGImageWithFetcher(src, fetcher); svg != nil {
		return svgIntrinsicInfo(svg.Sizing), false
	}

	// A bitmap's natural size is its oriented size when the style respects
	// the image orientation or the loader forces it (LayoutImageResource::
	// GetNaturalDimensions, image.Size(ImageOrientation()),
	// core/layout/layout_image_resource.cc:145-170 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	natW, natH, err := images.IntrinsicSizeWithFetcher(src, fetcher, respectOrientation)
	if err != nil || natW <= 0 || natH <= 0 {
		// No natural size. A broken <img> normally never gets here: the
		// layout disposition pass gives it fallback content, which is not
		// replaced (html.IsReplacedElement). Blink keeps a broken image's
		// width/height only through TreatImageAsReplaced + ShowAsReplaced on
		// the alt-text container (html_image_fallback_helper.cc:50-62,
		// :103-116 @ d4ecdfed88f962439247c2ad36b8fe47805b1520).
		return NaturalSizingInfoNone(), true
	}
	return MakeFixedNaturalSizingInfo(geometry.SizeF{Width: float64(natW), Height: float64(natH)}), false
}

// svgIntrinsicInfo converts an SVG image's natural dimensions
// (images.SVGSizingInfo.NaturalSize / NaturalRatio, SVGImage::
// GetNaturalDimensions) to NaturalSizingInfo; an absent natural width or
// height is 0.
func svgIntrinsicInfo(svg images.SVGSizingInfo) NaturalSizingInfo {
	var w, h float64
	nw, nh, hasW, hasH := svg.NaturalSize()
	if hasW {
		w = nw
	}
	if hasH {
		h = nh
	}
	var ratio geometry.SizeF
	if rw, rh := svg.NaturalRatio(); rw > 0 && rh > 0 {
		ratio = geometry.SizeF{Width: rw, Height: rh}
	}
	return naturalSizingInfo(w, h, ratio)
}
