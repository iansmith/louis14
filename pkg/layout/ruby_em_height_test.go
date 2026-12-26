package layout

import (
	"testing"

	"louis14/pkg/css"
	"louis14/pkg/text"
)

// TestBaseEmHeightFromSubLine_EmHeight pins the base ascent ruby
// annotations sit on: Blink's ComputeEmHeight, the run fonts' normalized
// typo ascent rounded up and capped at the primary font's ascent
// (core/layout/inline/ruby_utils.cc:82-107 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). For an integer ascent that is
// the over edge an emphasis mark sits on (ascent less
// text.EmHeightOverAdjustment), so emphasis and ruby references agree. Liberation Serif 16px with LOU-920's
// hhea metrics (mazarin #125): ascent 14, normalized typo ascent 12.203125
// -> min(13, 14) = 13. Ahem 16px: min(ceil(12.796875), 13) = 13.
func TestBaseEmHeightFromSubLine_EmHeight(t *testing.T) {
	fc := text.DefaultFontConfig()
	for _, tc := range []struct {
		family string
		want   float64
	}{
		{"serif", 13},
		{"Ahem", 13},
	} {
		s := css.NewStyle()
		s.Set("font-family", tc.family)
		s.Set("font-size", "16px")
		s.UpdateFont(text.NewCSSFontSelector(fc))
		line := &LineInfo{Results: []InlineItemResult{{Item: &InlineItem{Type: InlineItemText, Style: s}}}}
		if got := baseEmHeightFromSubLine(line, rubyLineBoxMetrics{}, NewWritingDirectionMode(s), fc, false).Ascent; got != tc.want {
			t.Errorf("%s 16px: base em-height ascent = %v, want %v", tc.family, got, tc.want)
		}
	}
}

// TestBaseEmHeightFromSubLine_CentralEmHeight: on the central baseline
// ComputeEmHeight works from Height() / 2, which can be a half pixel, with no
// floor (ruby_utils.cc:90-107 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), and
// :106 moves the em height to the integer text top, so the annotation sits
// ceil(H / 2) - max(0, H / 2 - ceil(normalized ascent)) above the baseline.
// Liberation Serif 16px with LOU-920's hhea metrics (mazarin #125): H =
// 14 + 3 = 17, normalized central ascent 16 - 8 = 8, so 9 - 0.5 = 8.5;
// Ahem 16px: H = 16, 8 - 0 = 8.
func TestBaseEmHeightFromSubLine_CentralEmHeight(t *testing.T) {
	fc := text.DefaultFontConfig()
	for _, tc := range []struct {
		family string
		want   float64
	}{
		{"serif", 8.5},
		{"Ahem", 8},
	} {
		s := css.NewStyle()
		s.Set("font-family", tc.family)
		s.Set("font-size", "16px")
		s.Set("writing-mode", "vertical-rl")
		s.UpdateFont(text.NewCSSFontSelector(fc))
		line := &LineInfo{Results: []InlineItemResult{{Item: &InlineItem{Type: InlineItemText, Style: s}}}}
		if got := baseEmHeightFromSubLine(line, rubyLineBoxMetrics{}, NewWritingDirectionMode(s), fc, true).Ascent; got != tc.want {
			t.Errorf("%s 16px central: base em-height ascent = %v, want %v", tc.family, got, tc.want)
		}
	}
}

// The em-height of a text counts every font it is set in: Han text in a
// serif style is set in Noto Sans CJK SC, whose normalized typo ascent at
// 16px, 14.08, is more than Liberation Serif's ascent of 14, so nothing is
// between the text's over edge and its emphasis marks or annotation
// (AdjustTextOverUnderOffsetsForEmHeight and ComputeEmHeight, ruby_utils.cc:
// 36-107 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func TestEmHeightOfFallbackFonts(t *testing.T) {
	fc := text.DefaultFontConfig()
	s := css.NewStyle()
	s.Set("font-family", "serif")
	s.Set("font-size", "16px")
	s.Set("text-emphasis-style", "filled")
	s.UpdateFont(text.NewCSSFontSelector(fc))
	wdm := NewWritingDirectionMode(s)
	for _, tc := range []struct {
		content                string
		adjustment, baseAscent float64
	}{{"ab", -1, 13}, {"漢字", 0, 14}, {"a漢", 0, 14}} {
		result := InlineItemResult{Item: &InlineItem{Type: InlineItemText, Style: s}, TextEnd: len(tc.content),
			shapeResult: textShapeResult(tc.content, s, 0, fc).View()}
		if got := textEmphasisAnnotationMetrics(&result, wdm, fc, nil).Ascent; got != tc.adjustment {
			t.Errorf("%s: annotation ascent = %v, want %v", tc.content, got, tc.adjustment)
		}
		line := &LineInfo{Results: []InlineItemResult{result}}
		if got := baseEmHeightFromSubLine(line, rubyLineBoxMetrics{}, wdm, fc, false).Ascent; got != tc.baseAscent {
			t.Errorf("%s: base em-height ascent = %v, want %v", tc.content, got, tc.baseAscent)
		}
	}
}
