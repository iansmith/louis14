package text

// ShapeResultSpacing is not implemented yet.
type ShapeResultSpacing struct{}

func NewShapeResultSpacing(text string, allowWordSpacingAnywhere bool) *ShapeResultSpacing {
	return &ShapeResultSpacing{}
}

func (s *ShapeResultSpacing) SetSpacing(letterSpacing, wordSpacing float64) bool { return true }

func (s *ShapeResultSpacing) ComputeSpacing(index int, isCursiveScript bool) float64 { return -1 }
