package render

import (
	"slices"
	"sort"
	"unicode/utf8"

	"louis14/pkg/text"
)

// spacedText is a stretch of a text drawn as a string, and the letter-spacing
// and word-spacing after it.
type spacedText struct {
	text    string
	inputs  fontFeatureInputs // to shape it with
	first   rune              // its first character in logical order (spacedClusters)
	spacing float64
}

// spacingOf returns str, a text of layer as a string is drawn (visualText), in
// logical order, and the letter-spacing and word-spacing of the characters from
// start to end of that. Layout has put the spacing into the shape result, which
// knows each cluster's (ShapeResult::ApplySpacing): none in a run of a cursive
// script, whatever the character, and one for a ligature, at its last character.
//
// A text that is not the result's has the spacing of its first character as a
// text of its own would: SVG text, whose layer has no result, and one that
// ::first-line transforms (LOU-1403).
func (layer *PaintLayer) spacingOf(str string) (logical string, spacing func(start, end int) float64) {
	logical = layer.logicalText(str)
	if layer.LetterSpacing == 0 && layer.WordSpacing == 0 {
		return logical, func(int, int) float64 { return 0 }
	}
	if result := layer.shapeResultOf(str); result != nil {
		clusters, rtl := result.Clusters(), layer.isRightToLeft()
		// The spacing is right of the cluster: after its last character, or
		// its first from right to left.
		at := func(c text.ShapeResultCluster) int {
			if rtl {
				return c.Start - layer.textStart
			}
			return c.End - 1 - layer.textStart
		}
		return logical, func(start, end int) float64 {
			sum := 0.0
			first := sort.Search(len(clusters), func(i int) bool { return at(clusters[i]) >= start })
			for i := first; i < len(clusters) && at(clusters[i]) < end; i++ {
				sum += clusters[i].Spacing
			}
			return sum
		}
	}
	rules := text.NewShapeResultSpacing(logical, true)
	rules.SetSpacing(layer.LetterSpacing, layer.WordSpacing)
	return logical, func(start, _ int) float64 {
		c, _ := utf8.DecodeRuneInString(logical[start:])
		return rules.ComputeSpacing(start, text.IsCursiveScriptCharacter(c))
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
// each with the spacing after it. The string paths have the spacing where the
// glyphs of a shape result have it: right of each cluster, in right-to-left
// text too (ShapeResult::ApplySpacingOrExpansion, platform/fonts/shaping/
// shape_result.cc:1116-1169 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (layer *PaintLayer) spacedClusters(str string) []spacedText {
	rtl, inputs := layer.isRightToLeft(), layer.stringInputs(str)
	logical, spacing := layer.spacingOf(str)
	ends := text.GraphemeClusterEnds(logical)
	clusters := make([]spacedText, len(ends))
	start := 0
	for i, end := range ends {
		c := &clusters[i]
		c.text, c.inputs = logical[start:end], inputs.from(start)
		c.first, _ = utf8.DecodeRuneInString(c.text)
		c.spacing = spacing(start, end)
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

// spacedPieces is spacedClusters with the clusters that no spacing parts joined,
// so that they are shaped together.
func (layer *PaintLayer) spacedPieces(str string) []spacedText {
	inputs := layer.stringInputs(str)
	if layer.LetterSpacing == 0 && layer.WordSpacing == 0 {
		return []spacedText{{text: str, inputs: inputs}}
	}
	var pieces []spacedText
	start, end := 0, 0
	for _, c := range layer.spacedClusters(str) {
		end += len(c.text)
		if c.spacing != 0 || end == len(str) {
			pieces = append(pieces, spacedText{text: str[start:end], inputs: inputs.from(start), spacing: c.spacing})
			start = end
		}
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
