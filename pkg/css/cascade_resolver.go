package css

import "slices"

// cycleNode is a custom property or, with attribute set, an attribute that
// attr() reads (CascadeResolver::CycleNode, core/css/resolver/
// cascade_resolver.h:48 @ a9f50e522efa9005e6ec765a9a785c74f5c2c86b).
type cycleNode struct {
	name      string
	attribute bool
}

// cascadeResolver holds the custom properties and attributes a styleCascade is
// resolving and the cycle found among them. Each one on the stack within a cycle
// is invalid; one that only leads to the cycle is not, and its var() takes
// the fallback. Mirrors CascadeResolver (core/css/resolver/
// cascade_resolver.h and cascade_resolver.cc:31-76 @
// a9f50e522efa9005e6ec765a9a785c74f5c2c86b, :39-84 @
// feb46ee808abee961e9321277b70b55697d3f8ad); louis14 has no functions or
// mixins to be resolved through it.
type cascadeResolver struct {
	// stack is the nodes being resolved, outermost first.
	stack []cycleNode
	// The cycle is stack[cycleStart:cycleEnd], none while cycleEnd is 0.
	cycleStart, cycleEnd int
}

// lock enters node, about to be resolved, on the stack
// (CascadeResolver::AutoLock::AutoLock).
func (r *cascadeResolver) lock(node cycleNode) {
	r.stack = append(r.stack, node)
}

// unlock takes the last node entered off the stack, and ends the cycle
// when it was the first of it (CascadeResolver::AutoLock::~AutoLock).
func (r *cascadeResolver) unlock() {
	r.stack = r.stack[:len(r.stack)-1]
	r.cycleEnd = min(r.cycleEnd, len(r.stack))
	if r.cycleEnd <= r.cycleStart {
		r.cycleStart, r.cycleEnd = 0, 0
	}
}

// detectCycle reports whether node is being resolved already, and if so
// makes every node from it to the top of the stack part of the cycle
// (CascadeResolver::DetectCycle).
func (r *cascadeResolver) detectCycle(node cycleNode) bool {
	index := slices.Index(r.stack, node)
	if index < 0 {
		return false
	}
	if r.cycleEnd > 0 {
		index = min(index, r.cycleStart)
	}
	r.cycleStart, r.cycleEnd = index, len(r.stack)
	return true
}

// inCycle reports whether the node resolved now, the top of the stack,
// is part of a cycle (CascadeResolver::InCycle).
func (r *cascadeResolver) inCycle() bool {
	return len(r.stack) > r.cycleStart && len(r.stack) <= r.cycleEnd
}
