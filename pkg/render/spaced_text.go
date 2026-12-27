package render

import (
	"slices"
	"unicode/utf8"

	"louis14/pkg/text"
)

// spacedText is a stretch of a text drawn as a string, and the letter-spacing
// and word-spacing after it.
type spacedText struct {
	text    string
	first   rune // its first character in logical order (spacedClusters)
	spacing float64
}

// spacingOf is the letter-spacing and word-spacing of the characters of str, a
// text of layer in logical order, which layout has put into the advances of the
// text's shape result (ShapeResultSpacing). It is nil when there is none. White
// space at the start of a painted text has not collapsed, so word-spacing goes
// to it too.
func (layer *PaintLayer) spacingOf(str string) *text.ShapeResultSpacing {
	spacing := text.NewShapeResultSpacing(str, true)
	if !spacing.SetSpacing(layer.LetterSpacing, layer.WordSpacing) {
		return nil
	}
	return spacing
}

// spacedClusters cuts str, the text of layer's fragment or a part of it as a
// string is drawn (visualText), into its grapheme clusters, from left to right,
// each with the spacing after it. The string paths have the spacing where the
// glyphs of a shape result have it: right of each cluster, in right-to-left
// text too (ShapeResult::ApplySpacingOrExpansion, platform/fonts/shaping/
// shape_result.cc:1116-1169 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func (layer *PaintLayer) spacedClusters(str string) []spacedText {
	rtl := layer.isRightToLeft()
	logical := str
	if rtl {
		logical = reverseRunes(str)
	}
	spacing := layer.spacingOf(logical)
	ends := text.GraphemeClusterEnds(logical)
	clusters := make([]spacedText, len(ends))
	start := 0
	for i, end := range ends {
		c := &clusters[i]
		c.text = logical[start:end]
		c.first, _ = utf8.DecodeRuneInString(c.text)
		c.spacing = clusterSpacing(spacing, logical, start)
		if rtl {
			c.text = str[len(str)-end : len(str)-start]
		}
		start = end
	}
	if rtl {
		slices.Reverse(clusters)
	}
	return clusters
}

// clusterSpacing is the spacing of the cluster of str that starts at start: that
// of its first character. spacing is str's (spacingOf).
func clusterSpacing(spacing *text.ShapeResultSpacing, str string, start int) float64 {
	if spacing == nil {
		return 0
	}
	c, _ := utf8.DecodeRuneInString(str[start:])
	return spacing.ComputeSpacing(start, text.IsCursiveScriptCharacter(c))
}

// spacedPieces is spacedClusters with the clusters that no spacing parts joined,
// so that they are shaped together.
func (layer *PaintLayer) spacedPieces(str string) []spacedText {
	if layer.LetterSpacing == 0 && layer.WordSpacing == 0 {
		return []spacedText{{text: str}}
	}
	var pieces []spacedText
	start, end := 0, 0
	for _, c := range layer.spacedClusters(str) {
		end += len(c.text)
		if c.spacing != 0 || end == len(str) {
			pieces = append(pieces, spacedText{text: str[start:end], spacing: c.spacing})
			start = end
		}
	}
	return pieces
}

// reverseRunes is the visual text of a right-to-left fragment (visualText) in
// logical order, or the other way round, with its characters unchanged.
func reverseRunes(str string) string {
	runes := []rune(str)
	slices.Reverse(runes)
	return string(runes)
}
