package css

import "louis14/pkg/html"

// Every Blink reference in this file is under
// third_party/blink/renderer/core/css/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// scopedStyleResolver holds what the active style sheets of one tree scope
// give the elements it applies to. Mirrors ScopedStyleResolver
// (resolver/scoped_style_resolver.h:58-187). Blink keeps one per scope and
// updates it as sheets come and go; louis14 builds one for each element
// styled, over the scope's cached parses.
type scopedStyleResolver struct {
	// scope is nil for the sheets of the document when the caller styles an
	// element that is in none.
	scope             *html.TreeScope
	activeStyleSheets []*Stylesheet // active_style_sheets_
}

// scopedResolverFor returns the resolver of the tree scope whose rules
// apply to element: the scope it is in, or for the copies a <use> makes, the
// one their originals are in. Mirrors ScopedResolverFor
// (resolver/style_resolver.cc:659-672).
//
// documentSheets is the document scope's active sheets, which the callers
// hold; those of a shadow tree are looked up from the scope.
func scopedResolverFor(element *html.Node, documentSheets []*Stylesheet, viewportWidth, viewportHeight float64) *scopedStyleResolver {
	return treeScopeResolver(element.OriginatingTreeScope(), documentSheets, viewportWidth, viewportHeight)
}

// treeScopeResolver returns the resolver of scope; see scopedResolverFor for
// documentSheets.
func treeScopeResolver(scope *html.TreeScope, documentSheets []*Stylesheet, viewportWidth, viewportHeight float64) *scopedStyleResolver {
	if scope != nil && scope.RootNode().IsShadowRoot() {
		return shadowTreeResolver(scope, viewportWidth, viewportHeight)
	}
	return &scopedStyleResolver{scope: scope, activeStyleSheets: documentSheets}
}

// collectMatchingElementScopeRules mirrors ScopedStyleResolver::
// CollectMatchingElementScopeRules (resolver/scoped_style_resolver.cc:
// 304-313).
func (r *scopedStyleResolver) collectMatchingElementScopeRules(c *elementRuleCollector) {
	c.collectMatchingRules(matchRequest{sheets: r.activeStyleSheets, scope: r.scope})
}

// shadowHostResolverFor returns the resolver of the shadow tree element
// hosts, nil when it hosts none (Element::GetShadowRoot and
// ShadowRoot::GetScopedStyleResolver in MatchHostRules,
// resolver/style_resolver.cc:716-722).
func shadowHostResolverFor(element *html.Node, viewportWidth, viewportHeight float64) *scopedStyleResolver {
	root := element.GetShadowRoot()
	if root == nil {
		return nil
	}
	return shadowTreeResolver(&root.TreeScope, viewportWidth, viewportHeight)
}

// shadowTreeResolver returns the resolver of scope, a shadow tree's.
func shadowTreeResolver(scope *html.TreeScope, viewportWidth, viewportHeight float64) *scopedStyleResolver {
	evaluator := NewMediaQueryEvaluator(newDocumentMediaValues(scope.GetDocument(), viewportWidth, viewportHeight))
	return &scopedStyleResolver{scope: scope, activeStyleSheets: parsedStylesheets(TreeScopeStyleSheetContents(scope), evaluator)}
}

// collectMatchingShadowHostRules mirrors ScopedStyleResolver::
// CollectMatchingShadowHostRules (resolver/scoped_style_resolver.cc:
// 315-321).
func (r *scopedStyleResolver) collectMatchingShadowHostRules(c *elementRuleCollector) {
	c.collectMatchingRules(matchRequest{sheets: r.activeStyleSheets, scope: r.scope, takes: (*Rule).mayMatchShadowHost})
}

// collectMatchingSlottedRules mirrors ScopedStyleResolver::
// CollectMatchingSlottedRules (resolver/scoped_style_resolver.cc:323-329).
func (r *scopedStyleResolver) collectMatchingSlottedRules(c *elementRuleCollector) {
	c.collectMatchingRules(matchRequest{sheets: r.activeStyleSheets, scope: r.scope, takes: (*Rule).isSlotted})
}

// collectMatchingPartPseudoRules mirrors ScopedStyleResolver::
// CollectMatchingPartPseudoRules (resolver/scoped_style_resolver.cc:331-341).
func (r *scopedStyleResolver) collectMatchingPartPseudoRules(c *elementRuleCollector, names *partNames) {
	c.collectMatchingRules(matchRequest{sheets: r.activeStyleSheets, scope: r.scope, takes: (*Rule).isPart, partNames: names})
}

// findKeyframesMaps returns the @keyframes that an animation name of the
// element is looked up in. The name is one of nameScope, the tree scope
// of the declaration that gave it, and of no other; only in a scope with no
// sheets is it one of the shadow tree element hosts or of its own scope.
// Mirrors the choice of resolvers in StyleResolver::FindKeyframesRule
// (resolver/style_resolver.cc:2687-2716).
// Each map comes with the tree scope its rules are in.
func (c *elementRuleCollector) findKeyframesMaps(nameScope *html.TreeScope) []scopedKeyframes {
	if resolver := treeScopeResolver(nameScope, c.documentSheets, c.viewportWidth, c.viewportHeight); len(resolver.activeStyleSheets) > 0 {
		return collectKeyframesMaps(nil, resolver.activeStyleSheets, resolver.scope)
	}
	own := scopedResolverFor(c.element, c.documentSheets, c.viewportWidth, c.viewportHeight)
	maps := collectKeyframesMaps(nil, own.activeStyleSheets, own.scope)
	if hosted := shadowHostResolverFor(c.element, c.viewportWidth, c.viewportHeight); hosted != nil {
		// resolveAnimations searches from the end.
		maps = collectKeyframesMaps(maps, hosted.activeStyleSheets, hosted.scope)
	}
	return maps
}

// layerOrder is the layer order of the scope's sheets (cascade_layer_map_).
func (r *scopedStyleResolver) layerOrder() []string {
	return buildLayerOrder(r.activeStyleSheets)
}

// ShadowTreeStylesheets returns the parsed sheets of the shadow trees of
// doc, whatever their media attribute, for a question about the page as a
// whole. No Blink analog: there, a scope's sheets are asked for by element.
func ShadowTreeStylesheets(doc *html.Document) []*Stylesheet {
	if doc == nil {
		return nil
	}
	var sheets []*Stylesheet
	for _, root := range doc.ShadowRoots() {
		sheets = append(sheets, parsedStylesheets(TreeScopeStyleSheetContents(&root.TreeScope), nil)...)
	}
	return sheets
}

// shadowHost returns the host of the shadow tree whose rules are matched,
// nil for the rules of a document. Mirrors ShadowHost
// (selector_checker.cc:367-373).
func shadowHost(scope *html.TreeScope) *html.Node {
	if scope == nil {
		return nil
	}
	if root := scope.RootNode().AsShadowRoot(); root != nil {
		return root.Host()
	}
	return nil
}

// isAtShadowHost reports whether element is the shadowHost of scope, which
// is featureless to the rules of its shadow tree. Mirrors IsAtShadowHost
// (selector_checker.cc:379-381).
func isAtShadowHost(element *html.Node, scope *html.TreeScope) bool {
	return element == shadowHost(scope)
}

// parentElement is the element a selector of a sheet in scope goes to from
// element for its parent: the host for the child of a shadow root, nil at
// the host of the scope's own tree and at the root. Mirrors ParentElement
// (selector_checker.cc:396-407).
func parentElement(element *html.Node, scope *html.TreeScope) *html.Node {
	if isAtShadowHost(element, scope) {
		return nil
	}
	if p := element.ParentOrShadowHostElement(); p != nil && p.TagName != "document" {
		return p
	}
	return nil
}

// previousSiblingElement is the element a selector of a sheet in scope goes
// to from element for its previous sibling; walks finds element among its
// parent's children (relativeSiblingWalks.indexOf; nil: by a scan). Mirrors
// PreviousSiblingElement (selector_checker.cc:409-415).
func previousSiblingElement(element *html.Node, scope *html.TreeScope, walks *relativeSiblingWalks) *html.Node {
	if isAtShadowHost(element, scope) || element.Parent == nil {
		return nil
	}
	siblings := element.Parent.Children
	for i := walks.indexOf(element) - 1; i >= 0; i-- {
		if siblings[i].Type == html.ElementNode {
			return siblings[i]
		}
	}
	return nil
}
