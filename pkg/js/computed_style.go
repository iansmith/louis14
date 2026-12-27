package js

import (
	"cmp"
	"fmt"
	"strconv"
	"strings"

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
//   - For all other properties, it is the computed value (computedCSSValue).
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
	"overlay":        (*css.Style).OverlayCSSValue,

	"display": initialCSSValue("display", string(css.DisplayBlock)),

	"background-image":    imageCSSValue("background-image", "none"),
	"border-image-source": imageCSSValue("border-image-source", "none"),
	"cursor":              imageCSSValue("cursor", "auto"),
	"list-style-image":    imageCSSValue("list-style-image", "none"),
	"mask-image":          imageCSSValue("mask-image", "none"),
	"shape-outside":       imageCSSValue("shape-outside", "none"),
	"background-position": layersCSSValue("background-position", "0% 0%", positionCSSText),
	"background-repeat":   layersCSSValue("background-repeat", "repeat", repeatCSSText),
	"background-size":     layersCSSValue("background-size", "auto", sizeCSSText),

	"background-attachment": initialCSSValue("background-attachment", "scroll"),
	"background-origin":     initialCSSValue("background-origin", "padding-box"),
	"background-clip":       initialCSSValue("background-clip", "border-box"),

	// The computed values of the properties layoutUsedValueProps gives the
	// used value of, for an element without a box and for a computed style
	// map.
	"width":          lengthPercentageCSSValue("width", "auto", css.ValueRangeNonNegative),
	"height":         lengthPercentageCSSValue("height", "auto", css.ValueRangeNonNegative),
	"margin-top":     lengthPercentageCSSValue("margin-top", "0px", css.ValueRangeAll),
	"margin-right":   lengthPercentageCSSValue("margin-right", "0px", css.ValueRangeAll),
	"margin-bottom":  lengthPercentageCSSValue("margin-bottom", "0px", css.ValueRangeAll),
	"margin-left":    lengthPercentageCSSValue("margin-left", "0px", css.ValueRangeAll),
	"padding-top":    lengthPercentageCSSValue("padding-top", "0px", css.ValueRangeNonNegative),
	"padding-right":  lengthPercentageCSSValue("padding-right", "0px", css.ValueRangeNonNegative),
	"padding-bottom": lengthPercentageCSSValue("padding-bottom", "0px", css.ValueRangeNonNegative),
	"padding-left":   lengthPercentageCSSValue("padding-left", "0px", css.ValueRangeNonNegative),

	// BorderTopWidth::CSSValueFromComputedStyleInternal and its three
	// siblings: the computed style's width, not the box's, which in a
	// collapsed-border table is a share of the edge
	// (core/css/properties/longhands/longhands_custom.cc:2050-2059 @
	// feb46ee808abee961e9321277b70b55697d3f8ad).
	"border-top-width":    borderWidthCSSValue(func(w css.BoxEdge) float64 { return w.Top }),
	"border-right-width":  borderWidthCSSValue(func(w css.BoxEdge) float64 { return w.Right }),
	"border-bottom-width": borderWidthCSSValue(func(w css.BoxEdge) float64 { return w.Bottom }),
	"border-left-width":   borderWidthCSSValue(func(w css.BoxEdge) float64 { return w.Left }),

	// The properties of a <color> without typed values. The others are
	// colorProperties'.
	"column-rule-color":           colorCSSValue("column-rule-color"),
	"row-rule-color":              colorCSSValue("row-rule-color"),
	"-webkit-tap-highlight-color": colorCSSValue("-webkit-tap-highlight-color"),
	"-webkit-text-fill-color":     colorCSSValue("-webkit-text-fill-color"),
	"-webkit-text-security":       (*css.Style).GetTextSecurity,
	"-webkit-text-stroke-color":   colorCSSValue("-webkit-text-stroke-color"),

	"fill":   paintCSSValue("fill"),
	"stroke": paintCSSValue("stroke"),

	"grid-template-columns": trackListCSSValue("grid-template-columns"),
	"grid-template-rows":    trackListCSSValue("grid-template-rows"),
	"transition-property":   layersCSSValue("transition-property", "", transitionPropertyCSSText),
}

func init() {
	// Not in the literal: it reads the map.
	cssValueFromComputedStyle["background"] = backgroundCSSValue
	for property := range colorProperties {
		cssValueFromComputedStyle[property] = colorCSSValue(property)
	}
}

// borderWidthCSSValue serializes the side of a computed style's border widths
// that side picks.
func borderWidthCSSValue(side func(css.BoxEdge) float64) func(*css.Style) string {
	return func(s *css.Style) string { return formatPx(side(s.GetBorderWidth())) }
}

// spacingCSSValue serializes letter-spacing or word-spacing, whose fixed zero
// (unset, normal or a zero length) reads as zero.
func spacingCSSValue(property, zero string) func(*css.Style) string {
	length := lengthPercentageCSSValue(property, "normal", css.ValueRangeAll)
	return func(s *css.Style) string {
		if text := length(s); text != "normal" && text != "0px" {
			return text
		}
		return zero
	}
}

// initialCSSValue serializes a property whose initial value is initial.
func initialCSSValue(property, initial string) func(*css.Style) string {
	return func(s *css.Style) string {
		value, _ := s.Get(declaredName(s, property))
		if value == "" {
			return initial
		}
		return keywordCSSText(property, value)
	}
}

// imageCSSValue serializes a property that takes images, whose initial value
// is initial.
func imageCSSValue(property, initial string) func(*css.Style) string {
	return layersCSSValue(property, initial, func(_ *css.Style, image string) string { return imageCSSText(property, image) })
}

// backgroundCSSValue serializes the background shorthand with every
// longhand, as many layers as the longest list has and the color in the last.
// Mirrors ComputedStyleUtils::ValuesForBackgroundShorthand
// (core/css/properties/computed_style_utils.cc:359 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :343 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func backgroundCSSValue(s *css.Style) string {
	var lists [][]string
	layerCount := 0
	for _, value := range []string{
		computedCSSValue(s, "background-image"),
		computedCSSValue(s, "background-repeat"),
		computedCSSValue(s, "background-attachment"),
		computedCSSValue(s, "background-position"),
		"/",
		computedCSSValue(s, "background-size"),
		computedCSSValue(s, "background-origin"),
		computedCSSValue(s, "background-clip"),
	} {
		list := css.SplitTopLevelCommas(value)
		lists = append(lists, list)
		layerCount = max(layerCount, len(list))
	}
	layers := make([]string, layerCount)
	for i := range layers {
		var parts []string
		if i == layerCount-1 {
			parts = append(parts, cmp.Or(computedCSSValue(s, "background-color"), "rgba(0, 0, 0, 0)"))
		}
		for _, list := range lists {
			parts = append(parts, list[i%len(list)])
		}
		layers[i] = strings.Join(parts, " ")
	}
	return strings.Join(layers, ", ")
}

// serializeURI mirrors blink::SerializeURI (imageCSSText).
func serializeURI(url string) string { return "url(" + serializeCSSString(url) + ")" }

// serializeCSSString mirrors blink::SerializeString (core/css/
// css_markup.cc:188 @ feb46ee808abee961e9321277b70b55697d3f8ad, :186 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). package css has the same port,
// not exported (serializeString in url_token.go).
func serializeCSSString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r <= 0x1f || r == 0x7f:
			fmt.Fprintf(&b, "\\%x ", r)
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			fallthrough
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

// resolve returns the CSSOM resolved value for a kebab-case property name.
// Layout-dependent properties come from the Box fragment (used values);
// everything else is the computed value.
func (c *computedStyleAccessor) resolve(prop string) string {
	c.updateStyleAndLayout()
	prop = resolveCSSPropertyID(prop) // CSSComputedStyleDeclaration::getPropertyValue's CssPropertyID
	style := c.style()
	if _, isLayoutDep := layoutUsedValueProps[prop]; isLayoutDep {
		if box := c.box(); box != nil && !hasFixedMarginOrPadding(style, prop) {
			return usedValueFromBox(box, prop)
		}
	}
	if style != nil {
		return computedCSSValue(style, prop)
	}
	return ""
}

// hasFixedMarginOrPadding reports whether prop is a margin or a padding that
// style declares as a length, whose resolved value is the computed one: the
// box has it in LayoutUnits (MarginTop:: and PaddingTop::
// CSSValueFromComputedStyleInternal and their siblings, core/css/properties/
// longhands/longhands_custom.cc:7134 and :8298 @
// feb46ee808abee961e9321277b70b55697d3f8ad, :6889 and :8110 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasFixedMarginOrPadding(style *css.Style, prop string) bool {
	if style == nil || prop == "width" || prop == "height" {
		return false
	}
	value := cascadedValue(style, prop)
	_, isLength := style.GetLengthForVal(value)
	return isLength && !strings.Contains(value, "%")
}

// computedCSSValue returns the computed value of prop, a kebab-case property
// name that is not an alias, in style: serialized from the computed style
// where the property has a serializer (cssValueFromComputedStyle), and
// otherwise the cascade Properties map's, "" when it has none.
func computedCSSValue(style *css.Style, prop string) string {
	if serialize, ok := cssValueFromComputedStyle[prop]; ok {
		return serialize(style)
	}
	if strings.HasPrefix(prop, "--") {
		return strings.TrimSpace(style.Properties[prop])
	}
	return keywordCSSText(prop, cascadedValue(style, prop))
}

// cascadedValue returns the text the cascade Properties map has for prop, a
// name that is not an alias, "" when it has none.
func cascadedValue(style *css.Style, prop string) string {
	return style.Properties[declaredName(style, prop)]
}

// declaredName returns the name the cascade Properties map has prop, a name
// that is not an alias, under: an alias that was declared when it does not
// have prop itself (aliasTargets).
func declaredName(style *css.Style, prop string) string {
	if _, ok := style.Properties[prop]; !ok {
		for _, alias := range aliasesOf[prop] {
			if _, ok := style.Properties[alias]; ok {
				return alias
			}
		}
	}
	return prop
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
