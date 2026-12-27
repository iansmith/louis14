package html

import (
	"maps"
	"net/url"
	"strings"
)

// IsSVGElement mirrors Node::IsSVGElement (core/dom/node.h:420 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b): an element in the SVG
// namespace.
func (n *Node) IsSVGElement() bool {
	return n != nil && n.Type == ElementNode && n.namespaceURI == SVGNamespaceURI
}

// IsSVGUseElement is Blink's IsA<SVGUseElement>(n).
func (n *Node) IsSVGUseElement() bool { return n.IsSVGElement() && n.TagName == "use" }

// Href returns the reference of an element with an SVGURIReference, and
// whether it has one: its href attribute in no namespace or, without one, its
// XLink href, whatever prefix that has. Mirrors SVGURIReference::HrefString
// over SVGAnimatedHref::CurrentValue (core/svg/svg_animated_href.cc:71-81 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) Href() (string, bool) {
	name, ok := n.AttributeNameNS("", "href")
	if !ok {
		name, ok = n.AttributeNameNS(XLinkNamespaceURI, "href")
	}
	return n.Attributes[name], ok
}

// HrefString is Href, "" for an element without a reference.
func (n *Node) HrefString() string {
	href, _ := n.Href()
	return href
}

// CorrespondingElement returns the element n, an instance in a <use>
// element's shadow tree, is a copy of; nil for any other node. Mirrors
// SVGElement::CorrespondingElement (core/svg/svg_element.cc:470-474 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) CorrespondingElement() *Node { return n.correspondingElement }

// InUseShadowTree reports whether n is in the shadow tree of a <use>.
// Mirrors SVGElement::InUseShadowTree (core/svg/svg_element.cc:476-497 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), true when the element has a
// GeneratingUseElement.
func (n *Node) InUseShadowTree() bool { return n.OwnerShadowHost().IsSVGUseElement() }

// InstanceRoot returns the copy of the referenced element in the shadow tree
// of n, a <use>, or nil when it has none. Mirrors
// SVGUseElement::InstanceRoot (core/svg/svg_use_element.cc:367-371 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (n *Node) InstanceRoot() *Node {
	root := n.UserAgentShadowRoot()
	if root == nil || len(root.rootNode.Children) == 0 {
		return nil
	}
	return root.rootNode.Children[0]
}

// UpdateUseShadowTreesIfNeeded brings the instance tree of every connected
// <use> up to date; it runs before each style pass. A <use> inside an
// instance tree comes after the one that generated it, breadth-first, as in
// Document::UpdateUseShadowTreesIfNeeded (core/dom/document.cc:3197-3207 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
//
// No Blink analog for visiting them all: Blink keeps a queue that insertion,
// attribute changes and id observers fill (SVGUseElement::
// InvalidateShadowTree). html.Node has no such hooks, so each <use> compares
// its instance with its target (instanceTreeIsCurrent).
func (d *Document) UpdateUseShadowTreesIfNeeded() {
	if d.Root == nil {
		return
	}
	var queue []*Node
	var collect func(n *Node)
	collect = func(n *Node) {
		if !n.IsSVGUseElement() {
			n.ForEachShadowIncludingChild(collect)
			return
		}
		queue = append(queue, n)
		// Not into its shadow tree, which may be replaced.
		for _, c := range n.Children {
			collect(c)
		}
	}
	collect(d.Root)
	for i := 0; i < len(queue); i++ {
		use := queue[i]
		d.updateUseShadowTree(use)
		if instance := use.InstanceRoot(); instance != nil {
			collect(instance)
		}
	}
}

// updateUseShadowTree makes use's shadow tree hold a copy of the element it
// references, or nothing when there is none to copy. Mirrors
// SVGUseElement::BuildPendingResource and AttachShadowTree
// (core/svg/svg_use_element.cc:373-399, 481-518 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (d *Document) updateUseShadowTree(use *Node) {
	target := use.resolveTargetElement()
	if target != nil && (isDisallowedElement(target) || hasCycleUseReferencing(use, target)) {
		target = nil
	}
	var attributes map[string]string
	if target != nil {
		attributes = instanceRootAttributes(use, target)
	}
	instance := use.InstanceRoot()
	if instance != nil && target != nil && instanceTreeIsCurrent(target, instance, attributes) {
		return
	}
	// Made without a target too: a <use> never renders its own children.
	root := d.EnsureUserAgentShadowRoot(use, SlotAssignmentModeNamed).rootNode
	if instance != nil {
		root.RemoveChild(instance)
	}
	if target != nil {
		root.AddChild(createInstanceTree(target, attributes))
	}
}

// resolveTargetElement returns the element use references in the tree it was
// written in, or nil. Mirrors SVGUseElement::ResolveTargetElement
// (core/svg/svg_use_element.cc:336-365 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b) for references within the
// document; those to another document are not loaded.
func (use *Node) resolveTargetElement() *Node {
	fragment, ok := strings.CutPrefix(strings.TrimSpace(use.HrefString()), "#")
	if !ok {
		return nil
	}
	if decoded, err := url.PathUnescape(fragment); err == nil {
		fragment = decoded
	}
	scope := use.OriginatingTreeScope()
	if scope == nil {
		return nil
	}
	return scope.GetElementByID(fragment)
}

// allowedElementTags are the elements a <use> can copy, in the tokenizer's
// lower case: containers, graphics elements and what belongs in them
// (IsDisallowedElement, core/svg/svg_use_element.cc:291-317 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
var allowedElementTags = map[string]bool{
	"a": true, "circle": true, "desc": true, "ellipse": true, "g": true,
	"image": true, "line": true, "metadata": true, "path": true,
	"polygon": true, "polyline": true, "rect": true, "svg": true,
	"switch": true, "symbol": true, "text": true, "textpath": true,
	"title": true, "tspan": true, "use": true,
}

func isDisallowedElement(element *Node) bool {
	return !element.IsSVGElement() || !allowedElementTags[strings.ToLower(element.TagName)]
}

// hasCycleUseReferencing reports whether copying target into use would put
// it inside itself: use is the target, or is under an element with the
// target's id, which an instance has from its original. Mirrors
// SVGUseElement::HasCycleUseReferencing (core/svg/svg_use_element.cc:562-578
// @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func hasCycleUseReferencing(use, target *Node) bool {
	if target == use {
		return true
	}
	targetID, _ := target.GetAttribute("id")
	for e := use.ParentOrShadowHostElement(); e.IsSVGElement(); e = e.ParentOrShadowHostElement() {
		if id, ok := e.GetAttribute("id"); ok && id == targetID {
			return true
		}
	}
	return false
}

// createInstanceTree copies target without the elements a <use> cannot copy,
// and makes each original the CorrespondingElement of its copy. Mirrors
// SVGUseElement::CreateInstanceTree with PostProcessInstanceTree, which
// removes those elements from a whole clone instead
// (core/svg/svg_use_element.cc:417-479 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b). attributes are those of the
// copy: instanceRootAttributes for the root, the original's below it.
func createInstanceTree(target *Node, attributes map[string]string) *Node {
	instance := target.CloneNode(false)
	instance.Attributes = maps.Clone(attributes)
	instance.correspondingElement = target
	for _, child := range target.Children {
		switch {
		case child.Type != ElementNode:
			instance.AddChild(child.CloneNode(false))
		case !isDisallowedElement(child):
			instance.AddChild(createInstanceTree(child, child.Attributes))
		}
	}
	return instance
}

// instanceRootAttributes returns the attributes of use's copy of target:
// target's, but on an <svg> or <symbol> the width and height of the <use> take
// the place of its own. Mirrors TransferUseWidthAndHeightIfNeeded
// (core/svg/svg_use_element.cc:151-184 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func instanceRootAttributes(use, target *Node) map[string]string {
	attributes := target.Attributes
	if target.TagName != "svg" && target.TagName != "symbol" {
		return attributes
	}
	for _, name := range []string{"width", "height"} {
		if value, ok := use.GetAttribute(name); ok {
			attributes = maps.Clone(attributes)
			attributes[name] = value
		}
	}
	return attributes
}

// instanceTreeIsCurrent reports whether createInstanceTree(target, attributes)
// would make a tree equal to instance. An instance that is kept keeps its
// animations and the style its transitions start from.
func instanceTreeIsCurrent(target, instance *Node, attributes map[string]string) bool {
	if instance.correspondingElement != target || !maps.Equal(instance.Attributes, attributes) ||
		!maps.Equal(instance.attributeNamespaces, target.attributeNamespaces) {
		return false
	}
	copies := instance.Children
	for _, child := range target.Children {
		if child.Type == ElementNode && isDisallowedElement(child) {
			continue
		}
		if len(copies) == 0 {
			return false
		}
		copied := copies[0]
		copies = copies[1:]
		if child.Type == ElementNode {
			if !instanceTreeIsCurrent(child, copied, child.Attributes) {
				return false
			}
		} else if copied.Type != child.Type || copied.Text != child.Text || copied.RawText != child.RawText {
			return false
		}
	}
	return len(copies) == 0
}
