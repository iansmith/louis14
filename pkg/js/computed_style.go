package js

import (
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

	"display": initialCSSValue("display", string(css.DisplayBlock)),

	"background-image":    imageCSSValue("background-image", "none"),
	"border-image-source": imageCSSValue("border-image-source", "none"),
	"cursor":              imageCSSValue("cursor", "auto"),
	"list-style-image":    imageCSSValue("list-style-image", "none"),
	"mask-image":          imageCSSValue("mask-image", "none"),
	"shape-outside":       imageCSSValue("shape-outside", "none"),
	"background":          backgroundCSSValue,
	"background-size":     backgroundSizeCSSValue,

	// The computed values of the properties layoutUsedValueProps gives the
	// used value of, for an element without a box and for a computed style
	// map.
	"width":          initialCSSValue("width", "auto"),
	"height":         initialCSSValue("height", "auto"),
	"margin-top":     initialCSSValue("margin-top", "0px"),
	"margin-right":   initialCSSValue("margin-right", "0px"),
	"margin-bottom":  initialCSSValue("margin-bottom", "0px"),
	"margin-left":    initialCSSValue("margin-left", "0px"),
	"padding-top":    initialCSSValue("padding-top", "0px"),
	"padding-right":  initialCSSValue("padding-right", "0px"),
	"padding-bottom": initialCSSValue("padding-bottom", "0px"),
	"padding-left":   initialCSSValue("padding-left", "0px"),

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

// initialCSSValue serializes a property whose initial value is initial, and a
// zero length with its unit.
func initialCSSValue(property, initial string) func(*css.Style) string {
	return func(s *css.Style) string {
		switch value, _ := s.Get(declaredName(s, property)); value {
		case "":
			return initial
		case "0":
			return "0px"
		default:
			return value
		}
	}
}

// imageCSSValue serializes a property that takes images, whose initial value
// is initial, with the URL of each url() in its list quoted (SerializeURI,
// core/css/css_markup.cc:214 @ feb46ee808abee961e9321277b70b55697d3f8ad,
// :212 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func imageCSSValue(property, initial string) func(*css.Style) string {
	return func(s *css.Style) string {
		value := cascadedValue(s, property)
		if value == "" {
			return initial
		}
		layers := css.SplitTopLevelCommas(value)
		for i, layer := range layers {
			if url, rest, ok := css.ConsumeURL(layer); ok {
				layers[i] = strings.TrimRight(serializeURI(url)+" "+rest, " ")
			}
		}
		return strings.Join(layers, ", ")
	}
}

// backgroundSizeCSSValue serializes background-size, one item per size
// whatever the number of images, and a width alone with its auto height.
// Mirrors ComputedStyleUtils::BackgroundSizeOrMaskSize over ValueForFillSize
// (core/css/properties/computed_style_utils.cc:291 and :266) and FillLayer::
// NextForComputedValue (core/style/fill_layer.cc:221), all @
// feb46ee808abee961e9321277b70b55697d3f8ad. a9f50e522efa9005e6ec765a9a785c74f5c2c86b,
// which css.Style.ComputedBackgroundSize ports, counts the images and drops
// the auto, so it gets one size at a time and no images.
func backgroundSizeCSSValue(s *css.Style) string {
	declared, ok := s.Get(declaredName(s, "background-size"))
	if !ok {
		return "auto"
	}
	layer := s.Clone()
	delete(layer.Properties, "background-image")
	sizes := css.SplitTopLevelCommas(declared)
	for i, size := range sizes {
		layer.Properties["background-size"] = size
		sizes[i] = layer.ComputedBackgroundSize()
		if fill := layer.GetBackgroundSize(); fill.HasWidth && !fill.HasHeight {
			sizes[i] += " auto"
		}
	}
	return strings.Join(sizes, ", ")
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
		imageCSSValue("background-image", "none")(s),
		initialCSSValue("background-repeat", "repeat")(s),
		initialCSSValue("background-attachment", "scroll")(s),
		initialCSSValue("background-position", "0% 0%")(s),
		"/",
		backgroundSizeCSSValue(s),
		initialCSSValue("background-origin", "padding-box")(s),
		initialCSSValue("background-clip", "border-box")(s),
	} {
		list := css.SplitTopLevelCommas(value)
		lists = append(lists, list)
		layerCount = max(layerCount, len(list))
	}
	layers := make([]string, layerCount)
	for i := range layers {
		var parts []string
		if i == layerCount-1 {
			parts = append(parts, initialCSSValue("background-color", "rgba(0, 0, 0, 0)")(s))
		}
		for _, list := range lists {
			parts = append(parts, list[i%len(list)])
		}
		layers[i] = strings.Join(parts, " ")
	}
	return strings.Join(layers, ", ")
}

// serializeURI mirrors blink::SerializeURI (imageCSSValue).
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
	if _, isLayoutDep := layoutUsedValueProps[prop]; isLayoutDep {
		if box := c.box(); box != nil {
			return usedValueFromBox(box, prop)
		}
	}
	if style := c.style(); style != nil {
		return computedCSSValue(style, prop)
	}
	return ""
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
	return cascadedValue(style, prop)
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

// formatPx formats a pixel length the way browsers do in getComputedStyle:
// integer values get no decimal, fractional values use the shortest
// round-trippable representation.
func formatPx(v float64) string {
	if v == float64(int64(v)) {
		return strconv.FormatInt(int64(v), 10) + "px"
	}
	return strconv.FormatFloat(v, 'f', -1, 64) + "px"
}
