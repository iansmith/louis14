package js

import (
	"slices"

	"louis14/pkg/html"

	"github.com/dop251/goja"
)

// collectChildrenAndRemoveFromOldParent returns the nodes inserting node
// stands for: a DocumentFragment's children, detached (leaving the
// fragment empty), or node itself, which html.Node.InsertBefore detaches
// from its old parent. Mirrors
// Blink's CollectChildrenAndRemoveFromOldParent (core/dom/container_node.cc:
// 168-184 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which
// ContainerNode::AppendChild / InsertBefore / ReplaceChild call first.
func (ctx *domContext) collectChildrenAndRemoveFromOldParent(node *html.Node) []*html.Node {
	if node.IsDocumentFragment() {
		nodes := node.Children
		ctx.doc.RemoveChildren(node)
		return nodes
	}
	return []*html.Node{node}
}

// removeNode removes node from its parent, if it has one (Node::remove,
// core/dom/node.cc:1334-1337 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) removeNode(node *html.Node) {
	if node.Parent != nil {
		// Before the detach, so that the focus leaves the subtree while
		// its ancestors can still be reached.
		ctx.doc.NotifyNodeDetached(node)
		node.Parent.RemoveChild(node)
	}
}

// nodeUnions is the arguments of a ParentNode/ChildNode method for
// findViablePreviousSibling and findViableNextSibling: the node of each, nil
// for a string.
func (ctx *domContext) nodeUnions(args []goja.Value) []*html.Node {
	unions := make([]*html.Node, len(args))
	for i, arg := range args {
		unions[i] = ctx.unwrapNode(arg)
	}
	return unions
}

// findViablePreviousSibling returns the nearest preceding sibling of node, a
// child, that is not one of the arguments (nodeUnions), nil when there is
// none. Mirrors FindViablePreviousSibling (core/dom/node.cc:846-855 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which Node::before uses.
func findViablePreviousSibling(node *html.Node, unions []*html.Node) *html.Node {
	siblings := node.Parent.Children
	for i := node.IndexInParent() - 1; i >= 0; i-- {
		if !slices.Contains(unions, siblings[i]) {
			return siblings[i]
		}
	}
	return nil
}

// findViableNextSibling is findViablePreviousSibling for the following
// siblings (FindViableNextSibling, core/dom/node.cc:857-866 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b), which Node::after and
// Node::replaceWith use.
func findViableNextSibling(node *html.Node, unions []*html.Node) *html.Node {
	siblings := node.Parent.Children
	for i := node.IndexInParent() + 1; i < len(siblings); i++ {
		if !slices.Contains(unions, siblings[i]) {
			return siblings[i]
		}
	}
	return nil
}

// convertNodeUnionsIntoNodes converts ParentNode/ChildNode method arguments
// into the nodes to insert into parent: strings become text nodes and a
// DocumentFragment contributes its children. Several nodes are inserted as
// if from a DocumentFragment: each is removed from its parent here, and a
// node given more than once counts at its last place. A single node stays
// where it is, for the caller's insertion to move. Mirrors Blink's
// Node::ConvertNodeUnionsIntoNodes (core/dom/node.cc:915-997 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) convertNodeUnionsIntoNodes(parent *html.Node, args []goja.Value) []*html.Node {
	var nodes []*html.Node
	for _, arg := range args {
		node := ctx.unwrapNode(arg)
		switch {
		case node == nil:
			nodes = append(nodes, &html.Node{Type: html.TextNode, Text: arg.String()})
		case node.IsDocumentFragment():
			nodes = append(nodes, ctx.collectChildrenAndRemoveFromOldParent(node)...)
		default:
			nodes = append(nodes, node)
		}
	}
	if len(nodes) > 1 {
		last := make(map[*html.Node]int, len(nodes))
		for i, node := range nodes {
			last[node] = i
		}
		unique := nodes[:0]
		for i, node := range nodes {
			if last[node] == i {
				ctx.removeNode(node)
				unique = append(unique, node)
			}
		}
		nodes = unique
	}
	ctx.ensurePreInsertionValidity(parent, nodes...)
	return nodes
}

// insertNodesBefore inserts nodes, in order, before ref (nil appends), and
// upgrades the custom elements in them: a constructor runs when the DOM
// operation is done (CEReactionsScope).
func (ctx *domContext) insertNodesBefore(parent *html.Node, nodes []*html.Node, ref *html.Node) {
	for _, n := range nodes {
		parent.InsertBefore(n, ref)
	}
	ctx.customElements.upgradeInserted(nodes)
}

// checkReferenceChildParent throws NotFoundError unless next (the node to
// insert before) and oldChild (the node to replace), when not nil, are
// children of parent. Mirrors CheckReferenceChildParent
// (core/dom/container_node.cc:144-162 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (ctx *domContext) checkReferenceChildParent(parent, next, oldChild *html.Node) {
	if next != nil && next.Parent != parent {
		ctx.throwNamedError("NotFoundError", "The node before which the new node is to be inserted is not a child of this node.")
	}
	if oldChild != nil && oldChild.Parent != parent {
		ctx.throwNamedError("NotFoundError", "The node to be replaced is not a child of this node.")
	}
}

// insertBefore inserts nodes before refChild, which must be a child of
// parent or nil to append. A single node that is refChild itself goes before
// its next sibling. Mirrors ContainerNode::InsertBefore
// (core/dom/container_node.cc:459-513 for nodes and :515-563 for one @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b); of its
// EnsurePreInsertionValidity only CheckReferenceChildParent is here, the
// rest is for the caller.
func (ctx *domContext) insertBefore(parent *html.Node, nodes []*html.Node, refChild *html.Node) {
	ctx.checkReferenceChildParent(parent, refChild, nil)
	if len(nodes) == 1 && refChild == nodes[0] {
		refChild = nextSibling(refChild)
	}
	ctx.insertNodesBefore(parent, nodes, refChild)
}

// replaceChild puts nodes in the place of oldChild, a child of parent. A
// single node may be oldChild itself or a sibling of it. Mirrors
// ContainerNode::ReplaceChild (core/dom/container_node.cc:672-755 for nodes
// and :759-851 for one @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), after
// its EnsurePreInsertionValidity, which is for the caller.
func (ctx *domContext) replaceChild(parent *html.Node, nodes []*html.Node, oldChild *html.Node) {
	next := nextSibling(oldChild)
	if len(nodes) == 1 {
		if next == nodes[0] {
			next = nextSibling(next)
		}
		ctx.removeNode(nodes[0])
	}
	ctx.removeNode(oldChild)
	ctx.insertNodesBefore(parent, nodes, next)
}

// appendChildFn returns a JS function that implements node.appendChild(child).
// Cross-document moves take no special action — the next cascade pass
// re-parses the moved node's inline style against the new owner doc's
// BaseDir, which is louis14's equivalent of Blink's
// Element::DidMoveToNewDocument URL re-resolution hook.
func (e *elementAccessor) appendChildFn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			panic(e.ctx.vm.NewTypeError("Failed to execute 'appendChild': 1 argument required"))
		}
		child := e.ctx.unwrapNode(call.Arguments[0])
		if child == nil {
			panic(e.ctx.vm.NewTypeError("Failed to execute 'appendChild': parameter is not a Node"))
		}
		e.ctx.ensurePreInsertionValidity(e.node, child)
		e.ctx.insertNodesBefore(e.node, e.ctx.collectChildrenAndRemoveFromOldParent(child), nil)
		return e.ctx.elementProxy(child)
	}
}

// removeChildFn returns a JS function that implements node.removeChild(child).
func (e *elementAccessor) removeChildFn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			panic(e.ctx.vm.NewTypeError("Failed to execute 'removeChild': 1 argument required"))
		}
		child := e.ctx.unwrapNode(call.Arguments[0])
		if child == nil {
			panic(e.ctx.vm.NewTypeError("Failed to execute 'removeChild': parameter is not a Node"))
		}
		// Blur focus if the focused element is inside the about-to-be-removed
		// subtree. Must run BEFORE detach so the ancestor-walk in
		// SetFocusedElement can reach the still-attached ancestors and
		// clear their HasFocusWithin bits.
		e.ctx.doc.NotifyNodeDetached(child)
		removed := e.node.RemoveChild(child)
		if removed == nil {
			panic(e.ctx.vm.NewTypeError("Failed to execute 'removeChild': The node to be removed is not a child of this node"))
		}
		return e.ctx.elementProxy(removed)
	}
}

// insertBeforeFn returns a JS function that implements node.insertBefore(newNode, refNode).
func (e *elementAccessor) insertBeforeFn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) == 0 {
			panic(e.ctx.vm.NewTypeError("Failed to execute 'insertBefore': 1 argument required"))
		}
		newChild := e.ctx.unwrapNode(call.Arguments[0])
		if newChild == nil {
			panic(e.ctx.vm.NewTypeError("Failed to execute 'insertBefore': parameter 1 is not a Node"))
		}
		var refChild *html.Node
		if len(call.Arguments) > 1 && !goja.IsNull(call.Arguments[1]) && !goja.IsUndefined(call.Arguments[1]) {
			refChild = e.ctx.unwrapNode(call.Arguments[1])
		}
		e.ctx.ensurePreInsertionValidity(e.node, newChild)
		// Before a DocumentFragment is emptied, as in Blink, where
		// EnsurePreInsertionValidity precedes
		// CollectChildrenAndRemoveFromOldParent (core/dom/
		// container_node.cc:527-545 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		e.ctx.checkReferenceChildParent(e.node, refChild, nil)
		e.ctx.insertBefore(e.node, e.ctx.collectChildrenAndRemoveFromOldParent(newChild), refChild)
		return e.ctx.elementProxy(newChild)
	}
}

// setInnerHTML parses the HTML string and replaces the node's children, or a
// <template>'s contents.
func (e *elementAccessor) setInnerHTML(htmlStr string) {
	container := e.node.ContentContainer()
	e.ctx.doc.RemoveChildren(container)

	if htmlStr == "" {
		return
	}

	// Parse as fragment
	children, err := html.ParseFragment(htmlStr)
	if err != nil {
		return
	}

	// Adopt all parsed children
	for _, child := range children {
		child.Parent = container
		container.Children = append(container.Children, child)
		e.ctx.parseEventHandlerAttributes(child)
	}
	e.ctx.customElements.upgradeInserted(children)
}

// Convenience mutation methods (Phase 3)

// appendFn returns a JS function for element.append(...nodes) (Node::append,
// core/dom/node.cc:1020 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *elementAccessor) appendFn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		e.ctx.insertNodesBefore(e.node, e.ctx.convertNodeUnionsIntoNodes(e.node, call.Arguments), nil)
		return goja.Undefined()
	}
}

// prependFn returns a JS function for element.prepend(...nodes)
// (Node::prepend, core/dom/node.cc:999-1018 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *elementAccessor) prependFn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		nodes := e.ctx.convertNodeUnionsIntoNodes(e.node, call.Arguments)
		// Read after the conversion, which has taken several nodes out.
		e.ctx.insertBefore(e.node, nodes, firstChild(e.node))
		return goja.Undefined()
	}
}

// beforeFn returns a JS function for element.before(...nodes) (Node::before,
// core/dom/node.cc:1040-1058 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *elementAccessor) beforeFn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		if e.node.Parent == nil {
			return goja.Undefined()
		}
		parent := e.node.Parent
		viablePreviousSibling := findViablePreviousSibling(e.node, e.ctx.nodeUnions(call.Arguments))
		nodes := e.ctx.convertNodeUnionsIntoNodes(parent, call.Arguments)
		// Read after the conversion, which has taken several nodes out.
		refChild := firstChild(parent)
		if viablePreviousSibling != nil {
			refChild = nextSibling(viablePreviousSibling)
		}
		e.ctx.insertBefore(parent, nodes, refChild)
		return goja.Undefined()
	}
}

// afterFn returns a JS function for element.after(...nodes) (Node::after,
// core/dom/node.cc:1060-1074 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *elementAccessor) afterFn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		if e.node.Parent == nil {
			return goja.Undefined()
		}
		parent := e.node.Parent
		viableNextSibling := findViableNextSibling(e.node, e.ctx.nodeUnions(call.Arguments))
		e.ctx.insertBefore(parent, e.ctx.convertNodeUnionsIntoNodes(parent, call.Arguments), viableNextSibling)
		return goja.Undefined()
	}
}

// replaceWithFn returns a JS function for element.replaceWith(...nodes)
// (Node::replaceWith, core/dom/node.cc:1293-1310 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
func (e *elementAccessor) replaceWithFn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		if e.node.Parent == nil {
			return goja.Undefined()
		}
		parent := e.node.Parent
		viableNextSibling := findViableNextSibling(e.node, e.ctx.nodeUnions(call.Arguments))
		nodes := e.ctx.convertNodeUnionsIntoNodes(parent, call.Arguments)
		if e.node.Parent == parent {
			e.ctx.replaceChild(parent, nodes, e.node)
		} else {
			// This node was one of several arguments, and is out already.
			// So is the viable sibling when both came out of a
			// DocumentFragment argument, which insertBefore rejects.
			e.ctx.insertBefore(parent, nodes, viableNextSibling)
		}
		return goja.Undefined()
	}
}

// replaceChildFn returns a JS function for parent.replaceChild(newChild,
// oldChild): `Node replaceChild(Node node, Node child)` (core/dom/
// node.idl:79 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b), neither nullable.
func (e *elementAccessor) replaceChildFn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		if len(call.Arguments) < 2 {
			panic(e.ctx.vm.NewTypeError("Failed to execute 'replaceChild': 2 arguments required"))
		}
		newChild := e.ctx.unwrapNode(call.Arguments[0])
		oldChild := e.ctx.unwrapNode(call.Arguments[1])
		if newChild == nil || oldChild == nil {
			panic(e.ctx.vm.NewTypeError("Failed to execute 'replaceChild': parameter is not a Node"))
		}
		e.ctx.ensurePreInsertionValidity(e.node, newChild)
		e.ctx.checkReferenceChildParent(e.node, nil, oldChild)
		e.ctx.replaceChild(e.node, e.ctx.collectChildrenAndRemoveFromOldParent(newChild), oldChild)
		return e.ctx.elementProxy(oldChild)
	}
}

// replaceChildrenFn returns a JS function for element.replaceChildren(...nodes).
func (e *elementAccessor) replaceChildrenFn() func(call goja.FunctionCall) goja.Value {
	return func(call goja.FunctionCall) goja.Value {
		// Convert first: an argument may be one of the children being
		// cleared (Node::replaceChildren, core/dom/node.cc:1314 @
		// a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
		nodes := e.ctx.convertNodeUnionsIntoNodes(e.node, call.Arguments)
		e.ctx.doc.RemoveChildren(e.node)
		e.ctx.insertNodesBefore(e.node, nodes, nil)
		return goja.Undefined()
	}
}
