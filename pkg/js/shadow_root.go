package js

import (
	"fmt"
	"slices"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// Every Blink reference in this file is under
// third_party/blink/renderer/core/ @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b.

// documentFragmentMembers are the members of elementAccessor that a
// ShadowRoot has as a DocumentFragment (dom/document_fragment.idl, node.idl,
// parent_node.idl), but for getElementById, and as an EventTarget. An element's other members are not
// its own.
var documentFragmentMembers = []string{
	"nodeType", "nodeName", "nodeValue", "textContent",
	"childNodes", "parentElement", "parentNode",
	"firstChild", "lastChild", "nextSibling", "previousSibling",
	"appendChild", "removeChild", "insertBefore", "replaceChild",
	"cloneNode", "contains", "hasChildNodes",
	"children", "firstElementChild", "lastElementChild", "childElementCount",
	"append", "prepend", "replaceChildren",
	"querySelector", "querySelectorAll",
	"addEventListener", "removeEventListener", "dispatchEvent",
}

// shadowRootMembers are ShadowRoot's own members (dom/shadow_root.idl), and
// getElementById (dom/non_element_parent_node.idl), which elementAccessor's
// other members do not include.
var shadowRootMembers = []string{
	"mode", "host", "innerHTML", "activeElement", "delegatesFocus", "slotAssignment", "serializable", "clonable",
	"getElementById",
}

// shadowMembers returns the members of the shadow DOM interfaces that the
// node has: ShadowRoot's; a DocumentFragment's getElementById
// (dom/non_element_parent_node.idl); Element's attachShadow, shadowRoot and slot
// (dom/element.idl); Slottable's assignedSlot (dom/element.idl,
// dom/text.idl); and HTMLSlotElement's (html/html_slot_element.idl).
func shadowMembers(node *html.Node) []string {
	switch {
	case node.IsShadowRoot():
		return shadowRootMembers
	case node.IsDocumentFragment():
		return []string{"getElementById"}
	case node.Type == html.TextNode:
		return []string{"assignedSlot"}
	case node.IsHTMLSlotElement():
		return []string{"attachShadow", "shadowRoot", "slot", "assignedSlot", "assignedNodes", "assignedElements"}
	case node.Type == html.ElementNode:
		return []string{"attachShadow", "shadowRoot", "slot", "assignedSlot"}
	}
	return nil
}

// shadowGet returns the member key of the shadow DOM interfaces, and
// undefined for a member of Element that a shadow root does not have. ok is
// false when key is no such member and the node's other members hold it.
func (e *elementAccessor) shadowGet(key string) (v goja.Value, ok bool) {
	if !slices.Contains(shadowMembers(e.node), key) {
		return goja.Undefined(), e.node.IsShadowRoot() && !slices.Contains(documentFragmentMembers, key)
	}
	vm := e.ctx.vm
	switch key {
	case "attachShadow":
		return vm.ToValue(e.attachShadow), true
	case "shadowRoot":
		// Element::OpenShadowRoot.
		if root := e.node.OpenShadowRoot(); root != nil {
			return e.ctx.elementProxy(root.RootNode()), true
		}
		return goja.Null(), true
	case "slot":
		return vm.ToValue(e.node.Attributes["slot"]), true
	case "assignedSlot":
		return e.assignedSlotForBinding(), true
	case "assignedNodes":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			return e.ctx.elementArray(e.assignedNodesForBinding(call))
		}), true
	case "assignedElements":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			var elements []*html.Node
			for _, node := range e.assignedNodesForBinding(call) {
				if node.Type == html.ElementNode {
					elements = append(elements, node)
				}
			}
			return e.ctx.elementArray(elements)
		}), true
	case "getElementById":
		return vm.ToValue(func(call goja.FunctionCall) goja.Value {
			if len(call.Arguments) > 0 && call.Arguments[0].String() != "" {
				if node := e.node.ElementByID(call.Arguments[0].String()); node != nil {
					return e.ctx.elementProxy(node)
				}
			}
			return goja.Null()
		}), true
	}

	root := e.node.AsShadowRoot()
	switch key {
	case "mode":
		if root.IsOpen() {
			return vm.ToValue("open"), true
		}
		return vm.ToValue("closed"), true
	case "host":
		return e.ctx.elementProxy(root.Host()), true
	case "activeElement":
		// TreeScope::activeElement (dom/tree_scope.cc:745-750).
		if focused := root.AncestorInThisScope(e.ctx.doc.FocusedElement); focused != nil {
			return e.ctx.elementProxy(focused), true
		}
		return goja.Null(), true
	case "delegatesFocus":
		return vm.ToValue(root.DelegatesFocus()), true
	case "slotAssignment":
		if root.IsManualSlotting() {
			return vm.ToValue("manual"), true
		}
		return vm.ToValue("named"), true
	case "serializable":
		return vm.ToValue(root.Serializable()), true
	case "clonable":
		return vm.ToValue(root.Clonable()), true
	}
	return nil, false // innerHTML, which elements have too
}

// attachShadow is Element.attachShadow(init) (Element::attachShadow,
// dom/element.cc:7585-7675, and the conversion of its ShadowRootInit,
// dom/shadow_root_init.idl).
func (e *elementAccessor) attachShadow(call goja.FunctionCall) goja.Value {
	vm := e.ctx.vm
	typeError := func(message string) {
		panic(vm.NewTypeError("Failed to execute 'attachShadow' on 'Element': " + message))
	}
	if len(call.Arguments) == 0 {
		typeError("1 argument required, but only 0 present.")
	}
	// member returns the dictionary member name, nil when it is not there. A
	// null or undefined dictionary has none.
	member := func(name string) goja.Value {
		if arg := call.Arguments[0]; !goja.IsNull(arg) && !goja.IsUndefined(arg) {
			if v := arg.ToObject(vm).Get(name); v != nil && !goja.IsUndefined(v) {
				return v
			}
		}
		return nil
	}
	enum := func(name, enumType string, values ...string) string {
		v := member(name)
		if v == nil {
			return ""
		}
		if !slices.Contains(values, v.String()) {
			typeError(fmt.Sprintf("Failed to read the '%s' property from 'ShadowRootInit': The provided value '%s' is not a valid enum value of type %s.", name, v, enumType))
		}
		return v.String()
	}
	boolean := func(name string) bool {
		v := member(name)
		return v != nil && v.ToBoolean()
	}
	init := html.ShadowRootInit{
		Clonable:       boolean("clonable"),
		DelegatesFocus: boolean("delegatesFocus"),
		Mode:           enum("mode", "ShadowRootMode", "open", "closed"),
	}
	if init.Mode == "" {
		typeError("Failed to read the 'mode' property from 'ShadowRootInit': Required member is undefined.")
	}
	init.Serializable = boolean("serializable")
	if enum("slotAssignment", "SlotAssignmentMode", "manual", "named") == "manual" {
		init.SlotAssignment = html.SlotAssignmentModeManual
	}
	root, message := e.ctx.doc.AttachShadow(e.node, init)
	if root == nil {
		e.ctx.throwNamedError("NotSupportedError", "Failed to execute 'attachShadow' on 'Element': "+message)
	}
	return e.ctx.elementProxy(root.RootNode())
}

// assignedSlotForBinding is Slottable.assignedSlot: null in a tree that is
// not open (Node::assignedSlotForBinding, dom/node.cc:3590-3598).
func (e *elementAccessor) assignedSlotForBinding() goja.Value {
	root := e.node.ParentElementShadowRoot()
	if root == nil || !root.IsOpen() {
		return goja.Null()
	}
	root.GetSlotAssignment().RecalcAssignment()
	if slot := e.node.AssignedSlot(); slot != nil {
		return e.ctx.elementProxy(slot)
	}
	return goja.Null()
}

// recalcSlotAssignmentsAround brings slot assignment up to date in the
// shadow tree node is in and in those its host is in, outwards: the trees
// whose slots a reader starting at node can meet on the way to the document.
// No Blink analog for the set of roots: Blink recalculates the roots marked
// dirty (SlotAssignmentEngine::RecalcSlotAssignments, core/dom/
// slot_assignment_engine.cc:43-56 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); louis14 has no dirty flag (see
// html.SlotAssignment), so the reader names the roots it depends on.
func recalcSlotAssignmentsAround(node *html.Node) {
	for root := node.ContainingShadowRoot(); root != nil; root = root.Host().ContainingShadowRoot() {
		root.GetSlotAssignment().RecalcAssignment()
	}
}

// assignedNodesForBinding is HTMLSlotElement::AssignedNodesForBinding
// (html/html_slot_element.cc:163-168), for a call with an optional
// {flatten} dictionary. A slot assigned to a slot is a child of the host, so
// the trees a slot is flattened through are its own and those its host is in.
func (e *elementAccessor) assignedNodesForBinding(call goja.FunctionCall) []*html.Node {
	recalcSlotAssignmentsAround(e.node)
	if len(call.Arguments) > 0 && !goja.IsNull(call.Arguments[0]) && !goja.IsUndefined(call.Arguments[0]) {
		if flatten := call.Arguments[0].ToObject(e.ctx.vm).Get("flatten"); flatten != nil && flatten.ToBoolean() {
			return e.node.FlattenedAssignedNodes()
		}
	}
	return e.node.AssignedNodes()
}

// ensurePreInsertionValidity throws when nodes cannot be inserted into
// parent because one of them holds it, a host holding its shadow tree and a
// <template> its contents
// (ContainerNode::EnsurePreInsertionValidity and
// IsHostIncludingInclusiveAncestorOfThis, dom/container_node.cc:213-238).
// Of the checks of the node types only the one of a document is ported: it
// is never a child (ChildTypeAllowed, dom/container_node.cc:324-331 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) ensurePreInsertionValidity(parent *html.Node, nodes ...*html.Node) {
	for _, node := range nodes {
		if node.ContainsIncludingHostElements(parent) {
			ctx.throwNamedError("HierarchyRequestError", "The new child element contains the parent.")
		}
		// A document's root node: of the parentless nodes that are their
		// own NodeDocument, the other is a <template>'s contents, a
		// DocumentFragment.
		if node.Parent == nil && !node.IsDocumentFragment() && node.NodeDocument() == node {
			ctx.throwNamedError("HierarchyRequestError", "Nodes of type '#document' may not be inserted inside this node.")
		}
	}
}
