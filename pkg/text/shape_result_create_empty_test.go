package text

import (
	"testing"

	"louis14/pkg/geometry"
)

// TestCreateEmptyShapeResult: the result has the direction of the other and no
// characters, so that the first range copied to it sets its offsets
// (ShapeResult::CreateEmpty, platform/fonts/shaping/shape_result.h:141-143 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestCreateEmptyShapeResult(t *testing.T) {
	const content = "abc"
	for _, direction := range []geometry.Direction{geometry.DirectionLTR, geometry.DirectionRTL} {
		whole := shapeText(latinFont(), content, direction, 0, -1)
		empty := CreateEmptyShapeResult(whole)
		if empty.Direction() != direction || empty.StartIndex() != 0 || empty.NumCharacters() != 0 || empty.NumGlyphs() != 0 || empty.Width != 0 {
			t.Fatalf("direction %v: %+v, want a result of that direction with nothing in it", direction, empty)
		}
		whole.CopyRanges([]ShapeRange{{Start: 1, End: 3, Target: empty}})
		if empty.StartIndex() != 1 || empty.EndIndex() != 3 || empty.NumGlyphs() != 2 {
			t.Errorf("direction %v: after the copy of 1 to 3 the result is of %d to %d with %d glyphs, want 1 to 3 with 2",
				direction, empty.StartIndex(), empty.EndIndex(), empty.NumGlyphs())
		}
	}
}
