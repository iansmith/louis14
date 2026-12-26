package css

import "testing"

// What each text-spacing-trim value trims
// (third_party/blink/renderer/platform/fonts/shaping/text_spacing_trim.h:25-40
// @ feb46ee808abee961e9321277b70b55697d3f8ad).
func TestTextSpacingTrim_ShouldTrim(t *testing.T) {
	for _, tc := range []struct {
		value                                               TextSpacingTrim
		adjacent, startOfParagraph, startOfWrappedLine, end bool
	}{
		{TextSpacingTrimNormal, true, false, false, true},
		{TextSpacingTrimSpaceAll, false, false, false, false},
		{TextSpacingTrimSpaceFirst, true, false, true, true},
		{TextSpacingTrimTrimStart, true, true, true, true},
	} {
		if got := tc.value.ShouldTrimAdjacent(); got != tc.adjacent {
			t.Errorf("%s: ShouldTrimAdjacent() = %v", tc.value, got)
		}
		if got := tc.value.ShouldTrimStartOfParagraph(); got != tc.startOfParagraph {
			t.Errorf("%s: ShouldTrimStartOfParagraph() = %v", tc.value, got)
		}
		if got := tc.value.ShouldTrimStartOfWrappedLine(); got != tc.startOfWrappedLine {
			t.Errorf("%s: ShouldTrimStartOfWrappedLine() = %v", tc.value, got)
		}
		if got := tc.value.ShouldTrimEnd(); got != tc.end {
			t.Errorf("%s: ShouldTrimEnd() = %v", tc.value, got)
		}
	}
}
