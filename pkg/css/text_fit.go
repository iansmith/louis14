package css

// TextFitType, TextFitTarget and TextFit mirror Blink's text-fit value
// (core/style/text_fit.h @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type TextFitType string

const (
	TextFitNone   TextFitType = "none"
	TextFitGrow   TextFitType = "grow"
	TextFitShrink TextFitType = "shrink"
)

// TextFitTarget says which lines text-fit scales together.
type TextFitTarget string

const (
	TextFitConsistent TextFitTarget = "consistent"
	TextFitPerLine    TextFitTarget = "per-line"
	TextFitPerLineAll TextFitTarget = "per-line-all"
)

// TextFit is the computed text-fit value.
type TextFit struct {
	fitType  TextFitType
	target   TextFitTarget
	limit    float64
	hasLimit bool
}

func (f TextFit) Type() TextFitType     { return f.fitType }
func (f TextFit) Target() TextFitTarget { return f.target }

// ScaleFactorLimit returns the percentage limit as a factor (1 = 100%), and
// false when there is none.
func (f TextFit) ScaleFactorLimit() (float64, bool) { return f.limit, f.hasLimit }

// GetTextFit returns the text-fit value (ComputedStyle::GetTextFit).
func (s *Style) GetTextFit() TextFit {
	return TextFit{fitType: TextFitNone, target: TextFitConsistent}
}
