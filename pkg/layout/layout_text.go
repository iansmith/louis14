package layout

import (
	"louis14/pkg/html"
	"louis14/pkg/wtf"
)

// VariableLengthTransformResult is not implemented yet.
type VariableLengthTransformResult struct {
	OriginalLength int
	OffsetMap      wtf.TextOffsetMap
}

// RegisterVariableLengthTransformResult is not implemented yet.
func (v *LayoutView) RegisterVariableLengthTransformResult(text *html.Node, result VariableLengthTransformResult) {
}

// UnregisterVariableLengthTransformResult is not implemented yet.
func (v *LayoutView) UnregisterVariableLengthTransformResult(text *html.Node) {}

// GetVariableLengthTransformResult is not implemented yet.
func (v *LayoutView) GetVariableLengthTransformResult(text *html.Node) *VariableLengthTransformResult {
	return nil
}
