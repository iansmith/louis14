package svg

import (
	"slices"
	"strings"
	"unicode/utf8"

	"louis14/pkg/html"
)

// acceptLanguages are the languages the user accepts: Chrome's default,
// IDS_ACCEPT_LANGUAGES (components/components_locale_settings.grd:387-389 @
// feb46ee808abee961e9321277b70b55697d3f8ad). louis14 has no setting for them.
var acceptLanguages = []string{"en-US", "en"}

// svgGraphicsElementTags are, with the shapes (svgShapeTags), the elements
// whose own conditional processing attributes decide on them
// (SVGGraphicsElement::IsValid, core/svg/svg_graphics_element.h:49 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). Those of <mask> and <pattern>
// do not (core/svg/svg_mask_element.h:53-55, svg_pattern_element.h:76-78 @
// feb46ee808abee961e9321277b70b55697d3f8ad; they still did at a9f50e52).
var svgGraphicsElementTags = map[string]bool{
	"a": true, "defs": true, "foreignobject": true, "g": true, "image": true, "svg": true, "switch": true,
	"symbol": true, "text": true, "textpath": true, "tspan": true, "use": true,
}

// svgAnimationElementTags are the elements whose ancestors decide on them too
// (SVGAnimationElement::IsValid, core/svg/svg_animation_element.cc:591-605 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var svgAnimationElementTags = map[string]bool{
	"animate": true, "animatemotion": true, "animatetransform": true, "set": true,
}

// isValid reports whether elt passes conditional processing: without that it
// has no layout object. Mirrors SVGElement::IsValid (core/svg/svg_element.h:119
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b) and its overrides.
func isValid(elt ElementAdapter) bool {
	if !passesSVGTests(elt) {
		return false
	}
	if svgAnimationElementTags[elt.TagName()] {
		// Each ancestor's own attributes only: the loop gets to those above it.
		for ancestor := svgAncestor(elt); ancestor != nil; ancestor = svgAncestor(ancestor) {
			if !passesSVGTests(ancestor) {
				return false
			}
		}
	}
	return true
}

// svgAncestor returns the nearest ancestor of elt that is an SVG element,
// nil if there is none in its tree scope or elt's adapter does not know: only
// that of a DOM element does.
func svgAncestor(elt ElementAdapter) ElementAdapter {
	if elt, ok := elt.(interface{ SVGAncestor() ElementAdapter }); ok {
		return elt.SVGAncestor()
	}
	return nil
}

// passesSVGTests evaluates elt's own conditional processing attributes,
// systemLanguage and requiredExtensions; an element they do not count on
// passes. Mirrors SVGTests::IsValid (core/svg/
// svg_tests.cc:107-143) with SVGStringListBase's parsing (core/svg/
// svg_string_list.cc:54-70 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func passesSVGTests(elt ElementAdapter) bool {
	if tag := elt.TagName(); !svgGraphicsElementTags[tag] && !svgAnimationElementTags[tag] && !svgShapeTags[tag] {
		return true
	}
	if languages, ok := camelCaseAttribute(elt, "systemLanguage"); ok &&
		!slices.ContainsFunc(strings.Split(languages, ","), isAcceptedLanguage) {
		return false
	}
	if value, ok := camelCaseAttribute(elt, "requiredExtensions"); ok {
		extensions := strings.FieldsFunc(value, isSVGSpaceRune)
		return len(extensions) > 0 && !slices.ContainsFunc(extensions, func(extension string) bool {
			return extension != html.XHTMLNamespaceURI && extension != html.MathMLNamespaceURI
		})
	}
	return true
}

// isSVGSpaceRune is isSVGSpace for the functions of package strings, whose
// own idea of white space takes in more, such as the no-break space.
func isSVGSpaceRune(r rune) bool {
	return r < utf8.RuneSelf && isSVGSpace(byte(r))
}

// isAcceptedLanguage reports whether an accepted language is langTag or a
// prefix of it that ends before a "-" (MatchLanguageList and IsLangTagPrefix,
// core/svg/svg_tests.cc:89-105 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func isAcceptedLanguage(langTag string) bool {
	langTag = strings.ToLower(strings.TrimFunc(langTag, isSVGSpaceRune)) + "-"
	return slices.ContainsFunc(acceptLanguages, func(language string) bool {
		return strings.HasPrefix(langTag, strings.ToLower(language)+"-")
	})
}

// ChildFilter decides which SVG children of one element may have a layout
// object: those that pass their conditional processing attributes
// (SVGElement::LayoutObjectIsNeeded, core/svg/svg_element.cc:873-875), and
// of these only the first in a <switch> and no <a> in an <a>
// (LayoutSVGTransformableContainer::IsChildAllowed, core/layout/svg/
// layout_svg_transformable_container.cc:39-75 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type ChildFilter struct {
	// InSwitch reports whether the layout object the children go in is that of
	// a <switch>, or of an <a> in one, which allows what its parent allows.
	InSwitch bool
	// InAnchor reports whether that layout object is that of an <a>.
	InAnchor bool
	// StyleResolver tells which children are display:contents.
	StyleResolver StyleResolver

	hasValidPredecessor bool
}

// Allows reports whether child, the next SVG child of the element, passes. It
// must be called for every SVG child in order, one that is not rendered too: a
// valid one takes the place in the <switch> all the same
// (HasValidPredecessor). A display:contents child always passes: it has no
// layout object, and its children get a filter of their own, with the same
// InSwitch and InAnchor.
func (f *ChildFilter) Allows(child ElementAdapter) bool {
	valid := isValid(child)
	allowed := valid && !(f.InSwitch && f.hasValidPredecessor) && !(f.InAnchor && child.TagName() == "a")
	f.hasValidPredecessor = f.hasValidPredecessor || valid
	return allowed || DisplayContents(child, f.StyleResolver)
}

// layoutChildren returns the SVG children the layout object of elt takes, as
// far as conditional processing decides, with the children of a
// display:contents child in its place, and whether they are in a <switch>
// (ChildFilter.InSwitch); inSwitch is the same of elt, and matters for an <a>
// only.
func layoutChildren(elt ElementAdapter, inSwitch bool, styleResolver StyleResolver) ([]ElementAdapter, bool) {
	tag := elt.TagName()
	filter := ChildFilter{InSwitch: tag == "switch" || inSwitch && tag == "a", InAnchor: tag == "a", StyleResolver: styleResolver}
	return filter.appendChildren(nil, elt), filter.InSwitch
}

// appendChildren appends to children the SVG children of elt that a fresh copy
// of f allows, those of a display:contents child in its place.
func (f ChildFilter) appendChildren(children []ElementAdapter, elt ElementAdapter) []ElementAdapter {
	filter, all := f, elt.SVGChildren()
	children = slices.Grow(children, len(all))
	for _, child := range all {
		if !filter.Allows(child) {
			continue
		}
		if DisplayContents(child, f.StyleResolver) {
			children = f.appendChildren(children, child)
		} else {
			children = append(children, child)
		}
	}
	return children
}
