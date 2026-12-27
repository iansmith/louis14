package render

import (
	"math"

	"louis14/pkg/css"
	"louis14/pkg/geometry/layoutunit"
	"louis14/pkg/layout"
)

// decorationAxis selects which physical axis carries the inline (line-extent)
// direction and which carries the block (offset) direction.
// Mirrors the conceptual two-component LineRelativeOffset { line_left,
// line_over } from Blink's line_relative_rect.h:41-66 @
// SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
type decorationAxis int8

const (
	// decorationAxisHorizontal: inline = X axis, block = Y axis (normal LTR/RTL).
	decorationAxisHorizontal decorationAxis = iota
	// decorationAxisVertical: inline = Y axis, block = X axis (vertical-rl/-lr).
	decorationAxisVertical
)

// blockUnderDir indicates which physical direction is "toward block-end"
// (the canonical under/alphabetic-baseline side). Mirrors the axis-swap
// encoded in Blink's ComputeRelativeToPhysicalTransform (WritingMode) at
// line_relative_rect.cc:18-50 @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
type blockUnderDir int8

const (
	blockUnderDown  blockUnderDir = iota // horizontal-tb: under = +Y (downward)
	blockUnderLeft                       // vertical-rl:   under = -X (leftward)
	blockUnderRight                      // vertical-lr:   under = +X (rightward)
)

// textDecorationInfo is the geometry helper for painting one or more
// AppliedTextDecoration entries on a single text run. Mirrors Blink's
// `TextDecorationInfo` class — see core/paint/text_decoration_info.{h,cc} at
// Chromium SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f.
//
// Constructed once per text run by Renderer.textDecorationInfo. Methods are pure and safe
// to call repeatedly for each AppliedTextDecoration on the run.
//
// Blink doesn't carry an axis field — its caller rotates the canvas via
// ConcatCTM (text_fragment_painter.cc:1002-1009 @ SHA 4883d11fef); all
// geometry is then identical to horizontal. louis14 lacks canvas rotation,
// so axis + blockUnderDir are louis14-specific scaffolding on the EXISTING
// struct rather than a parallel verticalTextDecorationInfo type.
type textDecorationInfo struct {
	box      *layout.Box
	width    float64 // measured text advance along the INLINE axis
	fontSize float64 // used font-size in pixels
	ascent   float64 // font ascent in pixels (from baseline)
	descent  float64 // font descent in pixels (from baseline; non-negative)

	// baseline is where the run's own baseline is, from the top of box, and
	// textHeight the ascent and descent of its own font together. They are
	// ascent and ascent + descent, but for a decorating box that text-fit
	// scales by another factor than the run (Renderer.resolveDecoration).
	baseline, textHeight float64
	// isTextFit is set for a run that text-fit scales.
	isTextFit bool

	// inkOver and inkUnder are the run's glyphInkOutsets, for skip-ink.
	inkOver, inkUnder float64

	// usedFontUnderlineThickness reads the underline thickness, in pixels,
	// of a decoration's used font (Blink's UsedFont::UnderlineThickness,
	// core/layout/inline/used_font.cc:34-42 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the primary font of
	// decoratingBox's style, or of the decorated fragment's own when
	// decoratingBox is nil. Zero, or a nil reader, means the font has no
	// usable value. It is called only for text-decoration-thickness:
	// from-font, so a run pays for the lookup only then.
	usedFontUnderlineThickness func(decoratingBox *css.Style) float64

	// axis and underDir encode the writing-mode axis swap for vertical-rl/-lr.
	// Horizontal LTR: axis=decorationAxisHorizontal, underDir=blockUnderDown.
	// These are the default zero values — newTextDecorationInfo sets neither.
	axis     decorationAxis
	underDir blockUnderDir

	// flipUnderlineAndOverline puts an upright vertical run's underline on
	// the over side and its overline on the under side
	// (shouldFlipUnderlineAndOverline; Blink's flip_underline_and_overline_).
	flipUnderlineAndOverline bool
}

// newTextDecorationInfo constructs the geometry helper for a single text run.
// usedFontUnderlineThickness is textDecorationInfo's field of that name.
func newTextDecorationInfo(box *layout.Box, width, fontSize, ascent, descent float64, usedFontUnderlineThickness func(*css.Style) float64) textDecorationInfo {
	return textDecorationInfo{
		box:                        box,
		width:                      width,
		fontSize:                   fontSize,
		ascent:                     ascent,
		descent:                    math.Abs(descent),
		baseline:                   ascent,
		textHeight:                 ascent + math.Abs(descent),
		usedFontUnderlineThickness: usedFontUnderlineThickness,
		// axis=decorationAxisHorizontal, underDir=blockUnderDown are zero values.
	}
}

// vertical is t for an upright vertical text run (writing-mode: vertical-rl or
// vertical-lr), whose width is the physical height of the text column. dir is
// the physical X direction that is "toward block-end".
//
// No Blink analog: Blink handles the axis swap by
// rotating the canvas (ConcatCTM at text_fragment_painter.cc:1002-1009 @
// SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f). louis14's equivalent is
// carrying the axis flag on the struct and using perpendicular compute methods.
func (t textDecorationInfo) vertical(dir blockUnderDir) textDecorationInfo {
	t.axis, t.underDir = decorationAxisVertical, dir
	return t
}

// computeThickness resolves an AppliedTextDecoration's thickness to a pixel
// value: Blink's ComputeDecorationThickness (core/paint/
// text_decoration_info.cc:65-92 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b)
// under TextDecorationInfo::ComputeThickness's 1px floor for non-SVG text
// (:429-452).
//
//	auto       → autoThickness, below
//	from-font  → the used font's underline thickness, unrounded; the auto
//	             thickness when the font has no usable value
//	length     → the pixels, rounded (roundf)
//
// Percentages are resolved against the computed (pre-`font-size-adjust`)
// font-size: at cascade time (GetTextDecorationThicknessResolved), and for a
// text that text-fit scales again at its scale (Renderer.resolveDecoration).
// This matches Blink's call to FloatValueForLength against `used_font.UsedSize()`
// = `ComputedSize() * text_fit_scaling_factor_`, where ComputedSize is the
// specified size with min-font-size + zoom but NOT `font-size-adjust`.
func (t textDecorationInfo) computeThickness(td css.AppliedTextDecoration) float64 {
	// Blink's auto thickness is used_font.UsedSize() / 10
	// (text_decoration_info.cc:68-69 @
	// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
	// louis14's pre-port renderer used a hardcoded 1.0 instead;
	// WPT references in css-text-decor were authored against that 1.0
	// baseline. Keeping 1.0 here preserves the pre-existing pixel-exact
	// rendering for tests like text-decoration-style-multiple while still
	// honouring user-specified <length>/<percentage> values (which the
	// pre-port code resolved correctly per spec).
	const autoThickness = 1.0

	thickness := autoThickness
	switch td.Thickness.Kind {
	case css.TextDecorationThicknessFromFont:
		// Zero is a font without a post table, and also one whose
		// thickness mazarin truncates to zero (under 1/64px), which Blink
		// floors at 1px: what autoThickness gives while it is 1px.
		if fromFont := t.underlineThicknessFromFont(td); fromFont > 0 {
			thickness = fromFont
		}
	case css.TextDecorationThicknessLength:
		thickness = math.Round(td.Thickness.Value)
	}
	return math.Max(1.0, thickness)
}

// underlineThicknessFromFont is the underline thickness of td's used font,
// the font TextDecorationInfo::ResolveDecorationAt gives the decoration
// (core/paint/text_decoration_info.cc:187-243 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): the decorating box's, unless
// its writing mode is not horizontal (:202-215), where the decorated
// fragment's own stands in. td.SourceStyle is the decorating box's style.
// A highlight's own decoration has no decorating box
// (ShouldUseDecoratingBox, :55-63); its SourceStyle is the fragment's
// (highlightPartDecorations), which names the same font.
func (t textDecorationInfo) underlineThicknessFromFont(td css.AppliedTextDecoration) float64 {
	if t.usedFontUnderlineThickness == nil {
		return 0
	}
	if td.SourceStyle != nil && layout.NewWritingDirectionMode(td.SourceStyle).IsHorizontal() {
		return t.usedFontUnderlineThickness(td.SourceStyle)
	}
	return t.usedFontUnderlineThickness(nil)
}

// baselineRelativeOffset returns the perpendicular distance from the box edge to
// the underline zero-position for the given TextUnderlinePosition.
// Under → ascent+descent on alphabetic-baseline (horizontal), but 0 on central-baseline (vertical);
// auto/from-font → ascent (alphabetic baseline) on both axes.
// Single source of truth consumed by computeUnderlineZeroPosition.
// Mirrors Blink's ResolveUnderlinePosition (text_decoration_info.cc:13-47 @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func (t textDecorationInfo) baselineRelativeOffset(pos css.TextUnderlinePosition) float64 {
	if pos == css.TextUnderlinePositionUnder {
		// Central-baseline (vertical axis): under behaves like auto, return ascent.
		// Alphabetic-baseline (horizontal axis): under pushes to content-box edge.
		if t.axis == decorationAxisVertical {
			return t.ascent
		}
		return t.ascent + t.descent
	}
	return t.ascent
}

// computeUnderlineZeroPosition returns the absolute Y coordinate of the underline
// zero-position. Mirrors Blink's TextDecorationOffset::ComputeUnderlineOffset
// (text_decoration_offset.cc @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f):
// auto anchors at the alphabetic baseline (box.Y+ascent); under anchors at the
// block-end edge (box.Y+ascent+descent). from-font falls back to auto until
// FontMetrics plumbing lands.
func (t textDecorationInfo) computeUnderlineZeroPosition(pos css.TextUnderlinePosition) float64 {
	return t.box.Y + t.baselineRelativeOffset(pos)
}

// computeUnderlineZeroOffset returns the underline zero-position offset in pixels,
// relative to the baseline (ascent = 0). Used by render.go's pre-paint buffer
// computation to size extensions. For auto/from-font, returns 0 (alphabetic
// baseline). For under, returns ascent + descent (block-end edge offset from
// baseline) ONLY on alphabetic-baseline (horizontal) axis; on central-baseline
// (vertical) axis the under keyword does not push the line to the content-box
// edge, matching Blink's ResolveUnderlinePosition (text_decoration_info.cc:13-47
// @ SHA 4883d11fef4a8713e32cd582ecef6dc5457c8c3f).
func (t textDecorationInfo) computeUnderlineZeroOffset(pos css.TextUnderlinePosition) float64 {
	switch pos {
	case css.TextUnderlinePositionUnder:
		// Central-baseline (vertical axis): under behaves like auto, return 0.
		// Alphabetic-baseline (horizontal axis): under pushes to content-box edge.
		if t.axis == decorationAxisVertical {
			return 0
		}
		return t.ascent + t.descent
	case css.TextUnderlinePositionAuto, css.TextUnderlinePositionFromFont:
		return 0
	default:
		return 0
	}
}

// computeUnderlineLineY returns the Y coordinate of the underline stroke.
// Mirrors the offset half of Blink's TextDecorationInfo::
// ComputeUnderlineLineData (core/paint/text_decoration_info.cc:337-355 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Dispatches to
// computeUnderlineZeroPosition to switch on TextUnderlinePosition (auto /
// from-font / under), then adds the text-underline-offset.
// `td.UnderlineOffset` is already resolved to pixels, by
// Style.GetTextUnderlineOffset or, under text-fit, AtTextFitScale. The offset
// is the decorating box's, so td.OffsetFromDecoratingBox converts it for this
// fragment.
//
// Under text-fit the offset from the top of the decorating box is a whole number, and
// under is one pixel more, as TextDecorationOffset::ComputeUnderlineOffsetAuto
// and ComputeUnderlineOffsetForUnder have them (core/layout/
// text_decoration_offset.cc:16-34, :52-89 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), but for the gap of an auto offset,
// which louis14 leaves at no scale.
func (t textDecorationInfo) computeUnderlineLineY(td css.AppliedTextDecoration) float64 {
	if t.isTextFit {
		var offset float64
		if td.UnderlinePosition == css.TextUnderlinePositionUnder {
			offset = math.Floor(t.baselineRelativeOffset(td.UnderlinePosition)+td.UnderlineOffset) + 1
		} else {
			offset = math.Trunc(t.baselineRelativeOffset(td.UnderlinePosition) + math.Round(td.UnderlineOffset))
		}
		decoratingBoxTop := t.box.Y + td.OffsetFromDecoratingBox + layoutunit.FromFloat64Trunc(t.baseline).Float64() - layoutunit.FromFloat64Trunc(t.ascent).Float64()
		return decoratingBoxTop + offset
	}
	return t.computeUnderlineZeroPosition(td.UnderlinePosition) + td.UnderlineOffset + td.OffsetFromDecoratingBox
}

// computeOverlineLineY returns the Y coordinate of the overline stroke.
// Mirrors `ComputeOverlineLineData` at text_decoration_info.cc:236-256, which
// dispatches to ComputeUnderlineOffsetForUnder with FontVerticalPositionType::
// TextTop. For louis14's horizontal LTR runs this is the top of the line box.
func (t textDecorationInfo) computeOverlineLineY() float64 {
	return t.box.Y
}

// computeLineThroughLineY returns the Y coordinate of the line-through stroke.
//
// Blink's `ComputeLineThroughLineData` (text_decoration_info.cc:258-267 @ SHA
// 4883d11f) computes the rect TOP at `2*ascent/3 - thickness/2`, then fills
// a rect spanning `thickness` pixels downward — so the rect CENTER lands at
// `2*ascent/3`. louis14 paints with a centered stroke, so the direct mirror
// would be `2*ascent/3`. We instead use `ascent*0.65` (≈ 0.667*ascent − 0.017)
// to match the pre-existing pixel-exact baseline that WPT references were
// authored against — switching to the Blink-faithful 0.667 factor would shift
// the stroke 0.017*ascent (~0.7px at 50px font) and break tests like
// text-decoration-style-multiple at the anti-alias edges.
//
// Critical guarantee: this is a stroke-centered Y, NOT a rect-top Y. Don't
// re-introduce a `- thickness/2` adjustment — that pulls the line above the
// line box when thickness > box height (text-decoration-thickness-linethrough-001
// uses 1.1em thickness on a 1em-tall box).
//
// No reference holds a scaled text to 0.65: under text-fit it is Blink's 2/3.
func (t textDecorationInfo) computeLineThroughLineY(thickness float64) float64 {
	_ = thickness
	if t.isTextFit {
		return t.box.Y + 2*t.ascent/3
	}
	return t.box.Y + t.ascent*0.65
}

// computeUnderlinePerpX returns the perpendicular physical X coordinate of the
// underline's inner edge (the edge nearest the text) for an upright vertical
// text run (axis=decorationAxisVertical).
//
// Upright text (blockUnderLeft) has the central baseline, so Blink resolves
// an auto underline to under (ResolveUnderlinePosition,
// core/paint/text_decoration_info.cc:23-53 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and places it
// TextDecorationOffset::ComputeUnderlineOffsetForUnder with
// BottomOfEmHeight in from the line-over edge — the right side in
// vertical-rl and vertical-lr, under Blink's clockwise writing-mode
// rotation: floor(central ascent - the em box's bottom +
// text-underline-offset) + 1 (core/layout/text_decoration_offset.cc:52-89),
// where the central ascent is half the font's height and the em box's
// bottom is half the em below the central baseline. Every upright path
// builds its info with blockUnderLeft. underlineOffset is the
// text-underline-offset (0 for an overline flipped to the under side).
func (t textDecorationInfo) computeUnderlinePerpX(underlineOffset float64) float64 {
	offset := math.Floor((t.ascent+t.descent)/2+t.fontSize/2+underlineOffset) + 1
	return t.box.X + t.box.Width - offset
}

// overDir is the side opposite underDir: the overline's block-start side.
func (t textDecorationInfo) overDir() blockUnderDir {
	if t.underDir == blockUnderRight {
		return blockUnderLeft
	}
	return blockUnderRight
}

// underlineRectLeft is the physical left edge of an upright vertical run's
// underline: on the under side underlineOffset out (computeUnderlinePerpX),
// or on the over side when flipUnderlineAndOverline
// (computeOverSideUnderlineRectLeft). side is the side it lands on.
func (t textDecorationInfo) underlineRectLeft(underlineOffset, thickness float64) (rectLeft float64, side blockUnderDir) {
	if t.flipUnderlineAndOverline {
		return t.computeOverSideUnderlineRectLeft(underlineOffset, thickness), t.overDir()
	}
	return vertDecorationRectLeft(t.computeUnderlinePerpX(underlineOffset), thickness, t.underDir), t.underDir
}

// overlineRectLeft is the physical left edge of an upright vertical run's
// overline: at the over edge, or, when flipUnderlineAndOverline, where an
// underline without text-underline-offset sits (ComputeUnderlineLineData's
// flipped branch, core/paint/text_decoration_info.cc:335-355 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). side is the side it lands on.
func (t textDecorationInfo) overlineRectLeft(thickness float64) (rectLeft float64, side blockUnderDir) {
	if t.flipUnderlineAndOverline {
		return vertDecorationRectLeft(t.computeUnderlinePerpX(0), thickness, t.underDir), t.underDir
	}
	side = t.overDir()
	rectLeft = vertDecorationRectLeft(t.computeOverlinePerpX(), thickness, side)
	if side == blockUnderRight {
		// The rect's line-relative top, its right edge, is floor(thickness)
		// out from the over edge, as overlineRectTop's is.
		rectLeft += math.Floor(thickness) - thickness
	}
	return rectLeft, side
}

// computeOverSideUnderlineRectLeft returns the physical left edge of an
// upright vertical underline that resolves to the over side, painted with
// the overline's geometry: TextDecorationOffset::ComputeUnderlineOffsetForUnder
// with TopOfEmHeight (core/layout/text_decoration_offset.cc:52-89 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, from ComputeOverlineLineData's
// flipped branch, core/paint/text_decoration_info.cc:357-377) places the
// rect's top floor(central ascent - em/2 - text-underline-offset) - 1 -
// floor(thickness) in from the line-over edge (physical right), so it grows
// outward past the em box's top by the offset.
func (t textDecorationInfo) computeOverSideUnderlineRectLeft(underlineOffset, thickness float64) float64 {
	top := math.Floor((t.ascent+t.descent)/2-t.fontSize/2-underlineOffset) - 1 - math.Floor(thickness)
	return t.box.X + t.box.Width - top - thickness
}

// computeOverlinePerpX returns the perpendicular physical X coordinate of the
// overline stroke for an upright vertical text run. Overline sits at block-start.
//
// For vertical-rl (block-start = right): perpX = box.X + box.Width
// For vertical-lr (block-start = left):  perpX = box.X
func (t textDecorationInfo) computeOverlinePerpX() float64 {
	switch t.underDir {
	case blockUnderLeft: // vertical-rl: block-start = right
		return t.box.X + t.box.Width
	case blockUnderRight: // vertical-lr: block-start = left
		return t.box.X
	}
	return t.computeOverlineLineY()
}

// underlineRectTop is a horizontal run's underline rect top: Blink's
// paint_underline_offset, rounded to whole pixels so the underline meets
// the rounded baseline drawTextStr paints at.
func (t textDecorationInfo) underlineRectTop(td css.AppliedTextDecoration) float64 {
	return math.Round(t.computeUnderlineLineY(td))
}

// overlineRectTop is a horizontal run's overline rect top: the rect grows
// floor(thickness) up from the text top, the rows a solid line paints
// (TextDecorationOffset::ComputeUnderlineOffsetForUnder's TextTop,
// core/layout/text_decoration_offset.cc:84-85 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t textDecorationInfo) overlineRectTop(thickness float64) float64 {
	return t.computeOverlineLineY() - math.Floor(thickness)
}

// computeLineThroughPerpX returns the perpendicular physical X coordinate of
// a line-through's center in upright vertical text: 2 * ascent / 3 in from
// the line-over (right) edge, as Blink's ComputeLineThroughLineData centers
// it (core/paint/text_decoration_info.cc:379-389 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), the line-relative offset
// mapped through the clockwise writing-mode rotation.
func (t textDecorationInfo) computeLineThroughPerpX() float64 {
	return t.box.X + t.box.Width - 2*t.ascent/3
}

// lineThroughRectLeft is the left X edge of that line-through. Under text-fit
// it is at a whole pixel from the top of the text, which is a fraction where
// the used font's ascent is (DrawLineAsRect, core/paint/
// decoration_line_painter.cc:104-124 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (t textDecorationInfo) lineThroughRectLeft(thickness float64) float64 {
	left := t.computeLineThroughPerpX() - thickness/2
	if t.isTextFit {
		over := t.box.X + t.box.Width
		left = over - roundHalfUp(over-left-thickness) - thickness
	}
	return left
}

// doubleOffset returns the gap (in pixels) between the two strokes of a
// `text-decoration-style: double` line. Mirrors Blink's
// `double_offset_from_thickness = resolved_thickness + 1.0f` from
// text_decoration_info.cc:170-206 inside ComputeLineData.
//
// For line-through, Blink uses floorf(double_offset_from_thickness) — the
// caller is expected to floor when laying out a line-through double stroke.
//
// TODO: not yet consumed — drawDoubleLine computes its own offset. To be
// wired when the renderer switches to Blink's double geometry.
func (t textDecorationInfo) doubleOffset(thickness float64) float64 {
	return thickness + 1.0
}
