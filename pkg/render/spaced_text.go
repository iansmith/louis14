package render

import (
	"slices"
	"sort"
	"unicode/utf8"

	"louis14/pkg/text"
	"louis14/pkg/wtf"
)

// spacedText is a stretch of a text drawn as a string, and the space at its two
// sides: before it, on its left, what justification puts there, and after it
// the letter-spacing and word-spacing too.
type spacedText struct {
	text    string
	inputs  fontFeatureInputs // to shape it with
	first   rune              // its first character in logical order (spacedClusters)
	before  float64
	spacing float64
}

// spacingOf returns str, a text of layer as a string is drawn (visualText), in
// logical order, and the space at both sides of the characters from start to
// end of that (sidesSpacingOf).
func (layer *PaintLayer) spacingOf(str string) (logical string, spacing func(start, end int) float64) {
	logical = layer.logicalText(str)
	sides := layer.sidesSpacingOf(str, logical)
	if sides == nil {
		return logical, func(int, int) float64 { return 0 }
	}
	return logical, func(start, end int) float64 {
		before, after := sides(start, end)
		return before + after
	}
}

// sidesSpacingOf returns the space on the left and on the right of the
// characters from start to end of logical, which is str in logical order, or
// nil if none has any. Layout has put the letter-spacing, the word-spacing and
// the space of justification into the shape result, which knows each cluster's
// (ShapeResult::ApplySpacingOrExpansion, platform/fonts/shaping/
// shape_result.cc:1116-1169 @ feb46ee808abee961e9321277b70b55697d3f8ad): no
// letter-spacing in a run of a cursive script, whatever the character, and one
// space for a ligature, at its last character.
//
// SVG text, whose layer has no result, has the spacing of its first character as
// a text of its own would.
func (layer *PaintLayer) sidesSpacingOf(str, logical string) func(start, end int) (before, after float64) {
	result, drawnOffset := layer.shapeResultOf(str), func(offset int) int { return offset }
	if result == nil && layer.HasFirstLineTextTransform && layer.Box.TextShapeResult != nil && str == layer.drawnText() {
		// The result is that of the text before ::first-line transforms
		// it (LOU-1403).
		var offsetMap wtf.TextOffsetMap
		layer.Box.Style.ApplyTextTransform(layer.Box.Text, ' ', &offsetMap)
		result, drawnOffset = layer.Box.TextShapeResult, offsetMap.MapOffset
	}
	if result == nil {
		if layer.LetterSpacing == 0 && layer.WordSpacing == 0 {
			return nil
		}
		rules := text.NewShapeResultSpacing(logical, true)
		rules.SetSpacing(layer.LetterSpacing, layer.WordSpacing)
		return func(start, _ int) (before, after float64) {
			c, _ := utf8.DecodeRuneInString(logical[start:])
			return 0, rules.ComputeSpacing(start, text.IsCursiveScriptCharacter(c))
		}
	}
	// The clusters with space, each side of one at the character it is beside:
	// the space on the left at the first character, or from right to left at
	// the last one, and the space on the right at the other.
	type space struct {
		at            int
		before, after float64
	}
	var spaces []space
	for _, c := range result.Clusters() {
		if c.SpacingBefore == 0 && c.Spacing == 0 {
			continue
		}
		first := space{at: drawnOffset(c.Start - layer.textStart), before: c.SpacingBefore}
		last := space{at: drawnOffset(c.End-layer.textStart) - 1, after: c.Spacing}
		if layer.isRightToLeft() {
			first.before, first.after = 0, c.Spacing
			last.before, last.after = c.SpacingBefore, 0
		}
		spaces = append(spaces, first, last)
	}
	if len(spaces) == 0 {
		return nil
	}
	return func(start, end int) (before, after float64) {
		first := sort.Search(len(spaces), func(i int) bool { return spaces[i].at >= start })
		for _, s := range spaces[first:] {
			if s.at >= end {
				break
			}
			before, after = before+s.before, after+s.after
		}
		return before, after
	}
}

// shapeResultOf returns the shape result of layer's fragment if str is the
// fragment's text, as a string is drawn (visualText), and else nil. The text
// starts at textStart of the result's.
func (layer *PaintLayer) shapeResultOf(str string) *text.ShapeResult {
	if box := layer.Box; box != nil && box.TextShapeResult != nil && str == layer.visualText(box.Text) {
		return box.TextShapeResult
	}
	return nil
}

// spacedClusters cuts str, the text of layer's fragment or a part of it as a
// string is drawn (visualText), into its grapheme clusters, from left to right,
// each with the space at its sides. The string paths have the space where the
// glyphs of a shape result have it: the letter-spacing right of each cluster, in
// right-to-left text too (sidesSpacingOf).
func (layer *PaintLayer) spacedClusters(str string) []spacedText {
	logical := layer.logicalText(str)
	return layer.clustersWithSpacing(str, logical, layer.sidesSpacingOf(str, logical))
}

// clustersWithSpacing is spacedClusters, given str in logical order and the
// space at the sides of its characters (sidesSpacingOf).
func (layer *PaintLayer) clustersWithSpacing(str, logical string, sides func(start, end int) (before, after float64)) []spacedText {
	rtl, inputs := layer.isRightToLeft(), layer.stringInputs(str)
	ends := text.GraphemeClusterEnds(logical)
	clusters := make([]spacedText, len(ends))
	start := 0
	for i, end := range ends {
		c := &clusters[i]
		c.text, c.inputs = logical[start:end], inputs.from(start)
		c.first, _ = utf8.DecodeRuneInString(c.text)
		if sides != nil {
			c.before, c.spacing = sides(start, end)
		}
		if rtl {
			c.text, c.inputs = str[len(str)-end:len(str)-start], inputs.from(len(str)-end)
		}
		start = end
	}
	if rtl {
		slices.Reverse(clusters)
	}
	return clusters
}

// spacedPieces is spacedClusters with the clusters that no space parts joined,
// so that they are shaped together.
func (layer *PaintLayer) spacedPieces(str string) []spacedText {
	inputs, logical := layer.stringInputs(str), layer.logicalText(str)
	sides := layer.sidesSpacingOf(str, logical)
	if sides == nil {
		return []spacedText{{text: str, inputs: inputs}}
	}
	var pieces []spacedText
	end, pieceStart := 0, 0
	for _, c := range layer.clustersWithSpacing(str, logical, sides) {
		if n := len(pieces); n == 0 || pieces[n-1].spacing != 0 || c.before != 0 {
			pieces, pieceStart = append(pieces, spacedText{inputs: inputs.from(end), before: c.before}), end
		}
		end += len(c.text)
		piece := &pieces[len(pieces)-1]
		piece.text, piece.spacing = str[pieceStart:end], c.spacing
	}
	return pieces
}

// logicalText is str, a text of layer as a string is drawn (visualText), in
// logical order, with the mirrored characters still mirrored.
func (layer *PaintLayer) logicalText(str string) string {
	if !layer.isRightToLeft() {
		return str
	}
	runes := []rune(str)
	slices.Reverse(runes)
	return string(runes)
}

// textPart returns the layer of the characters from from to to of the text of
// layer's fragment. Its box is a copy of the fragment's, with the whole
// fragment's TextShapeResult, in which the text starts at textStart.
func (layer *PaintLayer) textPart(from, to int) PaintLayer {
	part, box := *layer, *layer.Box
	box.Text = box.Text[from:to]
	part.Box = &box
	part.textStart += from
	return part
}
