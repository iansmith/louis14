package layout

import (
	"slices"

	"louis14/pkg/css"
	"louis14/pkg/text"
)

// glyphOrientation is the orientation the glyphs of a run of mixed text
// stand in: a rotated run is horizontal typography.
func glyphOrientation(o text.RenderOrientation) css.FontOrientation {
	if o == text.OrientationKeep {
		return css.FontOrientationVerticalUpright
	}
	return css.FontOrientationVerticalRotated
}

// orientationSegment is a part of a text fragment's content whose
// characters stand one way: its text, its place in the fragment, and the
// style it is painted in. first and last tell whether it holds the content's
// logical start and end.
type orientationSegment struct {
	text         string
	start        int // of text in the content
	offset, size float64
	style        *css.Style
	first, last  bool
}

// decorations returns tds, the decorations of a fragment of the inline size
// size, as the segment paints them: their decorating boxes stay where they
// are, and a line goes on into the segments beside this one. nil tds stand
// for those of the style, whose decorating box is the fragment.
func (s orientationSegment) decorations(tds []css.AppliedTextDecoration, size float64) []css.AppliedTextDecoration {
	if s.first && s.last {
		return tds
	}
	if tds == nil {
		tds = s.style.GetAppliedTextDecorations()
	}
	cut := slices.Clone(tds)
	for i := range cut {
		td := &cut[i]
		if !td.HasDecoratingBox {
			td.HasDecoratingBox, td.IsFirstFragment, td.IsLastFragment = true, true, true
			td.DecoratingBoxOffsetX, td.DecoratingBoxWidth = 0, size
		}
		td.DecoratingBoxOffsetX -= s.offset
		td.IsFirstFragment = td.IsFirstFragment && s.first
		td.IsLastFragment = td.IsLastFragment && s.last
		td.JoinedAtLeft = td.JoinedAtLeft || s.offset > 0
		td.JoinedAtRight = td.JoinedAtRight || s.offset+s.size < size
	}
	return cut
}

// segmentFontOrientation cuts content, a text fragment's of the inline size
// size, into upright and rotated segments under text-orientation: mixed.
// Blink keeps one fragment and records the segments beside the item
// (InlineNode::SegmentFontOrientation, core/layout/inline/inline_node.cc:
// 1289-1329 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), so the shape
// result holds glyphs of both kinds. louis14 paints a fragment's text one
// way, so each segment becomes a fragment; the item is not cut, and line
// breaking sees it whole. The style of an upright segment differs in
// text-orientation only: the font stays that of mixed, as in Blink.
func segmentFontOrientation(content string, size float64, style *css.Style, wdm WritingDirectionMode, bidiLevel int, fonts text.FontConfig) []orientationSegment {
	whole := []orientationSegment{{text: content, size: size, style: style, first: true, last: true}}
	orientation := measurementOrientation(style, wdm)
	if orientation != css.FontOrientationVerticalMixed {
		return whole
	}
	runs := text.OrientationRuns(content)
	upright := func() *css.Style {
		s := style.Clone()
		s.Set("text-orientation", "upright")
		return s
	}
	if len(runs) == 1 {
		if runs[0].Orientation == text.OrientationKeep {
			whole[0].style = upright()
		}
		return whole
	}
	fontSize, _, _, _, _ := fontPropsFromStyle(style)
	font := resolveFont(style, fonts)
	features := text.GetFontFeatures(style)
	letterSpacing, wordSpacing := style.GetLetterSpacing(), style.GetWordSpacing()
	var uprightStyle *css.Style
	segments := make([]orientationSegment, len(runs))
	start := 0.0
	for i, run := range runs {
		// As the line breaker measured the text before the next segment,
		// and the letter-spacing after that text.
		end := size
		if i < len(runs)-1 {
			end = min(size, letterSpacing+measureTextContent(content[:run.End], fontSize, font, features, letterSpacing, wordSpacing, orientation))
		}
		segment := orientationSegment{text: content[run.Start:run.End], start: run.Start, offset: start, size: end - start, style: style, first: i == 0, last: i == len(runs)-1}
		if run.Orientation == text.OrientationKeep {
			if uprightStyle == nil {
				uprightStyle = upright()
			}
			segment.style = uprightStyle
		}
		if DirectionFromLevel(bidiLevel) == DirectionRTL {
			segment.offset = size - end
		}
		segments[i] = segment
		start = end
	}
	if DirectionFromLevel(bidiLevel) == DirectionRTL {
		slices.Reverse(segments) // a line's fragments are in visual order
	}
	return segments
}
