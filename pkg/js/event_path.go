package js

import (
	"slices"

	"louis14/pkg/html"
)

// Every Blink reference in this file is under
// third_party/blink/renderer/core/dom/events/ @
// feb46ee808abee961e9321277b70b55697d3f8ad.

// eventPath is the nodes an event dispatched at a node goes through, from the
// node outwards. Mirrors EventPath and WindowEventContext (event_path.h,
// window_event_context.h).
type eventPath struct {
	nodes []nodeEventContext
	trees []*treeScopeEventContext
	// window is the window the path goes on to, nil if it does not.
	window *html.Node
	// windowTarget is the target of the event at the window, and what the
	// event has as its target after the dispatch.
	windowTarget *html.Node
}

// nodeEventContext is a node of the path, and the tree it is in
// (NodeEventContext).
type nodeEventContext struct {
	node *html.Node
	tree *treeScopeEventContext
}

// treeScopeEventContext is a tree that nodes of the path are in, or that the
// tree of one is in: its root, the tree its host is in, the target of the
// event for its listeners, and the innermost closed shadow tree that holds
// it, itself included (TreeScopeEventContext).
type treeScopeEventContext struct {
	root, target *html.Node
	parent       *treeScopeEventContext
	closed       *treeScopeEventContext
}

// newEventPath is the path of an event of type typ dispatched at target: a
// node's parent is next, but a slotted node's slot comes first, and a shadow
// root's host. An event that is not composed does not leave the tree of its
// target, and one with a relatedTarget, which may be nil, ends as
// shrinkForRelatedTarget says. Mirrors EventPath::CalculatePath and
// CalculateAdjustedTargets (event_path.cc:128-180, :248-266).
func (ctx *domContext) newEventPath(target *html.Node, typ string, composed bool, relatedTarget *html.Node) *eventPath {
	path := &eventPath{}
	tree := path.treeScope(target)
	targetRoot := tree.root
	// On the stack, as nodes_in_path is there, for a path that is not longer.
	var inPath [128]nodeEventContext
	nodes := inPath[:0]
	for node := target; node != nil; {
		nodes = append(nodes, nodeEventContext{node: node, tree: tree})
		if shadow := node.ParentElementShadowRoot(); shadow != nil {
			if slot := shadow.AssignedSlotFor(node); slot != nil {
				node, tree = slot, path.treeScope(slot)
				continue
			}
		}
		if node == targetRoot && !composed {
			// A shadow root has no parent to go on to either (GetShadowRootParent).
			break
		}
		if node.Parent != nil {
			node = node.Parent
		} else if node = node.ParentOrShadowHostNode(); node != nil {
			tree = path.treeScope(node)
		}
	}
	path.nodes = slices.Clone(nodes)
	path.shrinkForRelatedTarget(target, relatedTarget)
	// WindowEventContext's constructor (window_event_context.cc:39-62): a load
	// event does not reach the window, and is left with no target, as is an
	// event whose path ends in a shadow tree.
	top := path.nodes[len(path.nodes)-1]
	if typ != eventTypeLoad && !top.node.IsInShadowTree() {
		if top.node == ctx.doc.Root {
			path.window = ctx.window
		}
		path.windowTarget = top.tree.target
	}
	return path
}

// shrinkForRelatedTarget ends the path of an event dispatched at target before
// the first node whose listeners would see the event's target and its
// relatedTarget as one node, except where both are in the tree they are in.
// A relatedTarget in a shadow tree of target counts as target, or no node
// would be left; so the path always keeps target. Mirrors
// EventPath::AdjustForReferenceTarget, AdjustForRelatedTarget,
// ShouldStopEventPath and ShrinkForRelatedTarget (event_path.cc:270-360).
func (path *eventPath) shrinkForRelatedTarget(target, relatedTarget *html.Node) {
	if relatedTarget == nil || target.GetDocument() != relatedTarget.GetDocument() {
		return
	}
	if retarget(target.TreeScope(), relatedTarget) == target {
		relatedTarget = target
	}
	for i, context := range path.nodes {
		adjusted := context.tree.target
		if adjusted == retarget(context.tree.root.TreeScope(), relatedTarget) &&
			(adjusted.TreeScope() != target.TreeScope() || adjusted.TreeScope() != relatedTarget.TreeScope()) {
			path.nodes = path.nodes[:i]
			return
		}
	}
}

// treeScope returns the context of the tree of node, at which the path enters
// it: the target for its listeners is that of the tree its host is in, if the
// path has been there, or else node. Mirrors
// EnsureTreeScopeEventContext (event_path.cc:219-246) and
// CalculateTreeOrderAndSetNearestAncestorClosedTree
// (tree_scope_event_context.cc:123-141).
func (path *eventPath) treeScope(node *html.Node) *treeScopeEventContext {
	tree := path.ensureTree(node.TreeRoot())
	if tree.target == nil {
		tree.target = node
	}
	return tree
}

// ensureTree is treeScope for the tree with root, whose target is nil if the
// path has been neither there nor in the tree of its host.
func (path *eventPath) ensureTree(root *html.Node) *treeScopeEventContext {
	for _, tree := range path.trees {
		if tree.root == root {
			return tree
		}
	}
	tree := &treeScopeEventContext{root: root}
	path.trees = append(path.trees, tree)
	if shadow := root.AsShadowRoot(); shadow != nil {
		tree.parent = path.ensureTree(shadow.Host().TreeRoot())
		tree.target = tree.parent.target
		tree.closed = tree.parent.closed
		if !shadow.IsOpen() {
			tree.closed = tree
		}
	}
	return tree
}

// isIn reports whether tree is outer or a tree in it.
func (tree *treeScopeEventContext) isIn(outer *treeScopeEventContext) bool {
	for ; tree != nil; tree = tree.parent {
		if tree == outer {
			return true
		}
	}
	return false
}

// isUnclosedTreeOf reports whether the listeners of other may know of the
// nodes of tree: no closed shadow tree that other is not in holds tree.
// Mirrors IsUnclosedTreeOf (tree_scope_event_context.cc:41-67).
func (tree *treeScopeEventContext) isUnclosedTreeOf(other *treeScopeEventContext) bool {
	return tree.closed == nil || other.isIn(tree.closed)
}

// composedPath returns the targets of the path that a listener of tree is
// told of (EnsureEventPath, tree_scope_event_context.cc:69-86).
func (path *eventPath) composedPath(tree *treeScopeEventContext) []*html.Node {
	var targets []*html.Node
	for _, context := range path.nodes {
		if context.tree.isUnclosedTreeOf(tree) {
			targets = append(targets, context.node)
		}
	}
	if path.window != nil {
		targets = append(targets, path.window)
	}
	return targets
}
