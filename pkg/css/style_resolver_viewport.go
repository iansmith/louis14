package css

// ViewportStyle is the part of the LayoutView's ComputedStyle that
// StyleResolver::PropagateStyleToViewport fills from the document element
// and body: louis14 ports the writing mode of its writing-mode and
// direction block, its background block and the scrollbar-gutter,
// scrollbar-width and scrollbar-color of its "Misc" block. The viewport's overflow is not here: its only reader,
// LayoutView::CalculateScrollbarModes, takes it from the viewport-defining
// element (layout.LayoutView). Read by the view painter
// (pkg/render/view_painter.go) and by layout.LayoutView.
type ViewportStyle struct {
	// WritingMode is the propagated `writing-mode` value, "" when not
	// set: the body's when it propagates, else the document element's
	// (style_resolver.cc:3437-3445). The direction propagated with it is
	// not kept: louis14's only reader of the view's direction, the side of
	// its vertical scrollbar, takes the body's as Blink does (LayoutView::
	// ShouldPlaceBlockDirectionScrollbarOnLogicalLeft).
	WritingMode string
	// ScrollbarGutter and ScrollbarWidth are the document element's
	// `scrollbar-gutter` and `scrollbar-width` values, "" when not set
	// (style_resolver.cc:3648-3651).
	ScrollbarGutter, ScrollbarWidth string
	// ScrollbarColor is the document element's `scrollbar-color`
	// (style_resolver.cc:3652-3653): the colours of the viewport's
	// scrollbars.
	ScrollbarColor ScrollbarColorValue
	// BackgroundColor is the propagated used background-color
	// (VisitedDependentColor(background-color)).
	BackgroundColor Color
	// BackgroundLayers is a copy of the propagated fill layers, each with
	// its clip forced to border-box and `scroll` attachment turned into
	// `local`; nil when the propagated style has no image layers.
	BackgroundLayers *FillLayer
	// ImageRendering is the propagated image-rendering value ("" = auto).
	ImageRendering string
}

// HasBackground reports whether the style has a visible background: a
// non-transparent background-color (currentcolor resolved against the
// element's color) or any fill layer with an image, gradients included.
// Mirrors ComputedStyle::HasBackground (core/style/computed_style.cc:
// 2486-2504 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 has no
// compositor background-color animations.
func (s *Style) HasBackground() bool {
	if s == nil {
		return false
	}
	if s.UsedBackgroundColor().A > 0 {
		return true
	}
	return s.GetBackgroundLayers().AnyLayerHasImage()
}

// UsedBackgroundColor returns the used background-color, transparent when
// it is unset or unparseable (its initial value is transparent, not
// currentcolor, so VisitedDependentColor's fallback does not apply).
func (s *Style) UsedBackgroundColor() Color {
	if bg, ok := s.Get("background-color"); ok && bg != "" && bg != "transparent" {
		if c, ok := s.ResolvedColor(bg); ok {
			return c
		}
	}
	return Color{}
}

// PropagateStyleToViewport computes the viewport's style from the document
// element's style and the first body's style. bodyStyle is nil when body
// propagation is stopped or there is no body (StyleResolver::
// ShouldStopBodyPropagation, ported as layout.ShouldStopBodyPropagation
// because it reads the layout objects; layout.PropagateStyleToViewport
// resolves it). Mirrors StyleResolver::PropagateStyleToViewport
// (core/css/resolver/style_resolver.cc:3416-3651 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the writing mode from the
// body, else the root (:3437-3445); the root's background, or the
// body's when the root has none (:3447-3454), every propagated layer
// clipped to the border box (:3474-3477) and a `scroll` attachment made
// `local` (:3479-3485); scrollbar-gutter, scrollbar-width and
// scrollbar-color from the root (:3648-3653).
func PropagateStyleToViewport(documentElementStyle, bodyStyle *Style) ViewportStyle {
	vs := ViewportStyle{ScrollbarColor: ScrollbarColorValue{IsAuto: true}}
	writingModeStyle := documentElementStyle
	if bodyStyle != nil {
		writingModeStyle = bodyStyle
	}
	if writingModeStyle != nil {
		vs.WritingMode, _ = writingModeStyle.Get("writing-mode")
	}
	if documentElementStyle != nil {
		vs.ScrollbarGutter, _ = documentElementStyle.Get("scrollbar-gutter")
		vs.ScrollbarWidth, _ = documentElementStyle.Get("scrollbar-width")
		vs.ScrollbarColor = documentElementStyle.GetScrollbarColor()
	}

	backgroundStyle := documentElementStyle
	if bodyStyle != nil && !backgroundStyle.HasBackground() {
		backgroundStyle = bodyStyle
	}
	if backgroundStyle == nil {
		return vs
	}
	vs.BackgroundColor = backgroundStyle.UsedBackgroundColor()
	var prev *FillLayer
	for cur := backgroundStyle.GetBackgroundLayers(); cur != nil; cur = cur.Next {
		layer := *cur
		layer.Next = nil
		layer.Clip = BackgroundClipBorderBox
		if layer.Attachment == BackgroundAttachmentScroll {
			layer.Attachment = BackgroundAttachmentLocal
		}
		if prev == nil {
			vs.BackgroundLayers = &layer
		} else {
			prev.Next = &layer
		}
		prev = &layer
	}
	vs.ImageRendering, _ = backgroundStyle.Get("image-rendering")
	return vs
}
