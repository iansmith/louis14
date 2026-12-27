package text

import (
	"github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

const (
	tagFvar = 0x66766172
	tagMVAR = 0x4d564152
)

// variationAxis is an axis of a variable font: Blink's VariationAxis
// (platform/fonts/opentype/variable_axes_names.h @
// feb46ee808abee961e9321277b70b55697d3f8ad) without its name.
type variationAxis struct {
	tag                              opentype.Tag
	minValue, maxValue, defaultValue float32
}

// clampToRange is value within what the axis covers.
func (a variationAxis) clampToRange(value float32) float32 {
	return min(max(value, a.minValue), a.maxValue)
}

// getVariationAxes returns the axes of a font's fvar table, nil when it has
// none that parses: VariableAxesNames::GetVariationAxes
// (platform/fonts/opentype/variable_axes_names.cc:19-65 @
// feb46ee808abee961e9321277b70b55697d3f8ad). HarfBuzz, which reads them there,
// widens a range that lacks its own default to it
// (AxisRecord::get_coordinates, src/hb-ot-var-fvar-table.hh:208-214 @
// 316e8022228475d7cf35c2b08f6acd5ebf93da57, the commit Chrome 159 builds with,
// DEPS:369 @ feb46ee808abee961e9321277b70b55697d3f8ad).
func getVariationAxes(ld *opentype.Loader) []variationAxis {
	fvar, _, err := tables.ParseFvar(copyOpenTypeTable(ld, tagFvar))
	if err != nil {
		return nil
	}
	var axes []variationAxis
	for _, axis := range fvar.Axis {
		axes = append(axes, variationAxis{
			tag:          axis.Tag,
			minValue:     min(axis.Minimum, axis.Default),
			maxValue:     max(axis.Maximum, axis.Default),
			defaultValue: axis.Default,
		})
	}
	return axes
}
