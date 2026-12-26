package svg

import (
	"slices"
	"strings"

	"louis14/pkg/html"
)

// acceptLanguages are the languages the user accepts: Chrome's default,
// IDS_ACCEPT_LANGUAGES (components/components_locale_settings.grd:387-389 @
// feb46ee808abee961e9321277b70b55697d3f8ad). louis14 has no setting for them.
var acceptLanguages = []string{"en-US", "en"}

// svgTestsTags are the elements, with the shapes (svgShapeTags), whose
// conditional processing attributes count: the graphics elements
// (SVGGraphicsElement::IsValid, core/svg/svg_graphics_element.h:49) and the
// animation elements (SVGAnimationElement::IsValid, core/svg/
// svg_animation_element.cc:591-605 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Those of <mask> and <pattern>
// do not (core/svg/svg_mask_element.h:53-55, svg_pattern_element.h:76-78 @
// feb46ee808abee961e9321277b70b55697d3f8ad; they still did at a9f50e52).
var svgTestsTags = map[string]bool{
	"a": true, "defs": true, "foreignobject": true, "g": true, "image": true, "svg": true, "switch": true,
	"symbol": true, "text": true, "textpath": true, "tspan": true, "use": true,
	"animate": true, "animatemotion": true, "animatetransform": true, "set": true,
}

// isValid reports whether elt passes its conditional processing attributes,
// systemLanguage and requiredExtensions: without that it has no layout object.
// Mirrors SVGElement::IsValid (core/svg/svg_element.h:119) and
// SVGTests::IsValid (core/svg/svg_tests.cc:107-143 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isValid(elt ElementAdapter) bool {
	if tag := elt.TagName(); !svgTestsTags[tag] && !svgShapeTags[tag] {
		return true
	}
	if languages, ok := elt.Attribute("systemlanguage"); ok &&
		!slices.ContainsFunc(strings.Split(languages, ","), isAcceptedLanguage) {
		return false
	}
	if value, ok := elt.Attribute("requiredextensions"); ok {
		extensions := strings.Fields(value)
		return len(extensions) > 0 && !slices.ContainsFunc(extensions, func(extension string) bool {
			return extension != html.XHTMLNamespaceURI && extension != html.MathMLNamespaceURI
		})
	}
	return true
}

// isAcceptedLanguage reports whether an accepted language is langTag or a
// prefix of it that ends before a "-" (MatchLanguageList and IsLangTagPrefix,
// core/svg/svg_tests.cc:89-105 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isAcceptedLanguage(langTag string) bool {
	langTag = strings.ToLower(strings.TrimSpace(langTag)) + "-"
	return slices.ContainsFunc(acceptLanguages, func(language string) bool {
		return strings.HasPrefix(langTag, strings.ToLower(language)+"-")
	})
}

// ChildFilter decides which SVG children of one element may have a layout
// object: those that pass their conditional processing attributes
// (SVGElement::LayoutObjectIsNeeded, core/svg/svg_element.cc:873-875), and
// of these only the first in a <switch> (LayoutSVGTransformableContainer::
// IsChildAllowed, core/layout/svg/layout_svg_transformable_container.cc:39-75
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ChildFilter struct {
	// InSwitch reports whether the layout object the children go in is that of
	// a <switch>, or of an <a> in one, which allows what its parent allows.
	InSwitch bool
	// StyleResolver tells which children are display:contents.
	StyleResolver StyleResolver

	hasValidPredecessor bool
}

// Allows reports whether child, the next SVG child of the element, passes. It
// must be called for every SVG child in order, one that is not rendered too: a
// valid one takes the place in the <switch> all the same
// (HasValidPredecessor). A display:contents child always passes: it has no
// layout object, and its children get a filter of their own, with the same
// InSwitch.
func (f *ChildFilter) Allows(child ElementAdapter) bool {
	valid := isValid(child)
	allowed := valid && !(f.InSwitch && f.hasValidPredecessor)
	f.hasValidPredecessor = f.hasValidPredecessor || valid
	return allowed || DisplayContents(child, f.StyleResolver)
}

// layoutChildren returns the SVG children the layout object of elt takes, as
// far as conditional processing decides, with the children of a
// display:contents child in its place, and whether they are in a <switch>
// (ChildFilter.InSwitch); inSwitch is the same of elt, and matters for an <a>
// and a display:contents element only.
func layoutChildren(elt ElementAdapter, inSwitch bool, styleResolver StyleResolver) ([]ElementAdapter, bool) {
	inSwitch = elt.TagName() == "switch" || inSwitch && (elt.TagName() == "a" || DisplayContents(elt, styleResolver))
	filter := ChildFilter{InSwitch: inSwitch, StyleResolver: styleResolver}
	all := elt.SVGChildren()
	children := make([]ElementAdapter, 0, len(all))
	for _, child := range all {
		if !filter.Allows(child) {
			continue
		}
		if DisplayContents(child, styleResolver) {
			hoisted, _ := layoutChildren(child, inSwitch, styleResolver)
			children = append(children, hoisted...)
			continue
		}
		children = append(children, child)
	}
	return children, inSwitch
}
