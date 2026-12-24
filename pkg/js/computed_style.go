package js

import (
	"strconv"

	"louis14/pkg/css"
	"louis14/pkg/html"
	"louis14/pkg/layout"

	"github.com/dop251/goja"
)

// computedStyleAccessor backs the object returned by window.getComputedStyle.
// It implements goja.DynamicObject so JS can read both camelCase and kebab-case
// property names, and also respond to methods like getPropertyValue.
//
// Values come from two sources:
//   - For layout-dependent properties (width, height, margin-*, padding-*),
//     the used value is read from the node's principal Box and formatted as
//     "Npx".
//   - For all other properties, the value is serialized from the computed
//     style (cssValueFromComputedStyle) where the property has a serializer,
//     and otherwise the string is read from the cascade style map
//     (css.Style.Properties), or "" if absent.
//
// The declaration is live: each read first brings style and layout up to
// date (updateStyleAndLayout) and then reads ctx's layout snapshot.
type computedStyleAccessor struct {
	vm   *goja.Runtime
	ctx  *domContext
	node *html.Node
}

// kebab-case CSS properties whose getComputedStyle value must be the used
// value in px from the fragment tree, not the cascade specified/computed
// string. This mirrors Blink's split between CSSOM "resolved value" categories
// (used vs computed) — see https://drafts.csswg.org/cssom/#resolved-values.
var layoutUsedValueProps = map[string]struct{}{
	"width":          {},
	"height":         {},
	"margin-top":     {},
	"margin-right":   {},
	"margin-bottom":  {},
	"margin-left":    {},
	"padding-top":    {},
	"padding-right":  {},
	"padding-bottom": {},
	"padding-left":   {},
}

func (c *computedStyleAccessor) Get(key string) goja.Value {
	switch key {
	case "getPropertyValue":
		return c.vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) == 0 {
				return c.vm.ToValue("")
			}
			return c.vm.ToValue(c.resolve(call.Arguments[0].String()))
		})
	case "setProperty":
		// Real browsers throw NoModificationAllowedError here; returning
		// undefined is tolerant enough for WPT "readback then write" idioms.
		return c.vm.ToValue(func(call goja.FunctionCall) goja.Value {
			return goja.Undefined()
		})
	case "getPropertyPriority":
		return c.vm.ToValue(func(call goja.FunctionCall) goja.Value {
			return c.vm.ToValue("")
		})
	case "length":
		c.updateStyleAndLayout()
		if style := c.style(); style != nil {
			return c.vm.ToValue(len(style.Properties))
		}
		return c.vm.ToValue(0)
	case "cssText":
		return c.vm.ToValue("")
	}

	return c.vm.ToValue(c.resolve(camelToKebab(key)))
}

func (c *computedStyleAccessor) Set(key string, val goja.Value) bool {
	// getComputedStyle's CSSStyleDeclaration is read-only in real browsers;
	// silently drop writes rather than throwing so passthru tests work.
	return true
}

func (c *computedStyleAccessor) Has(key string) bool {
	return true
}

func (c *computedStyleAccessor) Delete(key string) bool {
	return true
}

func (c *computedStyleAccessor) Keys() []string {
	c.updateStyleAndLayout()
	style := c.style()
	if style == nil {
		return nil
	}
	keys := make([]string, 0, len(style.Properties))
	for k := range style.Properties {
		keys = append(keys, k)
	}
	return keys
}

// updateStyleAndLayout brings style and layout up to date before a read.
// Mirrors CSSComputedStyleDeclaration::UpdateStyleAndLayoutTreeIfNeeded and
// UpdateStyleAndLayoutIfNeeded, which GetPropertyCSSValue calls first
// (core/css/css_computed_style_declaration.cc:260-358 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Blink lays out only for a
// layout-dependent property; louis14's only style update is a full layout
// pass (domContext.updateStyleAndLayoutTree).
func (c *computedStyleAccessor) updateStyleAndLayout() {
	if c.node != nil {
		c.ctx.updateStyleAndLayoutTree()
	}
}

func (c *computedStyleAccessor) style() *css.Style {
	if c.node == nil {
		return nil
	}
	return c.ctx.layoutStyles[c.node]
}

func (c *computedStyleAccessor) box() *layout.Box {
	if c.node == nil {
		return nil
	}
	return c.ctx.layoutBoxes[c.node]
}

// cssValueFromComputedStyle serializes a longhand from the computed style,
// so an unset property reads as its initial value. Mirrors the per-longhand
// CSSValueFromComputedStyleInternal Blink generates for each
// css_properties.json5 entry that lists it (e.g. transform-box,
// css_properties.json5:6597 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
// Longhands without an entry read the cascade Properties map (LOU-669).
var cssValueFromComputedStyle = map[string]func(*css.Style) string{
	"font-family": func(s *css.Style) string {
		family, ok := s.Get("font-family")
		if !ok || family == css.InitialFontFamily {
			return strconv.Quote(css.StandardFontFamily)
		}
		return family
	},
	// LetterSpacing:: and WordSpacing::CSSValueFromComputedStyleInternal
	// (core/css/properties/longhands/longhands_custom.cc:6524-6537 and
	// :12900-12910 @ feb46ee808abee961e9321277b70b55697d3f8ad).
	"letter-spacing": spacingCSSValue("letter-spacing", "normal"),
	"word-spacing":   spacingCSSValue("word-spacing", "0px"),
	"transform-box":  func(s *css.Style) string { return s.GetTransformBox().String() },
	"text-anchor":    func(s *css.Style) string { return s.GetTextAnchor().String() },
	"vector-effect":  func(s *css.Style) string { return s.VectorEffect().String() },

	"background-size": (*css.Style).ComputedBackgroundSize,
	// BorderTopWidth::CSSValueFromComputedStyleInternal and its three
	// siblings: the computed style's width, not the box's, which in a
	// collapsed-border table is a share of the edge
	// (core/css/properties/longhands/longhands_custom.cc:2050-2059 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	"border-top-width":    borderWidthCSSValue(func(w css.BoxEdge) float64 { return w.Top }),
	"border-right-width":  borderWidthCSSValue(func(w css.BoxEdge) float64 { return w.Right }),
	"border-bottom-width": borderWidthCSSValue(func(w css.BoxEdge) float64 { return w.Bottom }),
	"border-left-width":   borderWidthCSSValue(func(w css.BoxEdge) float64 { return w.Left }),
}

// borderWidthCSSValue serializes the side of a computed style's border widths
// that side picks.
func borderWidthCSSValue(side func(css.BoxEdge) float64) func(*css.Style) string {
	return func(s *css.Style) string { return formatPx(side(s.GetBorderWidth())) }
}

// spacingCSSValue serializes letter-spacing or word-spacing, whose fixed zero
// (unset, normal or a zero length) reads as zero.
func spacingCSSValue(property, zero string) func(*css.Style) string {
	return func(s *css.Style) string {
		switch value, _ := s.Get(property); value {
		case "", "normal", "0", "0px":
			return zero
		default:
			return value
		}
	}
}

// resolve returns the CSSOM resolved value for a kebab-case property name.
// Layout-dependent properties come from the Box fragment (used values);
// longhands in cssValueFromComputedStyle serialize the computed style;
// everything else comes from the cascade Properties map.
func (c *computedStyleAccessor) resolve(prop string) string {
	c.updateStyleAndLayout()
	prop = css.ResolveCSSPropertyID(prop) // CSSComputedStyleDeclaration::getPropertyValue's CssPropertyID
	if _, isLayoutDep := layoutUsedValueProps[prop]; isLayoutDep {
		if box := c.box(); box != nil {
			return usedValueFromBox(box, prop)
		}
	}
	if style := c.style(); style != nil {
		if serialize, ok := cssValueFromComputedStyle[prop]; ok {
			return serialize(style)
		}
		if v, ok := style.Properties[prop]; ok {
			return v
		}
	}
	return ""
}

// usedValueFromBox returns the used value for a layout-dependent CSS property,
// formatted as "Npx" per CSSOM resolved-value serialization rules.
func usedValueFromBox(box *layout.Box, prop string) string {
	var v float64
	switch prop {
	case "width":
		v = box.Width
	case "height":
		v = box.Height
	case "margin-top":
		v = box.Margin.Top
	case "margin-right":
		v = box.Margin.Right
	case "margin-bottom":
		v = box.Margin.Bottom
	case "margin-left":
		v = box.Margin.Left
	case "padding-top":
		v = box.Padding.Top
	case "padding-right":
		v = box.Padding.Right
	case "padding-bottom":
		v = box.Padding.Bottom
	case "padding-left":
		v = box.Padding.Left
	}
	return formatPx(v)
}

// formatPx formats a pixel length the way browsers do in getComputedStyle:
// integer values get no decimal, fractional values use the shortest
// round-trippable representation.
func formatPx(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10) + "px"
	}
	return strconv.FormatFloat(v, 'f', -1, 64) + "px"
}
