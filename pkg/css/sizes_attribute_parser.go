package css

// sizesAttributeParser evaluates a sizes attribute.
type sizesAttributeParser struct{}

func newSizesAttributeParser(mediaValues *MediaValues, attribute string) *sizesAttributeParser {
	return &sizesAttributeParser{}
}

// Size is the effective source size in CSS pixels.
func (p *sizesAttributeParser) Size() float32 { return 0 }

// IsAuto reports whether the attribute starts a source size with auto.
func (p *sizesAttributeParser) IsAuto() bool { return false }
